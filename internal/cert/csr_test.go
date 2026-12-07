package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/inboxes-cig/bastion/internal/db"
)

func testCSR(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "example.test"},
		DNSNames: []string{"example.test", "www.example.test"},
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func TestValidateCSR(t *testing.T) {
	if err := validateCSR(""); err != nil {
		t.Fatalf("empty CSR should be accepted: %v", err)
	}
	if err := validateCSR(testCSR(t)); err != nil {
		t.Fatalf("valid CSR rejected: %v", err)
	}
	if err := validateCSR("not a csr"); err == nil {
		t.Fatal("garbage should be rejected")
	}
	if err := validateCSR("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"); err == nil {
		t.Fatal("wrong PEM block should be rejected")
	}
}

func TestCSRDatabaseLifecycle(t *testing.T) {
	m := &Manager{}
	csr := testCSR(t)
	cert := &db.Certificate{Domain: "example.test", Source: "manual", CSRPEM: strings.TrimSpace(csr)}
	if !m.HasCSR(cert) {
		t.Fatal("HasCSR = false, want true")
	}
	got, err := m.ReadCSR(cert)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != strings.TrimSpace(csr) {
		t.Fatal("CSR round-trip mismatch")
	}
	cert.CSRPEM = ""
	if m.HasCSR(cert) {
		t.Fatal("HasCSR = true after removal")
	}
	if _, err := m.ReadCSR(cert); err == nil {
		t.Fatal("expected error for missing CSR")
	}
}

func TestCSRLegacyFileFallback(t *testing.T) {
	csr := testCSR(t)
	path := filepath.Join(t.TempDir(), "csr.pem")
	if err := os.WriteFile(path, []byte(csr), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	cert := &db.Certificate{Domain: "example.test", Source: "manual", CSRPath: path}
	if !m.HasCSR(cert) {
		t.Fatal("HasCSR = false, want true")
	}
	got, err := m.ReadCSR(cert)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != strings.TrimSpace(csr) {
		t.Fatal("legacy CSR mismatch")
	}
}
