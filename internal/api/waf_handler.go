package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/corazaengine"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/inboxes-cig/bastion/internal/wafaudit"
	"gorm.io/gorm"
)

type WAFHandler struct {
	DB       *gorm.DB
	Settings *settings.Store
	Engine   *corazaengine.Engine
	Audit    *wafaudit.Store
}

type wafSettingsView struct {
	Engine             string `json:"engine"`
	ParanoiaLevel      int    `json:"paranoia_level"`
	AnomalyThreshold   int    `json:"anomaly_threshold"`
	RequestBodyLimitKB int    `json:"request_body_limit_kb"`
	DisabledRuleIDs    string `json:"disabled_rule_ids"`
	CustomRules        string `json:"custom_rules"`
	AuditEnabled       bool   `json:"audit_enabled"`
	AuditRetentionDays int    `json:"audit_retention_days"`
	EngineReady        bool   `json:"engine_ready"`
	EngineError        string `json:"engine_error"`
	CRSVersion         string `json:"crs_version"`
	CorazaVersion      string `json:"coraza_version"`
}

func (h *WAFHandler) view() wafSettingsView {
	cfg := h.Settings.Get().Security.WAF
	v := wafSettingsView{
		Engine:             cfg.Engine,
		ParanoiaLevel:      cfg.ParanoiaLevel,
		AnomalyThreshold:   cfg.AnomalyThreshold,
		RequestBodyLimitKB: cfg.RequestBodyLimitKB,
		DisabledRuleIDs:    cfg.DisabledRuleIDs,
		CustomRules:        cfg.CustomRules,
		AuditEnabled:       cfg.AuditLogEnabled(),
		AuditRetentionDays: cfg.AuditRetentionDays,
		CRSVersion:         corazaengine.CRSVersion,
		CorazaVersion:      corazaengine.CorazaVersion,
	}
	if h.Engine != nil {
		v.EngineReady = h.Engine.Ready()
		v.EngineError = h.Engine.LastError()
	}
	return v
}

func (h *WAFHandler) GetSettings(c *gin.Context) {
	v := h.view()
	if !isSuperadmin(c) {
		// Non-superadmins only need the effective engine for site inheritance.
		v.DisabledRuleIDs = ""
		v.CustomRules = ""
	}
	OK(c, v)
}

type wafSettingsRequest struct {
	Engine             string `json:"engine"`
	ParanoiaLevel      int    `json:"paranoia_level"`
	AnomalyThreshold   int    `json:"anomaly_threshold"`
	RequestBodyLimitKB int    `json:"request_body_limit_kb"`
	DisabledRuleIDs    string `json:"disabled_rule_ids"`
	CustomRules        string `json:"custom_rules"`
	AuditEnabled       bool   `json:"audit_enabled"`
	AuditRetentionDays int    `json:"audit_retention_days"`
}

func (h *WAFHandler) UpdateSettings(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req wafSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	engine := strings.ToLower(strings.TrimSpace(req.Engine))
	if engine != "regex" && engine != "coraza" {
		BadRequest(c, "engine must be regex or coraza")
		return
	}
	if req.ParanoiaLevel < 1 || req.ParanoiaLevel > 4 {
		BadRequest(c, "paranoia_level must be between 1 and 4")
		return
	}
	if req.AnomalyThreshold < 1 || req.AnomalyThreshold > 100 {
		BadRequest(c, "anomaly_threshold must be between 1 and 100")
		return
	}
	if req.RequestBodyLimitKB < 1 || req.RequestBodyLimitKB > settings.MaxRequestBodyLimitKB {
		BadRequest(c, "request_body_limit_kb must be between 1 and "+strconv.Itoa(settings.MaxRequestBodyLimitKB))
		return
	}
	if req.AuditRetentionDays < 1 || req.AuditRetentionDays > 365 {
		BadRequest(c, "audit_retention_days must be between 1 and 365")
		return
	}
	if len(req.DisabledRuleIDs) > 4096 {
		BadRequest(c, "disabled_rule_ids too long (max 4096 bytes)")
		return
	}
	if len(req.CustomRules) > 64*1024 {
		BadRequest(c, "custom_rules too long (max 64 KB)")
		return
	}
	auditEnabled := req.AuditEnabled
	w := settings.WAFConfig{
		Engine:             engine,
		ParanoiaLevel:      req.ParanoiaLevel,
		AnomalyThreshold:   req.AnomalyThreshold,
		RequestBodyLimitKB: req.RequestBodyLimitKB,
		DisabledRuleIDs:    req.DisabledRuleIDs,
		CustomRules:        req.CustomRules,
		AuditEnabled:       &auditEnabled,
		AuditRetentionDays: req.AuditRetentionDays,
	}
	if err := corazaengine.Validate(corazaengine.ConfigFromSettings(w)); err != nil {
		BadRequest(c, "Coraza-Konfiguration ungültig: "+err.Error())
		return
	}
	if err := h.Settings.UpdateWAF(w); err != nil {
		InternalError(c, err.Error())
		return
	}
	if h.Engine != nil {
		if err := h.Engine.Update(corazaengine.ConfigFromSettings(w)); err != nil {
			audit.SetDetail(c, "WAF-Einstellungen geändert (Coraza-Neuladen fehlgeschlagen: "+err.Error()+")")
			OK(c, h.view())
			return
		}
	}
	if h.Audit != nil {
		h.Audit.SetRetentionDays(req.AuditRetentionDays)
	}
	audit.SetDetail(c, "WAF-Einstellungen geändert")
	OK(c, h.view())
}

func (h *WAFHandler) ListAudit(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	rng := c.DefaultQuery("range", "24h")
	now := time.Now()
	var since time.Time
	switch rng {
	case "1h":
		since = now.Add(-time.Hour)
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "30d":
		since = now.AddDate(0, 0, -30)
	case "all":
	default:
		if rng != "24h" {
			rng = "24h"
		}
		since = now.Add(-24 * time.Hour)
	}
	limit := 100
	if n, err := strconv.Atoi(c.DefaultQuery("limit", "100")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	offset := 0
	if n, err := strconv.Atoi(c.DefaultQuery("offset", "0")); err == nil && n >= 0 {
		offset = n
	}

	q := h.DB.Model(&db.WAFLog{})
	if !since.IsZero() {
		q = q.Where("time >= ?", since)
	}
	if site := strings.TrimSpace(c.Query("site")); site != "" {
		q = q.Where("LOWER(domain) = ?", strings.ToLower(site))
	}
	if action := strings.TrimSpace(c.Query("action")); action != "" {
		q = q.Where("action = ?", action)
	}
	if rule := strings.TrimSpace(c.Query("rule")); rule != "" {
		q = q.Where("rule_id = ?", rule)
	}
	if ip := strings.TrimSpace(c.Query("ip")); ip != "" {
		q = q.Where("client_ip = ?", ip)
	}
	if needle := strings.ToLower(strings.TrimSpace(c.Query("q"))); needle != "" {
		like := "%" + needle + "%"
		q = q.Where("LOWER(message) LIKE ? OR LOWER(path) LIKE ? OR LOWER(data) LIKE ? OR LOWER(client_ip) LIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	var rows []db.WAFLog
	if err := q.Order("time DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	if rows == nil {
		rows = []db.WAFLog{}
	}
	OK(c, gin.H{"items": rows, "total": total, "limit": limit, "offset": offset, "range": rng})
}

func (h *WAFHandler) ClearAudit(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	if err := h.DB.Exec("DELETE FROM waf_logs").Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
