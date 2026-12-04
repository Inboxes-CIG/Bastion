package cert

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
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

func (m *Manager) csrPath(id uuid.UUID) string {
	return filepath.Join(m.manualDir(id), "csr.pem")
}

func (m *Manager) hasCSRFile(id uuid.UUID) bool {
	if id == uuid.Nil {
		return false
	}
	_, err := os.Stat(m.csrPath(id))
	return err == nil
}

// writeCSRFile stores a validated CSR next to the certificate. An empty value
// removes an existing CSR file.
func (m *Manager) writeCSRFile(id uuid.UUID, csrPEM string) error {
	path := m.csrPath(id)
	if strings.TrimSpace(csrPEM) == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := validateCSR(csrPEM); err != nil {
		return err
	}
	dir := m.manualDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return err
	}
	data := strings.TrimSpace(csrPEM) + "\n"
	return writeAtomic(path, []byte(data), 0o644)
}

// HasCSR reports whether a CSR is stored for the certificate.
func (m *Manager) HasCSR(cert *db.Certificate) bool {
	if cert == nil {
		return false
	}
	if cert.CSRPath != "" {
		if _, err := os.Stat(cert.CSRPath); err == nil {
			return true
		}
	}
	return m.hasCSRFile(cert.ID)
}

// ReadCSR returns the stored CSR PEM.
func (m *Manager) ReadCSR(cert *db.Certificate) (string, error) {
	if cert == nil {
		return "", fmt.Errorf("certificate missing")
	}
	path := cert.CSRPath
	if path == "" {
		path = m.csrPath(cert.ID)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SetCSR stores or removes the CSR for an existing manual certificate.
func (m *Manager) SetCSR(cert *db.Certificate, csrPEM string) error {
	if cert == nil {
		return fmt.Errorf("certificate missing")
	}
	if cert.Source != "manual" {
		return fmt.Errorf("only manual certificates can store a CSR")
	}
	if err := m.writeCSRFile(cert.ID, csrPEM); err != nil {
		return err
	}
	if strings.TrimSpace(csrPEM) == "" {
		cert.CSRPath = ""
	} else {
		cert.CSRPath = m.csrPath(cert.ID)
	}
	if err := m.DB.Model(cert).Update("csr_path", cert.CSRPath).Error; err != nil {
		return err
	}
	return m.UpdateMeta(cert)
}
