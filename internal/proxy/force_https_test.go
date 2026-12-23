package proxy

import (
	"testing"

	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/db"
)

func boolPtrForTest(v bool) *bool { return &v }

func TestRedirectToHTTPSRequiresCertificate(t *testing.T) {
	tmpl := &db.SiteTemplate{ForceHTTPS: boolPtrForTest(true)}
	forceOn := &db.Site{ForceHTTPS: boolPtrForTest(true)}
	forceOff := &db.Site{ForceHTTPS: boolPtrForTest(false)}
	s := &Server{Certs: cert.NewManager(nil, "")}
	if s.redirectToHTTPS(forceOn, tmpl, "example.test") {
		t.Fatal("redirect without certificate = true, want false")
	}
	if s.redirectToHTTPS(forceOff, tmpl, "example.test") {
		t.Fatal("redirect with force_https=false = true, want false")
	}
	s.Certs = nil
	if s.redirectToHTTPS(forceOn, tmpl, "example.test") {
		t.Fatal("redirect with nil certificate manager = true, want false")
	}
}
