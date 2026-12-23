package cert

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/inboxes-cig/bastion/internal/db"
)

// validateCSR accepts an empty value (meaning "no CSR") and otherwise requires
// a PEM-encoded PKCS#10 certificate request with a valid signature.
func validateCSR(csrPEM string) error {
	if strings.TrimSpace(csrPEM) == "" {
		return nil
	}
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil {
		return fmt.Errorf("invalid CSR PEM")
	}
	if block.Type != "CERTIFICATE REQUEST" && block.Type != "NEW CERTIFICATE REQUEST" {
		return fmt.Errorf("unexpected PEM block %q", block.Type)
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return fmt.Errorf("invalid CSR: %w", err)
	}
	if err := csr.CheckSignature(); err != nil {
		return fmt.Errorf("CSR signature: %w", err)
	}
	return nil
}

// HasCSR reports whether a CSR is stored for the certificate.
func (m *Manager) HasCSR(cert *db.Certificate) bool {
	if cert == nil {
		return false
	}
	if strings.TrimSpace(cert.CSRPEM) != "" {
		return true
	}
	if cert.CSRPath != "" {
		if b, err := os.ReadFile(cert.CSRPath); err == nil && strings.TrimSpace(string(b)) != "" {
			return true
		}
	}
	return false
}

// ReadCSR returns the stored CSR PEM. Legacy file-backed CSRs are read until
// MigrateManual imports them.
func (m *Manager) ReadCSR(cert *db.Certificate) (string, error) {
	if cert == nil {
		return "", fmt.Errorf("certificate missing")
	}
	if strings.TrimSpace(cert.CSRPEM) != "" {
		return cert.CSRPEM, nil
	}
	if cert.CSRPath != "" {
		b, err := os.ReadFile(cert.CSRPath)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return "", fmt.Errorf("no CSR stored")
}

// SetCSR stores or removes the CSR for an existing manual certificate.
func (m *Manager) SetCSR(cert *db.Certificate, csrPEM string) error {
	if cert == nil {
		return fmt.Errorf("certificate missing")
	}
	if cert.Source != "manual" {
		return fmt.Errorf("only manual certificates can store a CSR")
	}
	if err := validateCSR(csrPEM); err != nil {
		return err
	}
	cert.CSRPEM = strings.TrimSpace(csrPEM)
	cert.CSRPath = ""
	if err := m.DB.Model(cert).Updates(map[string]interface{}{
		"csr_pem":  cert.CSRPEM,
		"csr_path": "",
	}).Error; err != nil {
		return err
	}
	if certPEM, keyPEM, err := m.readCertPEM(cert); err == nil {
		if err := m.exportCertFiles(cert, certPEM, keyPEM, cert.CSRPEM); err != nil {
			log.Printf("cert: export %s (%s): %v", cert.Domain, cert.ID, err)
		}
	}
	return nil
}
