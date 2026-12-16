package api

import "testing"

func TestValidateDirectoryURL(t *testing.T) {
	valid := []string{
		"https://acme.example.com/directory",
		"https://acme.zerossl.com/v2/DV90",
	}
	for _, raw := range valid {
		if _, err := validateDirectoryURL(raw); err != nil {
			t.Fatalf("valid URL %q rejected: %v", raw, err)
		}
	}
	invalid := []string{
		"",
		"http://acme.example.com/directory",
		"https://user:pass@acme.example.com/directory",
		"ftp://acme.example.com/directory",
		"https://acme.example.com/dir ectory",
		"not a url",
	}
	for _, raw := range invalid {
		if _, err := validateDirectoryURL(raw); err == nil {
			t.Fatalf("invalid URL %q accepted", raw)
		}
	}
}

func TestValidateProviderEmail(t *testing.T) {
	if got, err := validateProviderEmail(" ops@example.com "); err != nil || got != "ops@example.com" {
		t.Fatalf("valid email: %q %v", got, err)
	}
	if _, err := validateProviderEmail(""); err != nil {
		t.Fatalf("empty email should be allowed: %v", err)
	}
	if _, err := validateProviderEmail("not-an-email"); err == nil {
		t.Fatal("invalid email accepted")
	}
}

func TestValidateProviderProfileAndValidity(t *testing.T) {
	for _, raw := range []string{"", "classic", "shortlived", "tls-server_2026.v1"} {
		if _, err := validateProviderProfile(raw); err != nil {
			t.Fatalf("valid profile %q rejected: %v", raw, err)
		}
	}
	for _, raw := range []string{"bad profile", "bad/profile", "bad:profile", "a" + string(make([]byte, 100))} {
		if _, err := validateProviderProfile(raw); err == nil {
			t.Fatalf("invalid profile %q accepted", raw)
		}
	}
	for _, n := range []int{0, 1, 90, 365, 3650} {
		if err := validateValidityDays(n); err != nil {
			t.Fatalf("valid validity %d rejected: %v", n, err)
		}
	}
	for _, n := range []int{-1, 3651} {
		if err := validateValidityDays(n); err == nil {
			t.Fatalf("invalid validity %d accepted", n)
		}
	}
	for _, tc := range []struct {
		days, validity int
		ok             bool
	}{
		{0, 0, true}, {0, 90, true}, {30, 90, true}, {60, 90, true},
		{365, 0, true}, {366, 0, false}, {-1, 90, false}, {90, 90, false}, {6, 6, false}, {5, 6, true},
	} {
		err := validateRenewBeforeDays(tc.days, tc.validity)
		if (err == nil) != tc.ok {
			t.Fatalf("validateRenewBeforeDays(%d,%d) err=%v ok=%v", tc.days, tc.validity, err, tc.ok)
		}
	}
}

func TestNormalizeIssueProviderID(t *testing.T) {
	for _, in := range []string{"", "letsencrypt", "LEtsEncrypt"} {
		if got := normalizeIssueProviderID(in); got != "letsencrypt" {
			t.Fatalf("normalizeIssueProviderID(%q) = %q", in, got)
		}
	}
	if got := normalizeIssueProviderID(" 12345678-1234-1234-1234-123456789abc "); got != "12345678-1234-1234-1234-123456789abc" {
		t.Fatalf("uuid provider got %q", got)
	}
}
