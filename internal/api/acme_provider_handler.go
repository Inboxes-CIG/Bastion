package api

import (
	"fmt"
	"net/mail"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

type ACMEProviderHandler struct {
	DB        *gorm.DB
	SecretKey string
}

type acmeProviderRequest struct {
	Name            string `json:"name"`
	DirectoryURL    string `json:"directory_url"`
	Profile         string `json:"profile"`
	ValidityDays    int    `json:"validity_days"`
	RenewBeforeDays int    `json:"renew_before_days"`
	EABEnabled      *bool  `json:"eab_enabled"`
	EABKeyID        string `json:"eab_key_id"`
	EABHMAC         string `json:"eab_hmac"`
	Email           string `json:"email"`
	Enabled         *bool  `json:"enabled"`
}

type acmeProviderView struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	DirectoryURL    string `json:"directory_url"`
	Profile         string `json:"profile"`
	ValidityDays    int    `json:"validity_days"`
	RenewBeforeDays int    `json:"renew_before_days"`
	EABEnabled      bool   `json:"eab_enabled"`
	EABKeyID        string `json:"eab_key_id"`
	EABHMACSet      bool   `json:"eab_hmac_set"`
	Email           string `json:"email"`
	Enabled         bool   `json:"enabled"`
}

func providerView(p db.ACMEProvider) acmeProviderView {
	return acmeProviderView{
		ID:              p.ID.String(),
		Name:            p.Name,
		DirectoryURL:    p.DirectoryURL,
		Profile:         p.Profile,
		ValidityDays:    p.ValidityDays,
		RenewBeforeDays: p.RenewBeforeDays,
		EABEnabled:      p.EABEnabled,
		EABKeyID:        p.EABKeyID,
		EABHMACSet:      strings.TrimSpace(p.EABHMACEnc) != "",
		Email:           p.Email,
		Enabled:         p.Enabled,
	}
}

func validateProviderProfile(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 100 {
		return "", fmt.Errorf("profile too long (max 100 characters)")
	}
	for _, r := range raw {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-') {
			return "", fmt.Errorf("invalid profile name")
		}
	}
	return raw, nil
}

func validateValidityDays(days int) error {
	if days < 0 || days > 3650 {
		return fmt.Errorf("validity_days must be between 0 and 3650")
	}
	return nil
}

func validateRenewBeforeDays(days, validityDays int) error {
	if days < 0 || days > 365 {
		return fmt.Errorf("renew_before_days must be between 0 and 365")
	}
	if days > 0 && validityDays > 0 && days >= validityDays {
		return fmt.Errorf("renew_before_days must be less than validity_days")
	}
	return nil
}

func validateDirectoryURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("directory_url required")
	}
	if len(raw) > 2048 || strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("directory_url is invalid")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("directory_url must be a valid https URL")
	}
	return raw, nil
}

func validateProviderEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || !strings.EqualFold(addr.Address, raw) {
		return "", fmt.Errorf("invalid email")
	}
	return raw, nil
}

func (h *ACMEProviderHandler) checkDuplicateURL(directoryURL string, exclude uuid.UUID) error {
	norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(directoryURL), "/"))
	if norm == strings.ToLower(strings.TrimRight(cert.LetsEncryptDirectoryURL, "/")) {
		return fmt.Errorf("directory_url is already used by the built-in Let's Encrypt provider")
	}
	var rows []db.ACMEProvider
	if err := h.DB.Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if exclude != uuid.Nil && row.ID == exclude {
			continue
		}
		if strings.ToLower(strings.TrimRight(strings.TrimSpace(row.DirectoryURL), "/")) == norm {
			return fmt.Errorf("directory_url is already used by provider %q", row.Name)
		}
	}
	return nil
}

func (h *ACMEProviderHandler) encryptHMAC(providerID uuid.UUID, hmac string) (string, error) {
	if strings.TrimSpace(h.SecretKey) == "" {
		return "", fmt.Errorf("secret key not configured")
	}
	return auth.EncryptSecret(h.SecretKey, []byte(providerID.String()), hmac)
}

func (h *ACMEProviderHandler) List(c *gin.Context) {
	var rows []db.ACMEProvider
	if err := h.DB.Order("name ASC").Find(&rows).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	out := make([]acmeProviderView, 0, len(rows))
	for _, row := range rows {
		out = append(out, providerView(row))
	}
	OK(c, out)
}

func (h *ACMEProviderHandler) Create(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req acmeProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 100 {
		BadRequest(c, "name required (max 100 characters)")
		return
	}
	dirURL, err := validateDirectoryURL(req.DirectoryURL)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := h.checkDuplicateURL(dirURL, uuid.Nil); err != nil {
		BadRequest(c, err.Error())
		return
	}
	email, err := validateProviderEmail(req.Email)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	profile, err := validateProviderProfile(req.Profile)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := validateValidityDays(req.ValidityDays); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := validateRenewBeforeDays(req.RenewBeforeDays, req.ValidityDays); err != nil {
		BadRequest(c, err.Error())
		return
	}
	eabEnabled := false
	if req.EABEnabled != nil {
		eabEnabled = *req.EABEnabled
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	id := uuid.New()
	p := db.ACMEProvider{
		ID:              id,
		Name:            name,
		DirectoryURL:    dirURL,
		Profile:         profile,
		ValidityDays:    req.ValidityDays,
		RenewBeforeDays: req.RenewBeforeDays,
		EABEnabled:      eabEnabled,
		Email:           email,
		Enabled:         enabled,
	}
	if eabEnabled {
		keyID := strings.TrimSpace(req.EABKeyID)
		hmacKey := strings.TrimSpace(req.EABHMAC)
		if keyID == "" || hmacKey == "" {
			BadRequest(c, "eab_key_id and eab_hmac are required when EAB is enabled")
			return
		}
		enc, err := h.encryptHMAC(id, hmacKey)
		if err != nil {
			InternalError(c, err.Error())
			return
		}
		p.EABKeyID = keyID
		p.EABHMACEnc = enc
	}
	if err := h.DB.Create(&p).Error; err != nil {
		BadRequest(c, err.Error())
		return
	}
	audit.SetDetail(c, "ACME-Anbieter \""+p.Name+"\" angelegt")
	Created(c, providerView(p))
}

func (h *ACMEProviderHandler) Update(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var p db.ACMEProvider
	if err := h.DB.First(&p, "id = ?", id).Error; err != nil {
		NotFound(c, "acme provider not found")
		return
	}
	var req acmeProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 100 {
		BadRequest(c, "name required (max 100 characters)")
		return
	}
	dirURL, err := validateDirectoryURL(req.DirectoryURL)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := h.checkDuplicateURL(dirURL, p.ID); err != nil {
		BadRequest(c, err.Error())
		return
	}
	email, err := validateProviderEmail(req.Email)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	profile, err := validateProviderProfile(req.Profile)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := validateValidityDays(req.ValidityDays); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := validateRenewBeforeDays(req.RenewBeforeDays, req.ValidityDays); err != nil {
		BadRequest(c, err.Error())
		return
	}
	eabEnabled := p.EABEnabled
	if req.EABEnabled != nil {
		eabEnabled = *req.EABEnabled
	}
	p.Name = name
	p.DirectoryURL = dirURL
	p.Profile = profile
	p.ValidityDays = req.ValidityDays
	p.RenewBeforeDays = req.RenewBeforeDays
	p.Email = email
	p.EABEnabled = eabEnabled
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if eabEnabled {
		keyID := strings.TrimSpace(req.EABKeyID)
		if keyID == "" {
			BadRequest(c, "eab_key_id is required when EAB is enabled")
			return
		}
		p.EABKeyID = keyID
		if strings.TrimSpace(req.EABHMAC) != "" {
			enc, err := h.encryptHMAC(p.ID, strings.TrimSpace(req.EABHMAC))
			if err != nil {
				InternalError(c, err.Error())
				return
			}
			p.EABHMACEnc = enc
		}
		if strings.TrimSpace(p.EABHMACEnc) == "" {
			BadRequest(c, "eab_hmac is required when EAB is enabled")
			return
		}
	} else {
		p.EABKeyID = ""
		p.EABHMACEnc = ""
	}
	if err := h.DB.Save(&p).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "ACME-Anbieter \""+p.Name+"\" geändert")
	OK(c, providerView(p))
}

func (h *ACMEProviderHandler) Delete(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var p db.ACMEProvider
	if err := h.DB.First(&p, "id = ?", id).Error; err != nil {
		NotFound(c, "acme provider not found")
		return
	}
	var count int64
	if err := h.DB.Model(&db.Certificate{}).Where("acme_provider_id = ?", id).Count(&count).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	if count > 0 {
		BadRequest(c, fmt.Sprintf("provider is still used by %d certificate(s)", count))
		return
	}
	if err := h.DB.Delete(&p).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "ACME-Anbieter \""+p.Name+"\" gelöscht")
	c.Status(204)
}

func (h *ACMEProviderHandler) Test(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req struct {
		DirectoryURL string `json:"directory_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	dirURL, err := validateDirectoryURL(req.DirectoryURL)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := cert.CheckACMEDirectory(c.Request.Context(), dirURL); err != nil {
		BadRequest(c, err.Error())
		return
	}
	OK(c, gin.H{"status": "ok"})
}
