package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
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

func TestManualFilesRoundTrip(t *testing.T) {
	m := &Manager{dir: t.TempDir(), cache: map[string]*tls.Certificate{}}
	id := uuid.New()
	certPEM, keyPEM := testPair(t)
	nb := time.Now().Add(-time.Hour)
	na := time.Now().Add(time.Hour)

	if err := m.writeCertFiles(id, "example.test", "", certPEM, keyPEM, "test", "manual", &nb, &na, time.Now()); err != nil {
		t.Fatal(err)
	}
	certPath, keyPath := m.certPaths(id)
	if _, err := os.Stat(certPath); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(keyPath); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}

	cert := &db.Certificate{ID: id, Domain: "example.test", Source: "manual", CertPath: certPath, KeyPath: keyPath}
	gotCert, gotKey, err := m.readCertPEM(cert)
	if err != nil {
		t.Fatal(err)
	}
	if gotCert != certPEM || gotKey != keyPEM {
		t.Fatal("round-trip mismatch")
	}
	if err := m.UpdateMeta(cert); err != nil {
		t.Fatal(err)
	}
	m.removeCertFiles(cert)
	if _, err := os.Stat(certPath); !os.IsNotExist(err) {
		t.Fatalf("cert file still exists: %v", err)
	}
}
