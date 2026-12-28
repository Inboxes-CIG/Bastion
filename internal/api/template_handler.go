package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/httpheaders"
	"github.com/inboxes-cig/bastion/internal/traffic"
	"gorm.io/gorm"
)

type TemplateHandler struct {
	DB                   *gorm.DB
	AllowPrivateUpstream bool
	AllowedUpstreamHosts []string
}

func (h *TemplateHandler) List(c *gin.Context) {
	var templates []db.SiteTemplate
	q := tenantScoped(c, h.DB, "tenant_id")
	if err := q.Find(&templates).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, templates)
}

func (h *TemplateHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var t db.SiteTemplate
	if err := h.DB.First(&t, "id = ?", id).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	if !canAccessTenant(c, &t.TenantID) {
		NotFound(c, "template not found")
		return
	}
	OK(c, t)
}

type templateRequest struct {
	TenantID                   string             `json:"tenant_id"`
	Name                       string             `json:"name" binding:"required"`
	Description                string             `json:"description"`
	UpstreamURL                *string            `json:"upstream_url"`
	UpstreamHost               *string            `json:"upstream_host"`
	UpstreamAutoScheme         *bool              `json:"upstream_auto_scheme"`
	UpstreamSNIFromHost        *bool              `json:"upstream_sni_from_host"`
	UpstreamInsecureSkipVerify *bool              `json:"upstream_insecure_skip_verify"`
	GeoIPEnabled               *bool              `json:"geoip_enabled"`
	GeoIPMode                  *string            `json:"geoip_mode"`
	GeoIPCountries             []string           `json:"geoip_countries"`
	HTTP2Enabled               *bool              `json:"http2_enabled"`
	HTTP3Enabled               *bool              `json:"http3_enabled"`
	ForceHTTPS                 *bool              `json:"force_https"`
	HSTSEnabled                *bool              `json:"hsts_enabled"`
	HSTSMaxAge                 *int               `json:"hsts_max_age"`
	WebSocketEnabled           *bool              `json:"websocket_enabled"`
	CompressionEnabled         *bool              `json:"compression_enabled"`
	RateLimitRPS               *int               `json:"rate_limit_rps"`
	RateLimitBurst             *int               `json:"rate_limit_burst"`
	MaxBodySizeMB              *int               `json:"max_body_size_mb"`
	CacheEnabled               *bool              `json:"cache_enabled"`
	CacheTTL                   *int               `json:"cache_ttl"`
	CacheMaxObjectKB           *int               `json:"cache_max_object_kb"`
	CacheForce                 *bool              `json:"cache_force"`
	CacheAllowCookie           *bool              `json:"cache_allow_cookie"`
	AuthEnabled                *bool              `json:"auth_enabled"`
	WAFMode                    *string            `json:"waf_mode"`
	MethodsMode                string             `json:"methods_mode"`
	AllowedMethods             []string           `json:"allowed_methods"`
	BotMode                    string             `json:"bot_mode"`
	BotAllow                   []string           `json:"bot_allow"`
	BotBlock                   []string           `json:"bot_block"`
	BotVerify                  *bool              `json:"bot_verify"`
	BotExempt                  *bool              `json:"bot_exempt"`
	BotGeoExempt               *bool              `json:"bot_geo_exempt"`
	CustomBotsMode             string             `json:"custom_bots_mode"`
	CustomBots                 []db.CustomBot     `json:"custom_bots"`
	CustomHeaders              map[string]string  `json:"custom_headers"`
	CustomFilters              *[]db.CustomFilter `json:"custom_filters"`
}

func (h *TemplateHandler) Create(c *gin.Context) {
	var req templateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.CustomFilters != nil {
		if err := validateCustomFilters(*req.CustomFilters); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	customHeaders, err := httpheaders.Sanitize(req.CustomHeaders)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	methodsMode, allowedMethods, err := traffic.NormalizeMethods(req.MethodsMode, req.AllowedMethods, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	botMode, botAllow, botBlock, err := normalizeBotPolicy(req.BotMode, req.BotAllow, req.BotBlock, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	customBotsMode, customBots, err := normalizeCustomBots(req.CustomBotsMode, req.CustomBots, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return
	}
	tenantID := req.TenantID
	if cl.RoleName != "superadmin" {
		if cl.TenantID == nil {
			Forbidden(c, "forbidden")
			return
		}
		tenantID = cl.TenantID.String()
	}
	if tenantID == "" {
		BadRequest(c, "tenant_id required")
		return
	}
	tid, err := uuid.Parse(tenantID)
	if err != nil {
		BadRequest(c, "invalid tenant_id")
		return
	}
	privateAllowed := false
	if req.UpstreamURL != nil && *req.UpstreamURL != "" {
		privateAllowed, err = validateUpstream(h.DB, tid, *req.UpstreamURL, h.AllowPrivateUpstream, h.AllowedUpstreamHosts)
		if err != nil {
			BadRequest(c, "upstream: "+err.Error())
			return
		}
	}
	t := db.SiteTemplate{
		TenantID:                   tid,
		Name:                       req.Name,
		Description:                req.Description,
		UpstreamURL:                req.UpstreamURL,
		UpstreamHost:               req.UpstreamHost,
		UpstreamAutoScheme:         req.UpstreamAutoScheme,
		UpstreamSNIFromHost:        req.UpstreamSNIFromHost,
		UpstreamInsecureSkipVerify: req.UpstreamInsecureSkipVerify,
		UpstreamAllowPrivate:       privateAllowed,
		GeoIPEnabled:               req.GeoIPEnabled,
		GeoIPMode:                  req.GeoIPMode,
		GeoIPCountries:             db.StringArray(req.GeoIPCountries),
		HTTP2Enabled:               req.HTTP2Enabled,
		HTTP3Enabled:               req.HTTP3Enabled,
		ForceHTTPS:                 req.ForceHTTPS,
		HSTSEnabled:                req.HSTSEnabled,
		HSTSMaxAge:                 req.HSTSMaxAge,
		WebSocketEnabled:           req.WebSocketEnabled,
		CompressionEnabled:         req.CompressionEnabled,
		RateLimitRPS:               req.RateLimitRPS,
		RateLimitBurst:             req.RateLimitBurst,
		MaxBodySizeMB:              req.MaxBodySizeMB,
		CacheEnabled:               req.CacheEnabled,
		CacheTTL:                   req.CacheTTL,
		CacheMaxObjectKB:           req.CacheMaxObjectKB,
		CacheForce:                 req.CacheForce,
		CacheAllowCookie:           req.CacheAllowCookie,
		AuthEnabled:                req.AuthEnabled,
		WAFMode:                    normalizeWAFMode(req.WAFMode),
		MethodsMode:                methodsMode,
		AllowedMethods:             db.StringArray(allowedMethods),
		BotMode:                    botMode,
		BotAllow:                   botAllow,
		BotBlock:                   botBlock,
		BotVerify:                  req.BotVerify,
		BotExempt:                  req.BotExempt,
		BotGeoExempt:               req.BotGeoExempt,
		CustomBotsMode:             customBotsMode,
		CustomBots:                 customBots,
		CustomHeaders:              customHeaders,
		CustomFilters:              filterList(req.CustomFilters),
	}
	if err := h.DB.Create(&t).Error; err != nil {
		BadRequest(c, err.Error())
		return
	}
	Created(c, t)
}

func (h *TemplateHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var t db.SiteTemplate
	if err := h.DB.First(&t, "id = ?", id).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	if !canAccessTenant(c, &t.TenantID) {
		NotFound(c, "template not found")
		return
	}
	var req templateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.CustomFilters != nil {
		if err := validateCustomFilters(*req.CustomFilters); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	customHeaders, err := httpheaders.Sanitize(req.CustomHeaders)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.Name != "" {
		t.Name = req.Name
	}
	t.Description = req.Description
	// Update pointer fields (nil means clear override -> inherit nothing, template always defines)
	if req.UpstreamURL != nil {
		if *req.UpstreamURL == "" {
			t.UpstreamURL = nil
			t.UpstreamAllowPrivate = false
		} else {
			privateAllowed, err := validateUpstream(h.DB, t.TenantID, *req.UpstreamURL, h.AllowPrivateUpstream, h.AllowedUpstreamHosts)
			if err != nil {
				BadRequest(c, "upstream: "+err.Error())
				return
			}
			t.UpstreamURL = req.UpstreamURL
			t.UpstreamAllowPrivate = privateAllowed
		}
	}
	t.UpstreamHost = req.UpstreamHost
	t.UpstreamAutoScheme = req.UpstreamAutoScheme
	t.UpstreamSNIFromHost = req.UpstreamSNIFromHost
	t.UpstreamInsecureSkipVerify = req.UpstreamInsecureSkipVerify
	t.GeoIPEnabled = req.GeoIPEnabled
	t.GeoIPMode = req.GeoIPMode
	t.GeoIPCountries = db.StringArray(req.GeoIPCountries)
	t.HTTP2Enabled = req.HTTP2Enabled
	t.HTTP3Enabled = req.HTTP3Enabled
	t.ForceHTTPS = req.ForceHTTPS
	t.HSTSEnabled = req.HSTSEnabled
	t.HSTSMaxAge = req.HSTSMaxAge
	t.WebSocketEnabled = req.WebSocketEnabled
	t.CompressionEnabled = req.CompressionEnabled
	t.RateLimitRPS = req.RateLimitRPS
	t.RateLimitBurst = req.RateLimitBurst
	t.MaxBodySizeMB = req.MaxBodySizeMB
	t.CacheEnabled = req.CacheEnabled
	t.CacheTTL = req.CacheTTL
	t.CacheMaxObjectKB = req.CacheMaxObjectKB
	t.CacheForce = req.CacheForce
	t.CacheAllowCookie = req.CacheAllowCookie
	t.AuthEnabled = req.AuthEnabled
	t.WAFMode = normalizeWAFMode(req.WAFMode)
	if req.MethodsMode != "" || req.AllowedMethods != nil {
		mode, list, err := traffic.NormalizeMethods(req.MethodsMode, req.AllowedMethods, false)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		t.MethodsMode = mode
		t.AllowedMethods = db.StringArray(list)
	}
	if req.BotMode != "" || req.BotAllow != nil || req.BotBlock != nil {
		mode, allow, block, err := normalizeBotPolicy(req.BotMode, req.BotAllow, req.BotBlock, false)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		t.BotMode = mode
		t.BotAllow = allow
		t.BotBlock = block
	}
	if req.BotVerify != nil {
		t.BotVerify = req.BotVerify
	}
	if req.BotExempt != nil {
		t.BotExempt = req.BotExempt
	}
	if req.BotGeoExempt != nil {
		t.BotGeoExempt = req.BotGeoExempt
	}
	if req.CustomBotsMode != "" || req.CustomBots != nil {
		mode, rules, err := normalizeCustomBots(req.CustomBotsMode, req.CustomBots, false)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		t.CustomBotsMode = mode
		t.CustomBots = rules
	}
	t.CustomHeaders = customHeaders
	t.CustomFilters = filterList(req.CustomFilters)

	if err := h.DB.Save(&t).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, t)
}

func (h *TemplateHandler) Copy(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var src db.SiteTemplate
	if err := h.DB.First(&src, "id = ?", id).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	if !canAccessTenant(c, &src.TenantID) {
		NotFound(c, "template not found")
		return
	}
	now := time.Now()
	dup := src
	dup.ID = uuid.New()
	dup.Name = src.Name + " (Kopie)"
	dup.CreatedAt = now
	dup.UpdatedAt = now
	if err := h.DB.Create(&dup).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, fmt.Sprintf("Template %q kopiert", src.Name))
	Created(c, dup)
}

func (h *TemplateHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	// Detach sites from this template
	var tpl db.SiteTemplate
	if err := h.DB.First(&tpl, "id = ?", id).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	if !canAccessTenant(c, &tpl.TenantID) {
		NotFound(c, "template not found")
		return
	}
	audit.SetDetail(c, fmt.Sprintf("Template %q gelöscht", tpl.Name))
	h.DB.Model(&db.Site{}).Where("template_id = ?", id).Update("template_id", nil)
	if err := h.DB.Delete(&db.SiteTemplate{}, "id = ?", id).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
