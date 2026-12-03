package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

type CertHandler struct {
	DB    *gorm.DB
	Certs *cert.Manager
}

type certRequest struct {
	Domain   string `json:"domain" binding:"required"`
	CertPEM  string `json:"cert_pem" binding:"required"`
	KeyPEM   string `json:"key_pem" binding:"required"`
	TenantID string `json:"tenant_id"`
}

func (h *CertHandler) List(c *gin.Context) {
	var certs []db.Certificate
	q := tenantScoped(c, h.DB.Select("id, tenant_id, domain, issuer, not_before, not_after, auto_renew, source, created_at"), "tenant_id")
	if err := q.Find(&certs).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, certs)
}

func (h *CertHandler) Upload(c *gin.Context) {
	var req certRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return
	}
	if cl.RoleName != "superadmin" {
		if cl.TenantID == nil {
			Forbidden(c, "forbidden")
			return
		}
		req.TenantID = cl.TenantID.String()
	}
	if err := h.Certs.AddManual(req.Domain, req.CertPEM, req.KeyPEM, req.TenantID); err != nil {
		BadRequest(c, err.Error())
		return
	}
	Created(c, gin.H{"domain": req.Domain, "status": "uploaded"})
}

type certUpdateRequest struct {
	Domain    *string `json:"domain"`
	TenantID  *string `json:"tenant_id"`
	AutoRenew *bool   `json:"auto_renew"`
	CertPEM   *string `json:"cert_pem"`
	KeyPEM    *string `json:"key_pem"`
}

func (h *CertHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var cert db.Certificate
	if err := h.DB.First(&cert, "id = ?", id).Error; err != nil {
		NotFound(c, "cert not found")
		return
	}
	if !canAccessTenant(c, &cert.TenantID) {
		NotFound(c, "cert not found")
		return
	}
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return
	}
	var req certUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}

	oldDomain := cert.Domain
	if req.Domain != nil {
		d := strings.TrimSpace(*req.Domain)
		if d == "" {
			BadRequest(c, "domain required")
			return
		}
		cert.Domain = d
	}
	if req.TenantID != nil {
		tid, err := uuid.Parse(*req.TenantID)
		if err != nil {
			BadRequest(c, "invalid tenant_id")
			return
		}
		if cl.RoleName != "superadmin" && (cl.TenantID == nil || *cl.TenantID != tid) {
			Forbidden(c, "forbidden")
			return
		}
		var tenant db.Tenant
		if err := h.DB.First(&tenant, "id = ?", tid).Error; err != nil {
			BadRequest(c, "tenant not found")
			return
		}
		cert.TenantID = tid
	}
	if req.AutoRenew != nil {
		cert.AutoRenew = *req.AutoRenew
	}
	replace := false
	if req.CertPEM != nil || req.KeyPEM != nil {
		if req.CertPEM == nil || req.KeyPEM == nil {
			BadRequest(c, "cert_pem and key_pem must be provided together")
			return
		}
		if strings.TrimSpace(*req.CertPEM) == "" || strings.TrimSpace(*req.KeyPEM) == "" {
			BadRequest(c, "cert_pem and key_pem must not be empty")
			return
		}
		if cert.Source != "manual" {
			BadRequest(c, "only manual certificates can be replaced")
			return
		}
		replace = true
	}
	if replace {
		if err := h.Certs.ReplaceManual(&cert, *req.CertPEM, *req.KeyPEM); err != nil {
			BadRequest(c, err.Error())
			return
		}
		if oldDomain != "" && !strings.EqualFold(oldDomain, cert.Domain) {
			h.Certs.ForgetDomain(oldDomain)
		}
		audit.SetDetail(c, "Zertifikat \""+cert.Domain+"\" ersetzt")
		OK(c, cert)
		return
	}
	if err := h.DB.Save(&cert).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	if cert.Source == "manual" && cert.CertPath != "" {
		if err := h.Certs.UpdateMeta(&cert); err != nil {
			InternalError(c, err.Error())
			return
		}
	}
	if oldDomain != "" && !strings.EqualFold(oldDomain, cert.Domain) {
		h.Certs.ForgetDomain(oldDomain)
		_ = h.Certs.LoadAll()
	}
	audit.SetDetail(c, "Zertifikat \""+cert.Domain+"\" geändert")
	OK(c, cert)
}

type issueRequest struct {
	SiteID   string   `json:"site_id"`
	Domain   string   `json:"domain"`
	Domains  []string `json:"domains"`
	Email    string   `json:"email" binding:"omitempty,email"`
	TenantID string   `json:"tenant_id"`
}

func (h *CertHandler) Issue(c *gin.Context) {
	var req issueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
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

	var domains []string
	siteID := req.SiteID
	if siteID == "" && (len(req.Domains) > 0 || req.Domain != "") && cl.RoleName != "superadmin" {
		Forbidden(c, "issuing certificates for free domains requires superadmin")
		return
	}
	if siteID != "" {
		var site db.Site
		if err := h.DB.First(&site, "id = ?", siteID).Error; err != nil {
			NotFound(c, "site not found")
			return
		}
		if !canAccessTenant(c, &site.TenantID) {
			NotFound(c, "site not found")
			return
		}
		domains = append(domains, site.Domain)
		for _, d := range site.ExtraDomains {
			domains = append(domains, d)
		}
		if tenantID == "" {
			tenantID = site.TenantID.String()
		}
	} else if len(req.Domains) > 0 {
		domains = req.Domains
	} else if req.Domain != "" {
		domains = []string{req.Domain}
	}
	if len(domains) == 0 {
		BadRequest(c, "no domains provided")
		return
	}

	valid := cert.FilterPublicDomains(domains)
	excluded := []string{}
	validSet := map[string]bool{}
	for _, d := range valid {
		validSet[d] = true
	}
	for _, d := range domains {
		if !validSet[d] {
			excluded = append(excluded, d)
		}
	}
	if len(valid) == 0 {
		BadRequest(c, "keine öffentlich gültige Domain (nur .local/.test/IP?)")
		return
	}

	if err := h.Certs.IssueLetsEncrypt(valid, req.Email, tenantID, siteID); err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, gin.H{"domains": valid, "excluded": excluded, "status": "issued"})
}

func (h *CertHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var cert db.Certificate
	if err := h.DB.First(&cert, "id = ?", id).Error; err != nil {
		NotFound(c, "cert not found")
		return
	}
	if !canAccessTenant(c, &cert.TenantID) {
		NotFound(c, "cert not found")
		return
	}
	if err := h.Certs.DeleteByID(cert.ID); err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "Zertifikat \""+cert.Domain+"\" gelöscht")
	c.Status(http.StatusNoContent)
}

func (h *CertHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var cert db.Certificate
	if err := h.DB.Select("id, tenant_id, domain, issuer, not_before, not_after, auto_renew, source, created_at").First(&cert, "id = ?", id).Error; err != nil {
		NotFound(c, "cert not found")
		return
	}
	if !canAccessTenant(c, &cert.TenantID) {
		NotFound(c, "cert not found")
		return
	}
	OK(c, cert)
}
