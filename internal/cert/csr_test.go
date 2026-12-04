package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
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

func TestCSRFileLifecycle(t *testing.T) {
	m := &Manager{dir: t.TempDir()}
	id := uuid.New()
	csr := testCSR(t)
	if err := m.writeCSRFile(id, csr); err != nil {
		t.Fatal(err)
	}
	cert := &db.Certificate{ID: id, Domain: "example.test", Source: "manual"}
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
	if err := m.writeCSRFile(id, ""); err != nil {
		t.Fatal(err)
	}
	if m.HasCSR(cert) {
		t.Fatal("HasCSR = true after removal")
	}
	if _, err := os.Stat(m.csrPath(id)); !os.IsNotExist(err) {
		t.Fatalf("CSR file still exists: %v", err)
	}
}
