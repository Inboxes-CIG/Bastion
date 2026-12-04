package api

import (
	"fmt"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/certnotify"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/notify"
	"github.com/inboxes-cig/bastion/internal/settings"
	"gorm.io/gorm"
)

type NotificationHandler struct {
	DB       *gorm.DB
	Settings *settings.Store
	Notifier *certnotify.Service
}

type notificationsView struct {
	Enabled            bool     `json:"enabled"`
	Host               string   `json:"host"`
	Port               int      `json:"port"`
	TLS                string   `json:"tls"`
	Username           string   `json:"username"`
	HasPassword        bool     `json:"has_password"`
	From               string   `json:"from"`
	FallbackRecipients []string `json:"fallback_recipients"`
	DefaultDaysBefore  int      `json:"default_days_before"`
	IncludeSelfSigned  bool     `json:"include_self_signed"`
}

func viewNotifications(n settings.Notifications) notificationsView {
	return notificationsView{
		Enabled:            n.Enabled,
		Host:               n.Host,
		Port:               n.Port,
		TLS:                n.TLS,
		Username:           n.Username,
		HasPassword:        n.Password != "",
		From:               n.From,
		FallbackRecipients: append([]string(nil), n.FallbackRecipients...),
		DefaultDaysBefore:  n.DefaultDaysBefore,
		IncludeSelfSigned:  n.IncludeSelfSigned,
	}
}

func (h *NotificationHandler) GetGlobal(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	OK(c, viewNotifications(h.Settings.Get().Notifications))
}

type notificationsRequest struct {
	Enabled            bool     `json:"enabled"`
	Host               string   `json:"host"`
	Port               int      `json:"port"`
	TLS                string   `json:"tls"`
	Username           string   `json:"username"`
	Password           string   `json:"password"`
	ClearPassword      bool     `json:"clear_password"`
	From               string   `json:"from"`
	FallbackRecipients []string `json:"fallback_recipients"`
	DefaultDaysBefore  int      `json:"default_days_before"`
	IncludeSelfSigned  bool     `json:"include_self_signed"`
}

func (h *NotificationHandler) UpdateGlobal(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req notificationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.DefaultDaysBefore != 0 && (req.DefaultDaysBefore < 10 || req.DefaultDaysBefore > 40) {
		BadRequest(c, "default_days_before must be between 10 and 40")
		return
	}
	if req.Port < 0 || req.Port > 65535 {
		BadRequest(c, "invalid SMTP port")
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.TLS)) {
	case "", "none", "starttls", "tls":
	default:
		BadRequest(c, "invalid SMTP encryption mode")
		return
	}
	if req.Enabled {
		if strings.TrimSpace(req.Host) == "" {
			BadRequest(c, "SMTP host required")
			return
		}
		if strings.TrimSpace(req.From) == "" {
			BadRequest(c, "sender address required")
			return
		}
		if _, err := mail.ParseAddress(req.From); err != nil {
			BadRequest(c, "invalid sender address")
			return
		}
	}
	if len(req.FallbackRecipients) > 20 {
		BadRequest(c, "at most 20 fallback recipients")
		return
	}
	if _, err := notify.ParseRecipients(req.FallbackRecipients); err != nil {
		BadRequest(c, err.Error())
		return
	}

	current := h.Settings.Get().Notifications
	n := settings.Notifications{
		Enabled:            req.Enabled,
		Host:               req.Host,
		Port:               req.Port,
		TLS:                req.TLS,
		Username:           req.Username,
		From:               req.From,
		FallbackRecipients: req.FallbackRecipients,
		DefaultDaysBefore:  req.DefaultDaysBefore,
		IncludeSelfSigned:  req.IncludeSelfSigned,
	}
	if req.Password != "" {
		n.Password = req.Password
	} else if !req.ClearPassword {
		n.Password = current.Password
	}
	if err := h.Settings.UpdateNotifications(n); err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "SMTP- und Benachrichtigungseinstellungen geändert")
	OK(c, viewNotifications(h.Settings.Get().Notifications))
}

type notificationTestRequest struct {
	To string `json:"to"`
}

func (h *NotificationHandler) Test(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req notificationTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	cfg := h.Settings.Get().Notifications
	to := []string{req.To}
	if strings.TrimSpace(req.To) == "" {
		to = cfg.FallbackRecipients
	}
	recipients, err := notify.ParseRecipients(to)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if len(recipients) == 0 {
		BadRequest(c, "no test recipient configured")
		return
	}
	if err := notify.New(cfg).Send(recipients, "Bastion Testnachricht", "Dies ist eine Testnachricht von Bastion.\n\nWenn du sie erhältst, funktioniert der SMTP-Versand.\n"); err != nil {
		BadRequest(c, err.Error())
		return
	}
	audit.SetDetail(c, "Test-E-Mail an "+strings.Join(recipients, ", ")+" gesendet")
	OK(c, gin.H{"status": "sent", "recipients": recipients})
}

func (h *NotificationHandler) Check(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	if h.Notifier == nil {
		BadRequest(c, "notifier not available")
		return
	}
	res, err := h.Notifier.Check()
	if err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, fmt.Sprintf("Ablaufprüfung: %d gesendet, %d fehlgeschlagen", res.Sent, res.Failed))
	OK(c, res)
}

type tenantNotifyView struct {
	TenantID         string   `json:"tenant_id"`
	Name             string   `json:"name"`
	NotifyEnabled    bool     `json:"notify_enabled"`
	NotifyRecipients []string `json:"notify_recipients"`
	NotifyDaysBefore int      `json:"notify_days_before"`
}

func viewTenantNotify(t db.Tenant) tenantNotifyView {
	return tenantNotifyView{
		TenantID:         t.ID.String(),
		Name:             t.Name,
		NotifyEnabled:    t.NotifyEnabled,
		NotifyRecipients: append([]string(nil), t.NotifyRecipients...),
		NotifyDaysBefore: t.NotifyDaysBefore,
	}
}

func (h *NotificationHandler) tenantID(c *gin.Context, requested string) (uuid.UUID, bool) {
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return uuid.Nil, false
	}
	if cl.RoleName == "superadmin" {
		if strings.TrimSpace(requested) == "" {
			BadRequest(c, "tenant_id required")
			return uuid.Nil, false
		}
		id, err := uuid.Parse(requested)
		if err != nil {
			BadRequest(c, "invalid tenant_id")
			return uuid.Nil, false
		}
		return id, true
	}
	if cl.TenantID == nil {
		Forbidden(c, "forbidden")
		return uuid.Nil, false
	}
	if strings.TrimSpace(requested) != "" && requested != cl.TenantID.String() {
		Forbidden(c, "forbidden")
		return uuid.Nil, false
	}
	return *cl.TenantID, true
}

func (h *NotificationHandler) GetTenant(c *gin.Context) {
	id, ok := h.tenantID(c, c.Query("tenant_id"))
	if !ok {
		return
	}
	var tenant db.Tenant
	if err := h.DB.First(&tenant, "id = ?", id).Error; err != nil {
		NotFound(c, "tenant not found")
		return
	}
	if !canAccessTenant(c, &tenant.ID) {
		NotFound(c, "tenant not found")
		return
	}
	OK(c, viewTenantNotify(tenant))
}

type tenantNotifyRequest struct {
	TenantID         string   `json:"tenant_id"`
	NotifyEnabled    bool     `json:"notify_enabled"`
	NotifyRecipients []string `json:"notify_recipients"`
	NotifyDaysBefore int      `json:"notify_days_before"`
}

func (h *NotificationHandler) UpdateTenant(c *gin.Context) {
	var req tenantNotifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.TenantID == "" {
		req.TenantID = c.Query("tenant_id")
	}
	id, ok := h.tenantID(c, req.TenantID)
	if !ok {
		return
	}
	if req.NotifyDaysBefore < 10 || req.NotifyDaysBefore > 40 {
		BadRequest(c, "notify_days_before must be between 10 and 40")
		return
	}
	if len(req.NotifyRecipients) > 20 {
		BadRequest(c, "at most 20 recipients")
		return
	}
	recipients, err := notify.ParseRecipients(req.NotifyRecipients)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	var tenant db.Tenant
	if err := h.DB.First(&tenant, "id = ?", id).Error; err != nil {
		NotFound(c, "tenant not found")
		return
	}
	if !canAccessTenant(c, &tenant.ID) {
		NotFound(c, "tenant not found")
		return
	}
	tenant.NotifyEnabled = req.NotifyEnabled
	tenant.NotifyRecipients = db.StringArray(recipients)
	tenant.NotifyDaysBefore = req.NotifyDaysBefore
	if err := h.DB.Save(&tenant).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "Zertifikat-Benachrichtigungen für Tenant \""+tenant.Name+"\" geändert")
	OK(c, viewTenantNotify(tenant))
}
