package cert

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
)

type manualMeta struct {
	ID        string     `json:"id"`
	Domain    string     `json:"domain"`
	TenantID  string     `json:"tenant_id,omitempty"`
	Issuer    string     `json:"issuer"`
	NotBefore *time.Time `json:"not_before,omitempty"`
	NotAfter  *time.Time `json:"not_after,omitempty"`
	Source    string     `json:"source"`
	HasCSR    bool       `json:"has_csr,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (m *Manager) manualDir(id uuid.UUID) string {
	return filepath.Join(m.dir, "manual", id.String())
}

func (m *Manager) certPaths(id uuid.UUID) (string, string) {
	dir := m.manualDir(id)
	return filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
}

func parseCertMeta(certPEM string) (issuer string, notBefore, notAfter *time.Time, leaf *x509.Certificate) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return "", nil, nil, nil
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", nil, nil, nil
	}
	nb, na := c.NotBefore, c.NotAfter
	return c.Issuer.CommonName, &nb, &na, c
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func (m *Manager) writeCertFiles(id uuid.UUID, domain, tenantID, certPEM, keyPEM, issuer, source string, notBefore, notAfter *time.Time, createdAt time.Time) error {
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return fmt.Errorf("invalid cert/key: %w", err)
	}
	dir := m.manualDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return err
	}
	certPath, keyPath := m.certPaths(id)
	if err := writeAtomic(certPath, []byte(certPEM), 0o644); err != nil {
		return err
	}
	if err := writeAtomic(keyPath, []byte(keyPEM), 0o600); err != nil {
		return err
	}
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	if source == "" {
		source = "manual"
	}
	meta := manualMeta{
		ID: id.String(), Domain: domain, TenantID: tenantID, Issuer: issuer,
		NotBefore: notBefore, NotAfter: notAfter, Source: source,
		HasCSR: m.hasCSRFile(id), CreatedAt: createdAt,
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "meta.json"), append(b, '\n'), 0o640)
}

func (m *Manager) readCertPEM(cert *db.Certificate) (string, string, error) {
	if cert.CertPath != "" && cert.KeyPath != "" {
		certPEM, err1 := os.ReadFile(cert.CertPath)
		keyPEM, err2 := os.ReadFile(cert.KeyPath)
		if err1 == nil && err2 == nil {
			return string(certPEM), string(keyPEM), nil
		}
	}
	if cert.CertPEM != "" && cert.KeyPEM != "" {
		return cert.CertPEM, cert.KeyPEM, nil
	}
	return "", "", fmt.Errorf("certificate data missing")
}

func (m *Manager) removeCertFiles(cert *db.Certificate) {
	dir := ""
	if cert.CertPath != "" {
		dir = filepath.Dir(cert.CertPath)
	} else if cert.ID != uuid.Nil {
		dir = m.manualDir(cert.ID)
	}
	if dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("cert: remove files %s: %v", dir, err)
		}
	}
}

// MigrateManual exports legacy manual PEMs from PostgreSQL into the per-ID
// directory layout and clears the PEM columns only after a successful write.
func (m *Manager) MigrateManual() error {
	var certs []db.Certificate
	if err := m.DB.Where("source = ? AND (cert_path IS NULL OR cert_path = '') AND cert_pem <> ''", "manual").Find(&certs).Error; err != nil {
		return err
	}
	var firstErr error
	for i := range certs {
		c := &certs[i]
		issuer, nb, na, _ := parseCertMeta(c.CertPEM)
		if issuer == "" {
			issuer = c.Issuer
		}
		if err := m.writeCertFiles(c.ID, c.Domain, tenantIDString(c.TenantID), c.CertPEM, c.KeyPEM, issuer, "manual", nb, na, c.CreatedAt); err != nil {
			log.Printf("cert: migrate %s: %v", c.Domain, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		certPath, keyPath := m.certPaths(c.ID)
		if err := m.DB.Model(c).Updates(map[string]interface{}{
			"cert_path": certPath,
			"key_path":  keyPath,
			"cert_pem":  "",
			"key_pem":   "",
		}).Error; err != nil {
			log.Printf("cert: migrate db %s: %v", c.Domain, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		log.Printf("cert: migrated manual certificate %s to %s", c.Domain, certPath)
	}
	return firstErr
}

func tenantIDString(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// UpdateMeta refreshes meta.json after domain/tenant/auto-renew changes.
func (m *Manager) UpdateMeta(cert *db.Certificate) error {
	if cert == nil || cert.CertPath == "" {
		return nil
	}
	certPEM, keyPEM, err := m.readCertPEM(cert)
	if err != nil {
		return err
	}
	issuer, nb, na, _ := parseCertMeta(certPEM)
	source := cert.Source
	if source == "" {
		source = "manual"
	}
	return m.writeCertFiles(cert.ID, cert.Domain, tenantIDString(cert.TenantID), certPEM, keyPEM, issuer, source, nb, na, cert.CreatedAt)
}

// ReplaceManual validates and writes new PEM data for an existing manual
// certificate, then refreshes the cache. The stored CSR is left unchanged.
func (m *Manager) ReplaceManual(cert *db.Certificate, certPEM, keyPEM string) error {
	return m.ReplaceManualWithCSR(cert, certPEM, keyPEM, "", false)
}

// ReplaceManualWithCSR replaces the certificate/key and optionally the stored
// CSR. When setCSR is true an empty csrPEM removes the stored CSR.
func (m *Manager) ReplaceManualWithCSR(cert *db.Certificate, certPEM, keyPEM, csrPEM string, setCSR bool) error {
	if cert.Source != "manual" {
		return fmt.Errorf("only manual certificates can be replaced")
	}
	issuer, nb, na, _ := parseCertMeta(certPEM)
	if issuer == "" {
		return fmt.Errorf("could not parse certificate")
	}
	if setCSR {
		if err := validateCSR(csrPEM); err != nil {
			return err
		}
	}
	oldCertPEM, _, _ := m.readCertPEM(cert)
	oldNames := m.SANsFromPEM(oldCertPEM)
	oldNames = append(oldNames, cert.Domain)

	if setCSR {
		if err := m.writeCSRFile(cert.ID, csrPEM); err != nil {
			return err
		}
	}
	if err := m.writeCertFiles(cert.ID, cert.Domain, tenantIDString(cert.TenantID), certPEM, keyPEM, issuer, cert.Source, nb, na, cert.CreatedAt); err != nil {
		return err
	}
	certPath, keyPath := m.certPaths(cert.ID)
	cert.CertPath = certPath
	cert.KeyPath = keyPath
	cert.CertPEM = ""
	cert.KeyPEM = ""
	cert.Issuer = issuer
	cert.NotBefore = nb
	cert.NotAfter = na
	if setCSR {
		if strings.TrimSpace(csrPEM) == "" {
			cert.CSRPath = ""
		} else {
			cert.CSRPath = m.csrPath(cert.ID)
		}
	}
	if err := m.DB.Save(cert).Error; err != nil {
		return err
	}
	m.mu.Lock()
	for _, n := range oldNames {
		if n != "" {
			delete(m.cache, strings.ToLower(n))
		}
	}
	m.mu.Unlock()
	return m.LoadAll()
}
