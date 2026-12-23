package api

import "testing"

func TestNormalizeCertMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "combined", false},
		{"  ", "combined", false},
		{"combined", "combined", false},
		{" COMBINED ", "combined", false},
		{"per_domain", "per_domain", false},
		{" Per_Domain ", "per_domain", false},
		{"individual", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeCertMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("normalizeCertMode(%q) unexpectedly returned %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("normalizeCertMode(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestCertNameCoversHost(t *testing.T) {
	cases := []struct {
		name string
		host string
		want bool
	}{
		{"sdr.do5cth.de", "sdr.do5cth.de", true},
		{"SDR.DO5CTH.DE.", "sdr.do5cth.de", true},
		{"www.example.com", "example.com", false},
		{"*.example.com", "foo.example.com", true},
		{"*.example.com", "a.b.example.com", false},
		{"*.example.com", "example.com", false},
		{"", "example.com", false},
	}
	for _, tc := range cases {
		if got := certNameCoversHost(tc.name, tc.host); got != tc.want {
			t.Fatalf("certNameCoversHost(%q, %q) = %v, want %v", tc.name, tc.host, got, tc.want)
		}
	}
}

func TestCertCoverageMissing(t *testing.T) {
	names := []string{"sdr.do5cth.de", "www.sdr.do5cth.de"}
	if got := certCoverageMissing(names, []string{"sdr.do5cth.de", "www.sdr.do5cth.de"}); got != "" {
		t.Fatalf("unexpected missing domain %q", got)
	}
	if got := certCoverageMissing(names, []string{"sdr.do5cth.de", "sdr.inboxes.de"}); got != "sdr.inboxes.de" {
		t.Fatalf("missing = %q, want sdr.inboxes.de", got)
	}
	if got := certCoverageMissing([]string{"*.example.com"}, []string{"foo.example.com"}); got != "" {
		t.Fatalf("wildcard coverage failed: missing %q", got)
	}
}

func TestIsManualAssignableSource(t *testing.T) {
	if !isManualAssignableSource("manual") {
		t.Fatal("manual source should be assignable")
	}
	if !isManualAssignableSource("selfsigned") {
		t.Fatal("self-signed source should be assignable")
	}
	for _, src := range []string{"letsencrypt", "acme", "", "other"} {
		if isManualAssignableSource(src) {
			t.Fatalf("source %q should not be assignable", src)
		}
	}
}

func TestParseManualCertSelection(t *testing.T) {
	if id, ok := parseManualCertSelection("manual:1234"); !ok || id != "1234" {
		t.Fatalf("manual selection parsed as %q, %v", id, ok)
	}
	if id, ok := parseManualCertSelection(" MANUAL: 5678 "); !ok || id != "5678" {
		t.Fatalf("case-insensitive manual selection parsed as %q, %v", id, ok)
	}
	if _, ok := parseManualCertSelection("letsencrypt"); ok {
		t.Fatal("plain provider parsed as manual")
	}
	if _, ok := parseManualCertSelection("none"); ok {
		t.Fatal("none parsed as manual")
	}
}
