package clientip

import (
	"net/http"
	"testing"
)

func TestClientUntrustedPeerIgnoresHeaders(t *testing.T) {
	tr, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{}
	h.Set("X-Forwarded-For", "1.2.3.4")
	h.Set("X-Real-IP", "5.6.7.8")
	if got := tr.Client("203.0.113.10:1234", h); got != "203.0.113.10" {
		t.Fatalf("got %q", got)
	}
}

func TestClientTrustedProxyRightmost(t *testing.T) {
	tr, err := Parse([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	h := http.Header{}
	h.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9, 10.0.0.5")
	if got := tr.Client("10.0.0.5:443", h); got != "203.0.113.9" {
		t.Fatalf("got %q", got)
	}
}

func TestClientSpoofedLeftIgnored(t *testing.T) {
	tr, _ := Parse([]string{"10.0.0.5"})
	h := http.Header{}
	h.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.20")
	if got := tr.Client("10.0.0.5:443", h); got != "203.0.113.20" {
		t.Fatalf("got %q", got)
	}
}

func TestClientRealIPFallback(t *testing.T) {
	tr, _ := Parse(nil) // loopback trusted
	h := http.Header{}
	h.Set("X-Real-IP", "203.0.113.30")
	if got := tr.Client("127.0.0.1:5000", h); got != "203.0.113.30" {
		t.Fatalf("got %q", got)
	}
}

func TestClientAllHopsTrusted(t *testing.T) {
	tr, _ := Parse([]string{"10.0.0.0/8"})
	h := http.Header{}
	h.Set("X-Forwarded-For", "10.0.0.2, 10.0.0.3")
	if got := tr.Client("10.0.0.4:443", h); got != "10.0.0.2" {
		t.Fatalf("got %q", got)
	}
}

func TestClientInvalidHeader(t *testing.T) {
	tr, _ := Parse(nil)
	h := http.Header{}
	h.Set("X-Forwarded-For", "not-an-ip, also-bad")
	if got := tr.Client("127.0.0.1:5000", h); got != "127.0.0.1" {
		t.Fatalf("got %q", got)
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := Parse([]string{"example.com"}); err == nil {
		t.Fatal("hostname accepted")
	}
	if _, err := Parse([]string{"10.0.0.0/99"}); err == nil {
		t.Fatal("bad CIDR accepted")
	}
}
