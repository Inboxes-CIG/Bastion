package proxy

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestHostname(t *testing.T) {
	cases := map[string]string{
		"www.example.com":        "www.example.com",
		"www.example.com:443":    "www.example.com",
		"[2001:db8::1]:443":      "2001:db8::1",
		"www.example.com.":       "www.example.com",
		"  www.example.com:8443": "www.example.com",
	}
	for in, want := range cases {
		if got := requestHostname(in); got != want {
			t.Fatalf("requestHostname(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTransportWithSNI(t *testing.T) {
	base := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	tr := transportWithSNI(base, "www.example.com")
	if tr == nil {
		t.Fatal("transportWithSNI returned nil")
	}
	if tr == base {
		t.Fatal("transportWithSNI returned the shared base transport")
	}
	if tr.TLSClientConfig.ServerName != "www.example.com" {
		t.Fatalf("SNI = %q", tr.TLSClientConfig.ServerName)
	}
	if base.TLSClientConfig.ServerName != "" {
		t.Fatal("base transport was mutated")
	}
}

func TestTransportForSNICachesBySNI(t *testing.T) {
	s := &Server{}
	base := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	a := s.transportForSNI(base, "a.example.com", false)
	b := s.transportForSNI(base, "a.example.com", false)
	if a == nil || a != b {
		t.Fatal("expected the same cached transport for one SNI")
	}
	c := s.transportForSNI(base, "b.example.com", false)
	if c == nil || c == a {
		t.Fatal("expected a separate transport for another SNI")
	}
	d := s.transportForSNI(base, "a.example.com", true)
	if d == nil || d == a {
		t.Fatal("expected a separate transport for insecure mode")
	}
}

func TestTransportWithSNIReachesUpstream(t *testing.T) {
	var gotSNI string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	srv.TLS = &tls.Config{
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			gotSNI = hello.ServerName
			return nil, nil
		},
	}
	srv.StartTLS()
	defer srv.Close()

	base := http.DefaultTransport.(*http.Transport).Clone()
	base.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	client := &http.Client{Transport: transportWithSNI(base, "www.example.test")}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if gotSNI != "www.example.test" {
		t.Fatalf("upstream saw SNI %q, want www.example.test", gotSNI)
	}
}
