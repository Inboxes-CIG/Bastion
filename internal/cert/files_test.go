package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
)

func testPair(t *testing.T) (string, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "example.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"example.test"},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(priv)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return string(certPEM), string(keyPEM)
}

func TestReadCertPEMFromDatabase(t *testing.T) {
	certPEM, keyPEM := testPair(t)
	m := &Manager{}
	gotCert, gotKey, err := m.readCertPEM(&db.Certificate{CertPEM: certPEM, KeyPEM: keyPEM})
	if err != nil {
		t.Fatal(err)
	}
	if gotCert != certPEM || gotKey != keyPEM {
		t.Fatal("round-trip mismatch")
	}
}

func TestReadCertPEMLegacyFileFallback(t *testing.T) {
	certPEM, keyPEM := testPair(t)
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	gotCert, gotKey, err := m.readCertPEM(&db.Certificate{CertPath: certPath, KeyPath: keyPath})
	if err != nil {
		t.Fatal(err)
	}
	if gotCert != certPEM || gotKey != keyPEM {
		t.Fatal("legacy fallback mismatch")
	}
}

func TestReadCertPEMMissing(t *testing.T) {
	if _, _, err := (&Manager{}).readCertPEM(&db.Certificate{}); err == nil {
		t.Fatal("expected error for empty certificate")
	}
}

func TestParseCertMeta(t *testing.T) {
	certPEM, _ := testPair(t)
	issuer, nb, na, leaf := parseCertMeta(certPEM)
	if issuer != "example.test" || nb == nil || na == nil || leaf == nil {
		t.Fatalf("unexpected metadata: issuer=%q nb=%v na=%v leaf=%v", issuer, nb, na, leaf)
	}
}

func TestNormalizeSelfSignedHosts(t *testing.T) {
	got := normalizeSelfSignedHosts([]string{" Example.Test ", "example.test", "bad host", ""})
	if len(got) != 1 || got[0] != "example.test" {
		t.Fatalf("got %v", got)
	}
}

func TestExportCertFilesMirror(t *testing.T) {
	certPEM, keyPEM := testPair(t)
	csrPEM := testCSR(t)
	dir := t.TempDir()
	m := &Manager{dir: dir}
	id := uuid.New()
	c := &db.Certificate{
		ID:        id,
		Domain:    "example.test",
		Issuer:    "example.test",
		Source:    "manual",
		CertPEM:   certPEM,
		KeyPEM:    keyPEM,
		CSRPEM:    csrPEM,
		CreatedAt: time.Now(),
	}
	if err := m.exportCertFiles(c, certPEM, keyPEM, csrPEM); err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "manual", id.String(), "cert.pem")
	keyPath := filepath.Join(dir, "manual", id.String(), "key.pem")
	csrPath := filepath.Join(dir, "manual", id.String(), "csr.pem")
	metaPath := filepath.Join(dir, "manual", id.String(), "meta.json")
	if b, err := os.ReadFile(certPath); err != nil || string(b) != certPEM {
		t.Fatalf("cert.pem mismatch: %v", err)
	}
	if b, err := os.ReadFile(keyPath); err != nil || string(b) != keyPEM {
		t.Fatalf("key.pem mismatch: %v", err)
	}
	if info, err := os.Stat(keyPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key.pem mode = %v, %v", info, err)
	}
	if b, err := os.ReadFile(csrPath); err != nil || strings.TrimSpace(string(b)) != strings.TrimSpace(csrPEM) {
		t.Fatalf("csr.pem mismatch: %v", err)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("meta.json missing: %v", err)
	}
	if err := m.exportCertFiles(c, certPEM, keyPEM, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(csrPath); !os.IsNotExist(err) {
		t.Fatalf("csr.pem should be removed, stat err = %v", err)
	}
	m.removeCertFiles(c)
	if _, err := os.Stat(filepath.Join(dir, "manual", id.String())); !os.IsNotExist(err) {
		t.Fatalf("certificate dir should be removed, stat err = %v", err)
	}
}

func TestExportIssuedCertFilesMirror(t *testing.T) {
	certPEM, keyPEM := testPair(t)
	dir := t.TempDir()
	m := &Manager{dir: dir}
	id := uuid.New()
	c := &db.Certificate{
		ID:        id,
		Domain:    "example.test",
		Issuer:    "Let's Encrypt",
		Source:    SourceLetsEncrypt,
		CertPEM:   certPEM,
		KeyPEM:    keyPEM,
		CreatedAt: time.Now(),
	}
	if err := m.exportCertFiles(c, certPEM, keyPEM, ""); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "issued", id.String())
	if b, err := os.ReadFile(filepath.Join(base, "cert.pem")); err != nil || string(b) != certPEM {
		t.Fatalf("issued cert.pem mismatch: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(base, "key.pem")); err != nil || string(b) != keyPEM {
		t.Fatalf("issued key.pem mismatch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "manual", id.String())); !os.IsNotExist(err) {
		t.Fatalf("issued cert must not be under manual/, stat err = %v", err)
	}
	m.removeCertFiles(c)
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatalf("issued cert dir should be removed, stat err = %v", err)
	}
}
