package cert

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/mholt/acmez/v3/acme"
	"gorm.io/gorm"
)

const (
	BuiltinACMEProviderID   = "letsencrypt"
	LetsEncryptDirectoryURL = certmagic.LetsEncryptProductionCA
	SourceLetsEncrypt       = "letsencrypt"
	SourceACME              = "acme"
	ACMEGroupAll            = "all"
)

func IsACMESource(source string) bool {
	return source == SourceLetsEncrypt || source == SourceACME
}

type acmeProvider struct {
	ID           string
	Name         string
	DirectoryURL string
	Profile      string
	ValidityDays int
	EABEnabled   bool
	EABKeyID     string
	EABHMAC      string
	Email        string
	Source       string
	Enabled      bool
	Builtin      bool
}

type IssueRequest struct {
	ProviderID string
	Domains    []string
	Email      string
	TenantID   string
	SiteID     string
	GroupKey   string
	ExistingID *uuid.UUID
}

type SiteDomainGroup struct {
	Key     string
	Domains []string
}

// GroupSiteDomains groups configured site names into certificate groups.
// Only names that are actually present in the site configuration are used;
// www.<base> is paired with <base> only when both are configured.
func GroupSiteDomains(domains []string) []SiteDomainGroup {
	hosts := normalizeDomains(domains)
	if len(hosts) == 0 {
		return nil
	}
	set := make(map[string]bool, len(hosts))
	for _, h := range hosts {
		set[h] = true
	}
	seen := map[string]bool{}
	groups := make([]SiteDomainGroup, 0, len(hosts))
	for _, host := range hosts {
		if seen[host] {
			continue
		}
		if strings.HasPrefix(host, "www.") {
			base := strings.TrimPrefix(host, "www.")
			if base != "" && set[base] {
				seen[base] = true
				seen[host] = true
				groups = append(groups, SiteDomainGroup{Key: base, Domains: []string{base, host}})
				continue
			}
		} else if set["www."+host] {
			seen[host] = true
			seen["www."+host] = true
			groups = append(groups, SiteDomainGroup{Key: host, Domains: []string{host, "www." + host}})
			continue
		}
		seen[host] = true
		groups = append(groups, SiteDomainGroup{Key: host, Domains: []string{host}})
	}
	return groups
}

func (m *Manager) initACMEStorage() {
	m.storageOnce.Do(func() {
		storage := NewDBStorage(m.DB)
		legacyDir := filepath.Join(m.dir, "acme")
		if n, err := storage.ImportDir(legacyDir); err != nil {
			log.Printf("cert: import ACME storage from %s: %v", legacyDir, err)
		} else if n > 0 {
			log.Printf("cert: imported %d ACME objects from %s into the database", n, legacyDir)
		}
		m.storage = storage
	})
}

func (m *Manager) loadProvider(providerID string, requireEnabled bool) (*acmeProvider, error) {
	id := strings.TrimSpace(providerID)
	if id == "" || strings.EqualFold(id, BuiltinACMEProviderID) {
		return &acmeProvider{
			ID:           BuiltinACMEProviderID,
			Name:         "Let's Encrypt",
			DirectoryURL: LetsEncryptDirectoryURL,
			Source:       SourceLetsEncrypt,
			Enabled:      true,
			Builtin:      true,
		}, nil
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("invalid ACME provider id")
	}
	var row db.ACMEProvider
	if err := m.DB.First(&row, "id = ?", uid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("ACME provider not found")
		}
		return nil, fmt.Errorf("load ACME provider: %w", err)
	}
	if requireEnabled && !row.Enabled {
		return nil, fmt.Errorf("ACME provider %q is disabled", row.Name)
	}
	hmacKey := ""
	if row.EABEnabled {
		if strings.TrimSpace(row.EABHMACEnc) == "" {
			return nil, fmt.Errorf("ACME provider %q has no EAB HMAC key", row.Name)
		}
		if strings.TrimSpace(m.SecretKey) == "" {
			return nil, fmt.Errorf("ACME provider secret key not configured")
		}
		dec, err := auth.DecryptSecret(m.SecretKey, []byte(row.ID.String()), row.EABHMACEnc)
		if err != nil {
			return nil, fmt.Errorf("decrypt ACME provider EAB HMAC key: %w", err)
		}
		hmacKey = dec
	}
	return &acmeProvider{
		ID:           row.ID.String(),
		Name:         row.Name,
		DirectoryURL: row.DirectoryURL,
		Profile:      row.Profile,
		ValidityDays: row.ValidityDays,
		EABEnabled:   row.EABEnabled,
		EABKeyID:     row.EABKeyID,
		EABHMAC:      hmacKey,
		Email:        row.Email,
		Source:       SourceACME,
		Enabled:      row.Enabled,
	}, nil
}

func (m *Manager) acmeClient(p *acmeProvider, email string) (*certmagic.ACMEIssuer, error) {
	m.initACMEStorage()
	if m.storage == nil {
		return nil, fmt.Errorf("ACME storage not initialized")
	}
	cfg := certmagic.NewDefault()
	cfg.Storage = m.storage
	template := certmagic.DefaultACME
	template.CA = p.DirectoryURL
	template.TestCA = ""
	template.Agreed = true
	template.DisableTLSALPNChallenge = true
	contact := strings.TrimSpace(email)
	if contact == "" {
		contact = strings.TrimSpace(p.Email)
	}
	template.Email = contact
	template.Profile = strings.TrimSpace(p.Profile)
	if p.ValidityDays > 0 {
		template.NotAfter = time.Duration(p.ValidityDays) * 24 * time.Hour
	}
	if p.EABEnabled {
		template.ExternalAccount = &acme.EAB{KeyID: p.EABKeyID, MACKey: p.EABHMAC}
	}
	issuer := certmagic.NewACMEIssuer(cfg, template)
	issuer.Agreed = true
	issuer.DisableTLSALPNChallenge = true
	cfg.Issuers = []certmagic.Issuer{issuer}
	return issuer, nil
}

func normalizeDomains(domains []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		d = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(d)), ".")
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

// FilterPublicDomains drops names that can never receive a public certificate
// (e.g. .local, .test, localhost, private IPs).
func FilterPublicDomains(domains []string) []string {
	out := make([]string, 0, len(domains))
	for _, d := range normalizeDomains(domains) {
		if certmagic.SubjectQualifiesForPublicCert(d) {
			out = append(out, d)
		}
	}
	return out
}

func (m *Manager) findExistingACME(req IssueRequest, hosts []string, provider *acmeProvider, siteID *uuid.UUID) (*db.Certificate, error) {
	if req.ExistingID != nil {
		var existing db.Certificate
		if err := m.DB.First(&existing, "id = ?", *req.ExistingID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("certificate not found")
			}
			return nil, err
		}
		return &existing, nil
	}
	sources := []string{SourceLetsEncrypt, SourceACME}
	groupKey := strings.TrimSpace(req.GroupKey)
	var existing db.Certificate
	find := func(q *gorm.DB) (*db.Certificate, error) {
		err := q.First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &existing, nil
	}
	if siteID != nil {
		if groupKey != "" && groupKey != ACMEGroupAll {
			return find(m.DB.Where("site_id = ? AND acme_group_key = ? AND source IN ?", *siteID, groupKey, sources))
		}
		if found, err := find(m.DB.Where("site_id = ? AND (acme_group_key = '' OR acme_group_key = ?) AND source IN ?", *siteID, ACMEGroupAll, sources)); err != nil || found != nil {
			return found, err
		}
		return find(m.DB.Where("domain = ? AND (acme_group_key = '' OR acme_group_key = ?) AND source IN ?", hosts[0], ACMEGroupAll, sources))
	}
	q := m.DB.Where("domain = ? AND source = ?", hosts[0], provider.Source)
	if provider.Source == SourceLetsEncrypt {
		q = q.Where("(site_id IS NULL OR acme_group_key = '' OR acme_group_key = ?)", ACMEGroupAll)
	} else {
		q = q.Where("site_id IS NULL AND (acme_group_key = '' OR acme_group_key = ?)", ACMEGroupAll)
	}
	return find(q)
}

// IssueACME obtains a multi-SAN certificate from the selected ACME provider
// (built-in Let's Encrypt or a configured custom provider) and stores it.
func (m *Manager) IssueACME(req IssueRequest) (*db.Certificate, error) {
	provider, err := m.loadProvider(req.ProviderID, true)
	if err != nil {
		return nil, err
	}
	hosts := normalizeDomains(req.Domains)
	if len(hosts) == 0 {
		return nil, fmt.Errorf("no domains provided")
	}
	for _, h := range hosts {
		if strings.HasPrefix(h, "*.") {
			return nil, fmt.Errorf("wildcard domain %q requires DNS-01 (not supported yet)", h)
		}
	}

	// One issuance per worker at a time keeps account/issuer state simple; the
	// distributed lock serializes the same domain set across all workers.
	m.leMu.Lock()
	defer m.leMu.Unlock()
	m.initACMEStorage()
	if m.storage == nil {
		return nil, fmt.Errorf("ACME storage not initialized")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	lockName := "issue:" + provider.ID + ":" + strings.Join(hosts, ",")
	if err := m.storage.Lock(ctx, lockName); err != nil {
		return nil, fmt.Errorf("lock issuance: %w", err)
	}
	defer m.storage.Unlock(context.WithoutCancel(ctx), lockName)

	issuer, err := m.acmeClient(provider, req.Email)
	if err != nil {
		return nil, err
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("marshal key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	tmpl := &x509.CertificateRequest{}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, tmpl, priv)
	if err != nil {
		return nil, fmt.Errorf("create csr: %w", err)
	}
	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return nil, fmt.Errorf("parse csr: %w", err)
	}

	if err := issuer.PreCheck(ctx, hosts, true); err != nil {
		return nil, fmt.Errorf("precheck: %w", err)
	}
	issued, err := issuer.Issue(ctx, csr)
	if err != nil {
		return nil, fmt.Errorf("obtain: %w", err)
	}
	certPEM := issued.Certificate
	if len(certPEM) == 0 {
		return nil, fmt.Errorf("empty certificate from issuer")
	}

	leafBlock, _ := pem.Decode(certPEM)
	if leafBlock == nil {
		return nil, fmt.Errorf("invalid certificate PEM")
	}
	leaf, err := x509.ParseCertificate(leafBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse leaf: %w", err)
	}

	contactEmail := strings.TrimSpace(req.Email)
	if contactEmail == "" {
		contactEmail = strings.TrimSpace(provider.Email)
	}
	issuerName := strings.TrimSpace(leaf.Issuer.CommonName)
	if issuerName == "" {
		issuerName = provider.Name
	}
	dbCert := db.Certificate{
		Domain:       hosts[0],
		CertPEM:      string(certPEM),
		KeyPEM:       string(keyPEM),
		Issuer:       issuerName,
		Source:       provider.Source,
		AutoRenew:    true,
		Email:        contactEmail,
		ACMEGroupKey: strings.TrimSpace(req.GroupKey),
	}
	if provider.Source == SourceACME {
		if pid, err := uuid.Parse(provider.ID); err == nil {
			dbCert.ACMEProviderID = &pid
		}
	}
	nb, na := leaf.NotBefore, leaf.NotAfter
	dbCert.NotBefore = &nb
	dbCert.NotAfter = &na
	if req.TenantID != "" {
		if tid, err := uuid.Parse(req.TenantID); err == nil {
			dbCert.TenantID = tid
		}
	}
	var siteUUID *uuid.UUID
	if strings.TrimSpace(req.SiteID) != "" {
		if sid, err := uuid.Parse(req.SiteID); err == nil {
			siteUUID = &sid
			dbCert.SiteID = &sid
		}
	}

	existing, err := m.findExistingACME(req, hosts, provider, siteUUID)
	if err != nil {
		return nil, err
	}
	var saved db.Certificate
	if existing != nil {
		existing.Domain = dbCert.Domain
		existing.CertPEM = dbCert.CertPEM
		existing.KeyPEM = dbCert.KeyPEM
		existing.Issuer = dbCert.Issuer
		existing.NotBefore = dbCert.NotBefore
		existing.NotAfter = dbCert.NotAfter
		existing.Email = dbCert.Email
		existing.Source = dbCert.Source
		existing.ACMEProviderID = dbCert.ACMEProviderID
		if siteUUID != nil {
			existing.SiteID = siteUUID
		}
		if dbCert.ACMEGroupKey != "" {
			existing.ACMEGroupKey = dbCert.ACMEGroupKey
		}
		if existing.Source == SourceLetsEncrypt {
			existing.AutoRenew = true
		} else if req.ExistingID == nil {
			// Switching an existing combined/group certificate to a custom
			// provider keeps its explicit auto-renew choice when present; a
			// first-time custom certificate defaults to on.
			if existing.AutoRenew == false && existing.CreatedAt.IsZero() {
				existing.AutoRenew = true
			}
		}
		if dbCert.TenantID != uuid.Nil {
			existing.TenantID = dbCert.TenantID
		}
		if err := m.DB.Save(existing).Error; err != nil {
			return nil, fmt.Errorf("db save: %w", err)
		}
		saved = *existing
	} else {
		if err := m.DB.Create(&dbCert).Error; err != nil {
			return nil, fmt.Errorf("db create: %w", err)
		}
		saved = dbCert
	}

	if err := m.LoadAll(); err != nil {
		log.Printf("cert cache reload after issue: %v", err)
	}

	if siteUUID != nil && (strings.TrimSpace(req.GroupKey) == "" || strings.TrimSpace(req.GroupKey) == ACMEGroupAll) {
		m.DB.Model(&db.Site{}).Where("id = ?", *siteUUID).Update("cert_id", saved.ID)
	}
	return &saved, nil
}

// IssueLetsEncrypt keeps the historical single-issuer entry point working for
// existing callers. New code should use IssueACME with an explicit provider.
func (m *Manager) IssueLetsEncrypt(domains []string, email, tenantID, siteID string) error {
	_, err := m.IssueACME(IssueRequest{
		ProviderID: BuiltinACMEProviderID,
		Domains:    domains,
		Email:      email,
		TenantID:   tenantID,
		SiteID:     siteID,
		GroupKey:   ACMEGroupAll,
	})
	return err
}

// SANsFromPEM extracts DNS names and IPs from a stored certificate PEM.
func (m *Manager) SANsFromPEM(certPEM string) []string {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return nil
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	out := append([]string{}, c.DNSNames...)
	for _, ip := range c.IPAddresses {
		out = append(out, ip.String())
	}
	return out
}

// HTTPChallengeHandler serves ACME HTTP-01 challenges from every active ACME
// provider (built-in Let's Encrypt plus enabled custom providers).
func (m *Manager) HTTPChallengeHandler(h http.Handler) http.Handler {
	if h == nil {
		h = http.DefaultServeMux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if certmagic.LooksLikeHTTPChallenge(r) && m.handleHTTPChallenge(w, r) {
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (m *Manager) handleHTTPChallenge(w http.ResponseWriter, r *http.Request) bool {
	m.initACMEStorage()
	ids := []string{BuiltinACMEProviderID}
	var rows []db.ACMEProvider
	if err := m.DB.Where("enabled = ?", true).Order("name ASC").Find(&rows).Error; err != nil {
		log.Printf("cert: load ACME providers for challenge: %v", err)
	}
	for _, row := range rows {
		ids = append(ids, row.ID.String())
	}
	for _, id := range ids {
		provider, err := m.loadProvider(id, true)
		if err != nil {
			continue
		}
		issuer, err := m.acmeClient(provider, "")
		if err != nil {
			continue
		}
		if issuer.HandleHTTPChallenge(w, r) {
			return true
		}
	}
	return false
}

// RenewalLead returns when before expiry a certificate should be renewed.
// Long-lived certificates renew at most 30 days before expiry (preserving the
// historical Let's Encrypt behavior), while shorter-lived certificates renew
// at one third of their lifetime so short ACME profiles do not loop.
func RenewalLead(c *db.Certificate) time.Duration {
	const defaultLead = 30 * 24 * time.Hour
	if c == nil || c.NotAfter == nil || c.NotBefore == nil {
		return defaultLead
	}
	lifetime := c.NotAfter.Sub(*c.NotBefore)
	if lifetime <= 0 {
		return defaultLead
	}
	lead := lifetime / 3
	if lead > defaultLead {
		lead = defaultLead
	}
	if lead < time.Hour {
		lead = time.Hour
	}
	return lead
}

// RenewalDue reports whether the certificate has entered its renewal window.
func RenewalDue(c *db.Certificate, now time.Time) bool {
	return RenewalDueWithDays(c, now, 0)
}

// RenewalLeadForDays resolves the renewal lead for a certificate using an
// explicit provider setting (days before expiry). Zero keeps the automatic
// rule. The lead is capped at two thirds of the actual certificate lifetime
// so a misconfigured value cannot cause an immediate renewal loop.
func RenewalLeadForDays(c *db.Certificate, configuredDays int) time.Duration {
	if configuredDays <= 0 {
		return RenewalLead(c)
	}
	lead := time.Duration(configuredDays) * 24 * time.Hour
	if c != nil && c.NotAfter != nil && c.NotBefore != nil {
		if lifetime := c.NotAfter.Sub(*c.NotBefore); lifetime > 0 {
			maxLead := lifetime * 2 / 3
			if lead > maxLead {
				lead = maxLead
			}
		}
	}
	return lead
}

// RenewalDueWithDays reports whether the certificate has entered its renewal
// window using the provider's explicit days-before-expiry setting (0 = auto).
func RenewalDueWithDays(c *db.Certificate, now time.Time, configuredDays int) bool {
	if c == nil || c.NotAfter == nil {
		return false
	}
	return !now.Before(c.NotAfter.Add(-RenewalLeadForDays(c, configuredDays)))
}

// CheckACMEDirectory verifies that the URL responds with a valid ACME
// directory document. It is used by the provider test action in the API.
func CheckACMEDirectory(ctx context.Context, rawURL string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("directory URL: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("directory request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("directory returned HTTP %d", resp.StatusCode)
	}
	var dir struct {
		NewNonce   string `json:"newNonce"`
		NewAccount string `json:"newAccount"`
		NewOrder   string `json:"newOrder"`
	}
	if err := json.Unmarshal(body, &dir); err != nil {
		return fmt.Errorf("directory is not valid JSON: %w", err)
	}
	if dir.NewNonce == "" || dir.NewAccount == "" || dir.NewOrder == "" {
		return fmt.Errorf("response does not look like an ACME directory")
	}
	return nil
}
