package proxy

import (
	"crypto/tls"
	"testing"

	"github.com/inboxes-cig/bastion/internal/cert"
)

func TestNoCertificateDisablesHTTP2AndH3(t *testing.T) {
	s := &Server{Certs: cert.NewManager(nil, "")}
	base := &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	for _, host := range []string{"nocert.example.test", ""} {
		cfg, err := s.tlsConfigForClient(&tls.ClientHelloInfo{ServerName: host}, base)
		if err != nil {
			t.Fatalf("tlsConfigForClient(%q): %v", host, err)
		}
		if cfg == nil || len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != "http/1.1" {
			t.Fatalf("tlsConfigForClient(%q) NextProtos = %v, want [http/1.1]", host, cfg)
		}
		if err := s.h3TLSConfigForClient(&tls.ClientHelloInfo{ServerName: host}); err == nil {
			t.Fatalf("h3TLSConfigForClient(%q) = nil, want error", host)
		}
	}
}
