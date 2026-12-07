package cert

import (
	"crypto/tls"
	"crypto/x509"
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
// The certificate and key are stored in the database and the legacy directory
// is removed once the data is safely persisted.
func (m *Manager) MigrateManual() error {
	var certs []db.Certificate
	if err := m.DB.Where("(cert_path IS NOT NULL AND cert_path <> '') OR (csr_path IS NOT NULL AND csr_path <> '')").Find(&certs).Error; err != nil {
		return err
	}
	var firstErr error
	for i := range certs {
		c := &certs[i]
		legacyDir := ""
		if c.CertPath != "" {
			legacyDir = filepath.Dir(c.CertPath)
		} else if c.CSRPath != "" {
			legacyDir = filepath.Dir(c.CSRPath)
		}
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

		if legacyDir != "" && strings.EqualFold(filepath.Base(filepath.Dir(legacyDir)), "manual") {
			if err := os.RemoveAll(legacyDir); err != nil {
				log.Printf("cert: remove legacy dir %s: %v", legacyDir, err)
			}
		}
		log.Printf("cert: migrated manual certificate %s into the database", c.Domain)
	}
	m.cleanupLegacyDirs()
	return firstErr
}

// cleanupLegacyDirs removes leftover manual/<uuid> directories whose
// certificate already lives in the database. This also cleans up after a
// partially completed migration.
func (m *Manager) cleanupLegacyDirs() {
	root := filepath.Join(m.dir, "manual")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id, err := uuid.Parse(e.Name())
		if err != nil {
			continue
		}
		var cert db.Certificate
		if err := m.DB.Select("id, cert_pem, cert_path").First(&cert, "id = ?", id).Error; err != nil {
			continue
		}
		if cert.CertPEM != "" && cert.CertPath == "" {
			dir := filepath.Join(root, e.Name())
			if err := os.RemoveAll(dir); err != nil {
				log.Printf("cert: remove leftover legacy dir %s: %v", dir, err)
			}
		}
	}
}

// UpdateMeta refreshes the parsed certificate metadata from the PEM that now
// lives in the database.
func (m *Manager) UpdateMeta(cert *db.Certificate) error {
	if cert == nil {
		return nil
	}
	certPEM, _, err := m.readCertPEM(cert)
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
	if len(updates) == 0 {
		return nil
	}
	return m.DB.Model(cert).Updates(updates).Error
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
	m.mu.Lock()
	for _, n := range oldNames {
		if n != "" {
			delete(m.cache, strings.ToLower(n))
		}
	}
	m.mu.Unlock()
	return m.LoadAll()
}
