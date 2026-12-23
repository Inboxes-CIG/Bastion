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

func (m *Manager) issuedDir(id uuid.UUID) string {
	return filepath.Join(m.dir, "issued", id.String())
}

func (m *Manager) mirrorDir(cert *db.Certificate) string {
	if cert != nil && (cert.Source == SourceLetsEncrypt || cert.Source == SourceACME) {
		return m.issuedDir(cert.ID)
	}
	return m.manualDir(cert.ID)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeFileIfChanged(path string, data []byte, mode os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(data) {
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().Perm() != mode {
			return os.Chmod(path, mode)
		}
		return nil
	}
	return writeAtomic(path, data, mode)
}

func tenantIDString(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// exportCertFiles mirrors a DB-backed certificate to the per-ID directory:
// manual/self-signed under certs/manual/<uuid>/ and ACME/Let's Encrypt under
// certs/issued/<uuid>/ (cert.pem, key.pem, optional csr.pem and meta.json).
// The database remains the source of truth.
func (m *Manager) exportCertFiles(cert *db.Certificate, certPEM, keyPEM, csrPEM string) error {
	if cert == nil || cert.ID == uuid.Nil {
		return fmt.Errorf("certificate id missing")
	}
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return fmt.Errorf("invalid cert/key: %w", err)
	}
	dir := m.mirrorDir(cert)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return err
	}
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := writeFileIfChanged(certPath, []byte(certPEM), 0o644); err != nil {
		return err
	}
	if err := writeFileIfChanged(keyPath, []byte(keyPEM), 0o600); err != nil {
		return err
	}
	csrPath := filepath.Join(dir, "csr.pem")
	if strings.TrimSpace(csrPEM) == "" {
		if err := os.Remove(csrPath); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else if err := writeFileIfChanged(csrPath, []byte(strings.TrimSpace(csrPEM)+"\n"), 0o644); err != nil {
		return err
	}
	source := cert.Source
	if source == "" {
		source = "manual"
	}
	createdAt := cert.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	meta := manualMeta{
		ID:        cert.ID.String(),
		Domain:    cert.Domain,
		TenantID:  tenantIDString(cert.TenantID),
		Issuer:    cert.Issuer,
		NotBefore: cert.NotBefore,
		NotAfter:  cert.NotAfter,
		Source:    source,
		HasCSR:    strings.TrimSpace(csrPEM) != "",
		CreatedAt: createdAt,
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeFileIfChanged(filepath.Join(dir, "meta.json"), append(b, '\n'), 0o640)
}

func (m *Manager) removeCertFiles(cert *db.Certificate) {
	if cert == nil || cert.ID == uuid.Nil || strings.TrimSpace(m.dir) == "" {
		return
	}
	dir := m.mirrorDir(cert)
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("cert: remove files %s: %v", dir, err)
	}
}

func (m *Manager) syncCertFiles(certs []db.Certificate) {
	for i := range certs {
		c := &certs[i]
		switch c.Source {
		case "manual", "selfsigned", SourceLetsEncrypt, SourceACME:
		default:
			continue
		}
		certPEM, keyPEM, err := m.readCertPEM(c)
		if err != nil {
			log.Printf("cert: export %s (%s): %v", c.Domain, c.ID, err)
			continue
		}
		csrPEM, _ := m.ReadCSR(c)
		if err := m.exportCertFiles(c, certPEM, keyPEM, csrPEM); err != nil {
			log.Printf("cert: export %s (%s): %v", c.Domain, c.ID, err)
		}
	}
}

// ReadCertificate returns the certificate and private key PEM for a stored
// certificate (database first, legacy file fallback).
func (m *Manager) ReadCertificate(cert *db.Certificate) (string, string, error) {
	return m.readCertPEM(cert)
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

// readCertPEM returns the PEM pair from the database. Legacy file-based
// certificates are read as a fallback until MigrateManual imports them.
func (m *Manager) readCertPEM(cert *db.Certificate) (string, string, error) {
	if cert.CertPEM != "" && cert.KeyPEM != "" {
		return cert.CertPEM, cert.KeyPEM, nil
	}
	if cert.CertPath != "" && cert.KeyPath != "" {
		certPEM, err1 := os.ReadFile(cert.CertPath)
		keyPEM, err2 := os.ReadFile(cert.KeyPath)
		if err1 == nil && err2 == nil {
			return string(certPEM), string(keyPEM), nil
		}
	}
	return "", "", fmt.Errorf("certificate data missing")
}

// MigrateManual imports legacy file-based manual certificates into PostgreSQL.
// The certificate and key are stored in the database; file mirrors are then
// re-exported from the database on every start.
func (m *Manager) MigrateManual() error {
	var certs []db.Certificate
	if err := m.DB.Where("(cert_path IS NOT NULL AND cert_path <> '') OR (csr_path IS NOT NULL AND csr_path <> '')").Find(&certs).Error; err != nil {
		return err
	}
	var firstErr error
	for i := range certs {
		c := &certs[i]
		updates := map[string]interface{}{}

		if c.CertPEM == "" && c.CertPath != "" && c.KeyPath != "" {
			certPEM, err1 := os.ReadFile(c.CertPath)
			keyPEM, err2 := os.ReadFile(c.KeyPath)
			if err1 != nil || err2 != nil {
				log.Printf("cert: migrate %s: read legacy files: %v / %v", c.Domain, err1, err2)
				if firstErr == nil {
					if err1 != nil {
						firstErr = err1
					} else {
						firstErr = err2
					}
				}
				continue
			}
			if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
				log.Printf("cert: migrate %s: invalid legacy pair: %v", c.Domain, err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			updates["cert_pem"] = string(certPEM)
			updates["key_pem"] = string(keyPEM)
		}
		if c.CSRPEM == "" && c.CSRPath != "" {
			if b, err := os.ReadFile(c.CSRPath); err == nil {
				updates["csr_pem"] = string(b)
			} else if !os.IsNotExist(err) {
				log.Printf("cert: migrate %s: read legacy CSR: %v", c.Domain, err)
			}
		}
		updates["cert_path"] = ""
		updates["key_path"] = ""
		updates["csr_path"] = ""

		if err := m.DB.Model(c).Updates(updates).Error; err != nil {
			log.Printf("cert: migrate db %s: %v", c.Domain, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		log.Printf("cert: migrated manual certificate %s into the database", c.Domain)
	}
	return firstErr
}

// UpdateMeta refreshes the parsed certificate metadata and the file mirror.
func (m *Manager) UpdateMeta(cert *db.Certificate) error {
	if cert == nil {
		return nil
	}
	certPEM, keyPEM, err := m.readCertPEM(cert)
	if err != nil {
		return nil
	}
	issuer, nb, na, _ := parseCertMeta(certPEM)
	updates := map[string]interface{}{}
	if issuer != "" && issuer != cert.Issuer {
		cert.Issuer = issuer
		updates["issuer"] = issuer
	}
	if nb != nil {
		cert.NotBefore = nb
		updates["not_before"] = nb
	}
	if na != nil {
		cert.NotAfter = na
		updates["not_after"] = na
	}
	if len(updates) > 0 {
		if err := m.DB.Model(cert).Updates(updates).Error; err != nil {
			return err
		}
	}
	if cert.Source == "manual" || cert.Source == "selfsigned" {
		csrPEM, _ := m.ReadCSR(cert)
		if err := m.exportCertFiles(cert, certPEM, keyPEM, csrPEM); err != nil {
			log.Printf("cert: export %s (%s): %v", cert.Domain, cert.ID, err)
		}
	}
	return nil
}

// ReplaceManual validates and stores new PEM data for an existing manual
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
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return fmt.Errorf("invalid cert/key: %w", err)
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

	updates := map[string]interface{}{
		"cert_pem":   certPEM,
		"key_pem":    keyPEM,
		"cert_path":  "",
		"key_path":   "",
		"issuer":     issuer,
		"not_before": nb,
		"not_after":  na,
	}
	if setCSR {
		updates["csr_pem"] = strings.TrimSpace(csrPEM)
		updates["csr_path"] = ""
	}
	if err := m.DB.Model(cert).Updates(updates).Error; err != nil {
		return err
	}
	cert.CertPEM = certPEM
	cert.KeyPEM = keyPEM
	cert.CertPath = ""
	cert.KeyPath = ""
	cert.Issuer = issuer
	cert.NotBefore = nb
	cert.NotAfter = na
	if setCSR {
		cert.CSRPEM = strings.TrimSpace(csrPEM)
		cert.CSRPath = ""
	}
	exportCSR := cert.CSRPEM
	if setCSR {
		exportCSR = strings.TrimSpace(csrPEM)
	}
	if err := m.exportCertFiles(cert, certPEM, keyPEM, exportCSR); err != nil {
		log.Printf("cert: export %s (%s): %v", cert.Domain, cert.ID, err)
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
