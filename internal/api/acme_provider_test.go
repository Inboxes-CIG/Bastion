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
