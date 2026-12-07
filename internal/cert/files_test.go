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
	"testing"
	"time"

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
