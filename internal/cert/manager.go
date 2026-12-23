package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

type Manager struct {
	DB          *gorm.DB
	dir         string
	SecretKey   string
	mu          sync.RWMutex
	cache       map[string]*tls.Certificate
	Default     *tls.Certificate
	storageOnce sync.Once
	storage     *DBStorage
	leMu        sync.Mutex
}

func NewManager(d *gorm.DB, storageDir string) *Manager {
	if strings.TrimSpace(storageDir) == "" {
		storageDir = "/var/lib/bastion/certs"
	}
	return &Manager{DB: d, dir: storageDir, cache: map[string]*tls.Certificate{}}
}

func (m *Manager) LoadAll() error {
	var certs []db.Certificate
	if err := m.DB.Find(&certs).Error; err != nil {
		return err
	}
	sort.SliceStable(certs, func(i, j int) bool {
		pi, pj := certLoadPriority(&certs[i]), certLoadPriority(&certs[j])
		if pi != pj {
			return pi < pj
		}
		var ti, tj time.Time
		if certs[i].NotAfter != nil {
			ti = *certs[i].NotAfter
		}
		if certs[j].NotAfter != nil {
			tj = *certs[j].NotAfter
		}
		if !ti.Equal(tj) {
			return ti.Before(tj)
		}
		return certs[i].CreatedAt.Before(certs[j].CreatedAt)
	})
	cache := map[string]*tls.Certificate{}
	for i := range certs {
		certPEM, keyPEM, err := m.readCertPEM(&certs[i])
		if err != nil {
			continue
		}
		c, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if err != nil {
			continue
		}
		names := []string{certs[i].Domain}
		if len(c.Certificate) > 0 {
			if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil {
				names = append(names, leaf.DNSNames...)
				for _, ip := range leaf.IPAddresses {
					names = append(names, ip.String())
				}
			}
		}
		for _, n := range names {
			cc := c
			cache[strings.ToLower(n)] = &cc
		}
	}
	m.mu.Lock()
	m.cache = cache
	m.mu.Unlock()
	m.syncCertFiles(certs)
	return nil
}

func certLoadPriority(c *db.Certificate) int {
	p := 10
	switch c.Source {
	case SourceLetsEncrypt, SourceACME:
		p = 20
	case "manual":
		p = 10
	case "selfsigned":
		p = 0
	}
	if c.ACMEGroupKey != "" && c.ACMEGroupKey != "all" {
		p += 5
	}
	return p
}

// HasCertificate reports whether the SNI cache contains a certificate for the
// given host (exact name or single-label wildcard). Unlike GetCertificate it
// does not fall back to the default/admin certificate.
func (m *Manager) HasCertificate(host string) bool {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(strings.TrimSuffix(host, "."), "[]"))
	if host == "" {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.cache[host]; ok {
		return true
	}
	// Wildcard fallback: *.example.com matches foo.example.com (one label).
	if i := strings.IndexByte(host, '.'); i > 0 {
		if _, ok := m.cache["*"+host[i:]]; ok {
			return true
		}
	}
	return false
}

func (m *Manager) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if hello.ServerName != "" {
		name := strings.ToLower(hello.ServerName)
		if c, ok := m.cache[name]; ok {
			return c, nil
		}
		// Wildcard fallback: *.example.com matches foo.example.com
		if i := strings.IndexByte(name, '.'); i > 0 {
			if c, ok := m.cache["*"+name[i:]]; ok {
				return c, nil
			}
		}
	}
	if m.Default != nil {
		return m.Default, nil
	}
	return nil, fmt.Errorf("no certificate for %s", hello.ServerName)
}

func (m *Manager) AddManual(domain, certPEM, keyPEM, csrPEM string, tenantID string) error {
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return fmt.Errorf("invalid cert/key: %w", err)
	}
	if err := validateCSR(csrPEM); err != nil {
		return err
	}
	issuer, notBefore, notAfter, leaf := parseCertMeta(certPEM)
	if issuer == "" {
		return fmt.Errorf("could not parse certificate")
	}
	id := uuid.New()
	createdAt := time.Now()
	cert := db.Certificate{
		ID:        id,
		Domain:    domain,
		Issuer:    issuer,
		NotBefore: notBefore,
		NotAfter:  notAfter,
		Source:    "manual",
		CertPEM:   certPEM,
		KeyPEM:    keyPEM,
		CSRPEM:    strings.TrimSpace(csrPEM),
		CreatedAt: createdAt,
	}
	if tenantID != "" {
		if tid, err := uuid.Parse(tenantID); err == nil {
			cert.TenantID = tid
		}
	}
	if err := m.DB.Create(&cert).Error; err != nil {
		return err
	}
	if err := m.exportCertFiles(&cert, certPEM, keyPEM, cert.CSRPEM); err != nil {
		log.Printf("cert: export %s (%s): %v", cert.Domain, cert.ID, err)
	}
	c, _ := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	names := []string{domain}
	if leaf != nil {
		names = append(names, leaf.DNSNames...)
		for _, ip := range leaf.IPAddresses {
			names = append(names, ip.String())
		}
	}
	m.mu.Lock()
	for _, n := range names {
		cc := c
		m.cache[strings.ToLower(n)] = &cc
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) Delete(domain string) error {
	var certs []db.Certificate
	m.DB.Where("domain = ?", domain).Find(&certs)
	for _, c := range certs {
		_ = m.DeleteByID(c.ID)
	}
	return nil
}

// ForgetDomain removes one label from the SNI cache. Used when a certificate's
// display domain is changed; SAN mappings remain intact.
func (m *Manager) ForgetDomain(domain string) {
	if domain == "" {
		return
	}
	m.mu.Lock()
	delete(m.cache, strings.ToLower(domain))
	m.mu.Unlock()
}

// DeleteByID removes a certificate, all of its SANs from the cache, and clears
// any site references so the site does not point to a deleted cert.
func (m *Manager) DeleteByID(id uuid.UUID) error {
	var cert db.Certificate
	if err := m.DB.First(&cert, "id = ?", id).Error; err != nil {
		return err
	}
	certPEM, _, _ := m.readCertPEM(&cert)
	names := m.SANsFromPEM(certPEM)
	if len(names) == 0 {
		names = []string{cert.Domain}
	}
	names = append(names, cert.Domain)

	m.mu.Lock()
	for _, n := range names {
		delete(m.cache, strings.ToLower(n))
	}
	m.mu.Unlock()

	m.DB.Model(&db.Site{}).Where("cert_id = ?", cert.ID).Update("cert_id", nil)
	if err := m.DB.Delete(&db.Certificate{}, "id = ?", id).Error; err != nil {
		return err
	}
	m.removeCertFiles(&cert)
	return nil
}

// Names returns the certificate's SANs plus its display domain.
func (m *Manager) Names(cert *db.Certificate) []string {
	if cert == nil {
		return nil
	}
	certPEM, _, err := m.readCertPEM(cert)
	if err != nil {
		return []string{cert.Domain}
	}
	names := m.SANsFromPEM(certPEM)
	names = append(names, cert.Domain)
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		out = append(out, n)
	}
	return out
}

func (m *Manager) GenerateSelfSigned(hosts []string) (*tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: hosts[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyBytes, _ := x509.MarshalECPrivateKey(priv)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}

	dbCert := db.Certificate{
		ID:        uuid.New(),
		Domain:    hosts[0],
		CertPEM:   string(certPEM),
		KeyPEM:    string(keyPEM),
		Issuer:    "self-signed",
		NotBefore: &tmpl.NotBefore,
		NotAfter:  &tmpl.NotAfter,
		Source:    "manual",
		CreatedAt: time.Now(),
	}
	m.DB.Where("domain = ?", hosts[0]).Delete(&db.Certificate{})
	m.DB.Create(&dbCert)
	if err := m.exportCertFiles(&dbCert, string(certPEM), string(keyPEM), ""); err != nil {
		log.Printf("cert: export %s (%s): %v", dbCert.Domain, dbCert.ID, err)
	}

	m.mu.Lock()
	for _, h := range hosts {
		key := strings.ToLower(h)
		if _, ok := m.cache[key]; !ok {
			cc := cert
			m.cache[key] = &cc
		}
	}
	m.Default = &cert
	m.mu.Unlock()
	return &cert, nil
}

// CreateSelfSigned generates a self-signed certificate for the given hosts,
// stores it in the database and returns the DB record.
func (m *Manager) CreateSelfSigned(hosts []string, validityDays int, keyType, tenantID string) (*db.Certificate, error) {
	hosts = normalizeSelfSignedHosts(hosts)
	if len(hosts) == 0 {
		return nil, fmt.Errorf("no domains provided")
	}
	if validityDays <= 0 {
		validityDays = 365
	}
	if validityDays > 3650 {
		validityDays = 3650
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	notBefore := time.Now().Add(-time.Hour)
	notAfter := time.Now().Add(time.Duration(validityDays) * 24 * time.Hour)

	var pub, priv interface{}
	var keyPEM []byte
	keyUsage := x509.KeyUsageDigitalSignature
	switch strings.ToLower(strings.TrimSpace(keyType)) {
	case "", "ec", "ec256", "ecdsa":
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		pub, priv = &key.PublicKey, key
		keyDER, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			return nil, err
		}
		keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	case "rsa2048", "rsa4096":
		bits := 2048
		if strings.EqualFold(keyType, "rsa4096") {
			bits = 4096
		}
		key, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			return nil, err
		}
		pub, priv = &key.PublicKey, key
		keyPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		keyUsage |= x509.KeyUsageKeyEncipherment
	default:
		return nil, fmt.Errorf("unsupported key type %q", keyType)
	}

	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: hosts[0]},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              keyUsage,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	// Validate the generated pair before it reaches the TLS cache.
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}

	id := uuid.New()
	createdAt := time.Now()
	cert := &db.Certificate{
		ID:        id,
		Domain:    hosts[0],
		Issuer:    "self-signed",
		NotBefore: &notBefore,
		NotAfter:  &notAfter,
		Source:    "selfsigned",
		CertPEM:   string(certPEM),
		KeyPEM:    string(keyPEM),
		CreatedAt: createdAt,
	}
	if tenantID != "" {
		if tid, err := uuid.Parse(tenantID); err == nil {
			cert.TenantID = tid
		}
	}
	if err := m.DB.Create(cert).Error; err != nil {
		return nil, err
	}
	if err := m.exportCertFiles(cert, string(certPEM), string(keyPEM), ""); err != nil {
		log.Printf("cert: export %s (%s): %v", cert.Domain, cert.ID, err)
	}

	m.mu.Lock()
	for _, h := range hosts {
		cc := c
		m.cache[strings.ToLower(h)] = &cc
	}
	m.mu.Unlock()
	return cert, nil
}

func normalizeSelfSignedHosts(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, h := range in {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimSuffix(h, ".")
		if h == "" || seen[h] {
			continue
		}
		if strings.ContainsAny(h, " /\\") {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	return out
}

func (m *Manager) BootstrapAdmin(hosts []string) error {
	var existing db.Certificate
	if err := m.DB.Where("domain = ? AND issuer = ?", hosts[0], "self-signed").First(&existing).Error; err == nil {
		certPEM, keyPEM, readErr := m.readCertPEM(&existing)
		c, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if readErr == nil && err == nil {
			m.mu.Lock()
			for _, h := range hosts {
				key := strings.ToLower(h)
				if _, ok := m.cache[key]; !ok {
					cc := c
					m.cache[key] = &cc
				}
			}
			m.Default = &c
			m.mu.Unlock()
			return nil
		}
	}
	_, err := m.GenerateSelfSigned(hosts)
	return err
}
