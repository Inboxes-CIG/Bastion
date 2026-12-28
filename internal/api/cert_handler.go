package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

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
	CSRPEM   string `json:"csr_pem"`
	TenantID string `json:"tenant_id"`
}

// certDetailResponse extends the certificate metadata with PEM data for
// authorized administrators (edit view). List responses never include keys.
type certDetailResponse struct {
	*db.Certificate
	CertPEM string `json:"cert_pem,omitempty"`
	KeyPEM  string `json:"key_pem,omitempty"`
	CSRPEM  string `json:"csr_pem,omitempty"`
}

func (h *CertHandler) List(c *gin.Context) {
	var certs []db.Certificate
	q := tenantScoped(c, h.DB.Select("id, tenant_id, site_id, acme_provider_id, acme_group_key, domain, issuer, not_before, not_after, auto_renew, source, email, csr_pem, csr_path, created_at"), "tenant_id")
	if err := q.Find(&certs).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	for i := range certs {
		certs[i].HasCSR = h.Certs.HasCSR(&certs[i])
	}
	h.fillCertDomains(certs)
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
	if err := h.Certs.AddManual(req.Domain, req.CertPEM, req.KeyPEM, req.CSRPEM, req.TenantID); err != nil {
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
	CSRPEM    *string `json:"csr_pem"`
}

func (h *CertHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var crt db.Certificate
	if err := h.DB.First(&crt, "id = ?", id).Error; err != nil {
		NotFound(c, "crt not found")
		return
	}
	if !canAccessTenant(c, &crt.TenantID) {
		NotFound(c, "crt not found")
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
	if req.CSRPEM != nil && crt.Source != "manual" {
		BadRequest(c, "only manual certificates can store a CSR")
		return
	}

	oldDomain := crt.Domain
	if req.Domain != nil {
		d := strings.TrimSpace(*req.Domain)
		if d == "" {
			BadRequest(c, "domain required")
			return
		}
		if cert.IsACMESource(crt.Source) && !strings.EqualFold(d, crt.Domain) {
			BadRequest(c, "domain of ACME certificates cannot be changed; re-issue instead")
			return
		}
		crt.Domain = d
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
		crt.TenantID = tid
	}
	if req.AutoRenew != nil {
		if crt.Source == cert.SourceLetsEncrypt {
			// Let's Encrypt certificates are always renewed; free certificates
			// do not create costs and the existing behavior is kept.
			crt.AutoRenew = true
		} else {
			crt.AutoRenew = *req.AutoRenew
		}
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
		if crt.Source != "manual" {
			BadRequest(c, "only manual certificates can be replaced")
			return
		}
		replace = true
	}
	if replace {
		csr := ""
		if req.CSRPEM != nil {
			csr = *req.CSRPEM
		}
		if err := h.Certs.ReplaceManualWithCSR(&crt, *req.CertPEM, *req.KeyPEM, csr, req.CSRPEM != nil); err != nil {
			BadRequest(c, err.Error())
			return
		}
		if oldDomain != "" && !strings.EqualFold(oldDomain, crt.Domain) {
			h.Certs.ForgetDomain(oldDomain)
		}
		audit.SetDetail(c, "Zertifikat \""+crt.Domain+"\" ersetzt")
		OK(c, crt)
		return
	}
	if err := h.DB.Save(&crt).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	if crt.Source == "manual" || crt.Source == "selfsigned" {
		if err := h.Certs.UpdateMeta(&crt); err != nil {
			InternalError(c, err.Error())
			return
		}
	}
	if req.CSRPEM != nil {
		if crt.Source != "manual" {
			BadRequest(c, "only manual certificates can store a CSR")
			return
		}
		if err := h.Certs.SetCSR(&crt, *req.CSRPEM); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	if oldDomain != "" && !strings.EqualFold(oldDomain, crt.Domain) {
		h.Certs.ForgetDomain(oldDomain)
		_ = h.Certs.LoadAll()
	}
	audit.SetDetail(c, "Zertifikat \""+crt.Domain+"\" geändert")
	OK(c, crt)
}

type issueRequest struct {
	SiteID         string            `json:"site_id"`
	Domain         string            `json:"domain"`
	Domains        []string          `json:"domains"`
	Email          string            `json:"email" binding:"omitempty,email"`
	TenantID       string            `json:"tenant_id"`
	ACMEProviderID string            `json:"acme_provider_id"`
	Mode           string            `json:"mode"`
	GroupProviders map[string]string `json:"group_providers"`
}

type issueGroupResult struct {
	Key           string   `json:"key"`
	Domains       []string `json:"domains"`
	ProviderID    string   `json:"provider_id"`
	CertificateID string   `json:"certificate_id,omitempty"`
	OK            bool     `json:"ok"`
	Error         string   `json:"error,omitempty"`
}

func normalizeIssueProviderID(providerID string) string {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" || strings.EqualFold(providerID, cert.BuiltinACMEProviderID) {
		return cert.BuiltinACMEProviderID
	}
	return providerID
}

func hasWildcardDomain(domains []string) string {
	for _, d := range domains {
		if strings.HasPrefix(strings.TrimSpace(strings.ToLower(d)), "*.") {
			return d
		}
	}
	return ""
}

func normalizeCertMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		mode = "combined"
	}
	if mode != "combined" && mode != "per_domain" {
		return "", fmt.Errorf("cert_mode must be combined or per_domain")
	}
	return mode, nil
}

func certNameCoversHost(name, host string) bool {
	n := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if n == "" || h == "" {
		return false
	}
	if n == h {
		return true
	}
	if strings.HasPrefix(n, "*.") {
		suffix := n[1:]
		if !strings.HasSuffix(h, suffix) || len(h) <= len(suffix) {
			return false
		}
		return !strings.Contains(h[:len(h)-len(suffix)], ".")
	}
	return false
}

func certCoverageMissing(names, domains []string) string {
	for _, d := range domains {
		covered := false
		for _, n := range names {
			if certNameCoversHost(n, d) {
				covered = true
				break
			}
		}
		if !covered {
			return d
		}
	}
	return ""
}

func parseManualCertSelection(selection string) (string, bool) {
	s := strings.TrimSpace(selection)
	const prefix = "manual:"
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return strings.TrimSpace(s[len(prefix):]), true
	}
	return "", false
}

func isManualAssignableSource(source string) bool {
	return source == "manual" || source == "selfsigned"
}

func (h *CertHandler) fillCertDomains(certs []db.Certificate) {
	if len(certs) == 0 || h.Certs == nil {
		return
	}
	ids := make([]uuid.UUID, len(certs))
	for i := range certs {
		ids[i] = certs[i].ID
	}
	var full []db.Certificate
	if err := h.DB.Select("id, domain, cert_pem, key_pem, cert_path, key_path").Where("id IN ?", ids).Find(&full).Error; err != nil {
		return
	}
	byID := make(map[uuid.UUID]db.Certificate, len(full))
	for _, c := range full {
		byID[c.ID] = c
	}
	for i := range certs {
		c := certs[i]
		if f, ok := byID[c.ID]; ok {
			c = f
		}
		certs[i].Domains = h.Certs.Names(&c)
	}
}

func (h *CertHandler) certDomains(cert *db.Certificate) []string {
	if cert == nil || h.Certs == nil {
		return nil
	}
	var full db.Certificate
	if err := h.DB.Select("id, domain, cert_pem, key_pem, cert_path, key_path").First(&full, "id = ?", cert.ID).Error; err == nil {
		return h.Certs.Names(&full)
	}
	return h.Certs.Names(cert)
}

// findMatchingManualCert returns the best tenant manual/self-signed
// certificate covering all domains of a group. It is used when "manual" is
// selected without an explicit certificate id, so an existing matching
// certificate is assigned automatically.
func (h *CertHandler) findMatchingManualCert(site *db.Site, cl *auth.Claims, domains []string) *db.Certificate {
	if h.DB == nil || site == nil || len(domains) == 0 {
		return nil
	}
	q := h.DB.Where("source IN ?", []string{"manual", "selfsigned"})
	if cl != nil && cl.RoleName == "superadmin" {
		q = q.Where("tenant_id IN ?", []uuid.UUID{site.TenantID, uuid.Nil})
	} else {
		q = q.Where("tenant_id = ?", site.TenantID)
	}
	var certs []db.Certificate
	if err := q.Find(&certs).Error; err != nil {
		return nil
	}
	var best *db.Certificate
	for i := range certs {
		c := &certs[i]
		if c.NotAfter != nil && !c.NotAfter.After(time.Now()) {
			continue
		}
		if certCoverageMissing(h.certDomains(c), domains) != "" {
			continue
		}
		if best == nil {
			best = c
			continue
		}
		// Prefer purchased/manual certificates over self-signed, then the one
		// valid for the longest time.
		if (best.Source != "manual" && c.Source == "manual") ||
			(best.Source == c.Source && c.NotAfter != nil && (best.NotAfter == nil || c.NotAfter.After(*best.NotAfter))) {
			best = c
		}
	}
	return best
}

func (h *CertHandler) deleteOtherSiteACMECerts(siteID uuid.UUID, keep map[uuid.UUID]bool) error {
	var certs []db.Certificate
	if err := h.DB.Where("site_id = ? AND source IN ?", siteID, []string{cert.SourceLetsEncrypt, cert.SourceACME}).Find(&certs).Error; err != nil {
		return err
	}
	for _, c := range certs {
		if keep[c.ID] {
			continue
		}
		_ = h.Certs.DeleteByID(c.ID)
	}
	return nil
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
	var site db.Site
	hasSite := false
	if siteID == "" && (len(req.Domains) > 0 || req.Domain != "") && cl.RoleName != "superadmin" {
		Forbidden(c, "issuing certificates for free domains requires superadmin")
		return
	}
	if siteID != "" {
		if err := h.DB.First(&site, "id = ?", siteID).Error; err != nil {
			NotFound(c, "site not found")
			return
		}
		if !canAccessTenant(c, &site.TenantID) {
			NotFound(c, "site not found")
			return
		}
		hasSite = true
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
	defaultProvider := normalizeIssueProviderID(req.ACMEProviderID)
	mode := strings.ToLower(strings.TrimSpace(req.Mode))

	// Per-domain certificate mode: create one certificate per configured
	// domain group (apex + www only when www is actually configured). A group
	// may instead use a manual (purchased) certificate or no certificate.
	if hasSite && mode == "per_domain" {
		groups := cert.GroupSiteDomains(domains)
		if len(groups) == 0 {
			BadRequest(c, "no domains provided")
			return
		}
		results := make([]issueGroupResult, 0, len(groups))
		configs := make(map[string]string, len(groups))
		keep := map[uuid.UUID]bool{}
		successCount := 0
		for _, g := range groups {
			selection := defaultProvider
			if v, ok := req.GroupProviders[g.Key]; ok && strings.TrimSpace(v) != "" {
				selection = strings.TrimSpace(v)
			}
			res := issueGroupResult{Key: g.Key, Domains: g.Domains, ProviderID: selection}
			if strings.EqualFold(selection, "none") {
				res.ProviderID = "none"
				res.OK = true
				configs[g.Key] = "none"
				successCount++
				results = append(results, res)
				continue
			}
			if strings.EqualFold(selection, "manual") {
				if matched := h.findMatchingManualCert(&site, cl, g.Domains); matched != nil {
					selection = "manual:" + matched.ID.String()
					res.ProviderID = "manual"
				} else {
					res.ProviderID = "manual"
					res.Error = "manual certificate not selected"
					configs[g.Key] = "manual"
					results = append(results, res)
					continue
				}
			}
			if rawCertID, isManual := parseManualCertSelection(selection); isManual {
				res.ProviderID = "manual"
				cid, err := uuid.Parse(rawCertID)
				if err != nil {
					res.Error = "invalid manual certificate id"
					results = append(results, res)
					continue
				}
				configs[g.Key] = "manual:" + cid.String()
				var crt db.Certificate
				if err := h.DB.First(&crt, "id = ?", cid).Error; err != nil {
					res.Error = "manual certificate not found"
					results = append(results, res)
					continue
				}
				if !isManualAssignableSource(crt.Source) {
					res.Error = "selected certificate is not a manual or self-signed certificate"
					results = append(results, res)
					continue
				}
				if crt.TenantID != site.TenantID && !(cl.RoleName == "superadmin" && crt.TenantID == uuid.Nil) {
					res.Error = "manual certificate belongs to another tenant"
					results = append(results, res)
					continue
				}
				if crt.NotAfter != nil && !crt.NotAfter.After(time.Now()) {
					res.Error = "manual certificate is expired"
					results = append(results, res)
					continue
				}
				res.OK = true
				res.CertificateID = crt.ID.String()
				configs[g.Key] = "manual:" + crt.ID.String()
				successCount++
				results = append(results, res)
				continue
			}
			providerID := normalizeIssueProviderID(selection)
			res.ProviderID = providerID
			configs[g.Key] = providerID
			if w := hasWildcardDomain(g.Domains); w != "" {
				res.Error = fmt.Sprintf("wildcard domain %q requires DNS-01 (not supported yet)", w)
				results = append(results, res)
				continue
			}
			valid := cert.FilterPublicDomains(g.Domains)
			if len(valid) == 0 {
				res.Error = "keine öffentlich gültige Domain (nur .local/.test/IP?)"
				results = append(results, res)
				continue
			}
			saved, err := h.Certs.IssueACME(cert.IssueRequest{
				ProviderID: providerID,
				Domains:    valid,
				Email:      req.Email,
				TenantID:   tenantID,
				SiteID:     siteID,
				GroupKey:   g.Key,
			})
			if err != nil {
				res.Error = err.Error()
			} else {
				res.OK = true
				res.CertificateID = saved.ID.String()
				keep[saved.ID] = true
				successCount++
			}
			results = append(results, res)
		}
		status := "issued"
		if successCount == 0 {
			status = "failed"
		} else if successCount < len(groups) {
			status = "partial"
		}
		sid, _ := uuid.Parse(siteID)
		if status == "issued" {
			// Remove old ACME certificates that are not kept (including old
			// group certificates replaced by manual/none choices). Manual
			// certificates in the library are never deleted here.
			_ = h.deleteOtherSiteACMECerts(sid, keep)
			if site.CertID != nil {
				var legacy db.Certificate
				if err := h.DB.First(&legacy, "id = ?", *site.CertID).Error; err == nil && cert.IsACMESource(legacy.Source) {
					_ = h.Certs.DeleteByID(legacy.ID)
				}
			}
			var firstCertID *uuid.UUID
			for _, res := range results {
				if res.OK && res.CertificateID != "" {
					if id, err := uuid.Parse(res.CertificateID); err == nil {
						firstCertID = &id
						break
					}
				}
			}
			siteUpdate := db.Site{CertMode: "per_domain", CertGroupConfigs: configs, CertID: firstCertID}
			if err := h.DB.Model(&db.Site{}).Where("id = ?", sid).Select("cert_mode", "cert_group_configs", "cert_id").Updates(&siteUpdate).Error; err != nil {
				InternalError(c, err.Error())
				return
			}
			_ = h.Certs.LoadAll()
		} else {
			// Keep the mode and per-group selections even when one group could
			// not be issued (e.g. DNS not ready for Let's Encrypt). Existing
			// certificates and site.cert_id stay untouched until a full success.
			siteUpdate := db.Site{CertMode: "per_domain", CertGroupConfigs: configs}
			if err := h.DB.Model(&db.Site{}).Where("id = ?", sid).Select("cert_mode", "cert_group_configs").Updates(&siteUpdate).Error; err != nil {
				InternalError(c, err.Error())
				return
			}
		}
		OK(c, gin.H{
			"status":   status,
			"mode":     "per_domain",
			"domains":  domains,
			"excluded": []string{},
			"results":  results,
			"success":  successCount,
			"failed":   len(groups) - successCount,
		})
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
	if w := hasWildcardDomain(domains); w != "" {
		BadRequest(c, fmt.Sprintf("wildcard domain %q requires DNS-01 (not supported yet)", w))
		return
	}
	if len(valid) == 0 {
		BadRequest(c, "keine öffentlich gültige Domain (nur .local/.test/IP?)")
		return
	}

	groupKey := ""
	if hasSite {
		groupKey = cert.ACMEGroupAll
	}
	saved, err := h.Certs.IssueACME(cert.IssueRequest{
		ProviderID: defaultProvider,
		Domains:    valid,
		Email:      req.Email,
		TenantID:   tenantID,
		SiteID:     siteID,
		GroupKey:   groupKey,
	})
	if err != nil {
		InternalError(c, err.Error())
		return
	}
	if hasSite {
		sid, _ := uuid.Parse(siteID)
		_ = h.deleteOtherSiteACMECerts(sid, map[uuid.UUID]bool{saved.ID: true})
		_ = h.DB.Model(&db.Site{}).Where("id = ?", sid).Update("cert_mode", "combined").Error
		_ = h.Certs.LoadAll()
	}
	OK(c, gin.H{
		"domains":        valid,
		"excluded":       excluded,
		"status":         "issued",
		"certificate_id": saved.ID.String(),
		"provider_id":    defaultProvider,
	})
}

type selfSignedRequest struct {
	Domains      []string `json:"domains"`
	Domain       string   `json:"domain"`
	SiteID       string   `json:"site_id"`
	ValidityDays int      `json:"validity_days"`
	KeyType      string   `json:"key_type"`
	TenantID     string   `json:"tenant_id"`
}

// SelfSigned creates a self-signed certificate, optionally for a site and
// assigning it to that site in one step.
func (h *CertHandler) SelfSigned(c *gin.Context) {
	var req selfSignedRequest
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
	var domains []string
	var site *db.Site
	if req.SiteID != "" {
		var s db.Site
		if err := h.DB.First(&s, "id = ?", req.SiteID).Error; err != nil {
			NotFound(c, "site not found")
			return
		}
		if !canAccessTenant(c, &s.TenantID) {
			NotFound(c, "site not found")
			return
		}
		site = &s
		domains = append(domains, s.Domain)
		domains = append(domains, s.ExtraDomains...)
		tenantID = s.TenantID.String()
	} else {
		if cl.RoleName != "superadmin" {
			Forbidden(c, "creating self-signed certificates for free domains requires superadmin")
			return
		}
		if len(req.Domains) > 0 {
			domains = req.Domains
		} else if req.Domain != "" {
			domains = []string{req.Domain}
		}
	}
	if len(domains) == 0 {
		BadRequest(c, "no domains provided")
		return
	}
	if cl.RoleName != "superadmin" {
		if cl.TenantID == nil {
			Forbidden(c, "forbidden")
			return
		}
		tenantID = cl.TenantID.String()
	}

	crt, err := h.Certs.CreateSelfSigned(domains, req.ValidityDays, req.KeyType, tenantID)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if site != nil {
		if err := h.DB.Model(site).Update("cert_id", crt.ID).Error; err != nil {
			InternalError(c, err.Error())
			return
		}
	}
	audit.SetDetail(c, "Selbstsigniertes Zertifikat \""+crt.Domain+"\" erstellt")
	Created(c, crt)
}

// DownloadCSR returns the stored CSR for a manual certificate.
func (h *CertHandler) DownloadCSR(c *gin.Context) {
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
	csr, err := h.Certs.ReadCSR(&cert)
	if err != nil || strings.TrimSpace(csr) == "" {
		NotFound(c, "csr not found")
		return
	}
	name := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(cert.Domain)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".csr"))
	c.Data(http.StatusOK, "application/pkcs10", []byte(csr))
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
	if err := h.DB.First(&cert, "id = ?", id).Error; err != nil {
		NotFound(c, "cert not found")
		return
	}
	if !canAccessTenant(c, &cert.TenantID) {
		NotFound(c, "cert not found")
		return
	}
	cert.HasCSR = h.Certs.HasCSR(&cert)
	cert.Domains = h.certDomains(&cert)
	resp := &certDetailResponse{Certificate: &cert}
	if cl := auth.ClaimsFromContext(c); cl != nil && (cl.RoleName == "superadmin" || cl.RoleName == "tenant_admin") &&
		(cert.Source == "manual" || cert.Source == "selfsigned") {
		if certPEM, keyPEM, err := h.Certs.ReadCertificate(&cert); err == nil {
			resp.CertPEM = certPEM
			resp.KeyPEM = keyPEM
		}
		if csr, err := h.Certs.ReadCSR(&cert); err == nil {
			resp.CSRPEM = csr
		}
	}
	OK(c, resp)
}
