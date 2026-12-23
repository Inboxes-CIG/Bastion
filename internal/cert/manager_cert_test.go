package cert

import (
	"crypto/tls"
	"testing"
)

func TestHasCertificate(t *testing.T) {
	m := &Manager{
		cache: map[string]*tls.Certificate{
			"example.test": &tls.Certificate{},
			"*.wild.test":  &tls.Certificate{},
		},
		Default: &tls.Certificate{},
	}
	cases := []struct {
		host string
		want bool
	}{
		{"example.test", true},
		{"EXAMPLE.TEST", true},
		{"example.test.", true},
		{"example.test:443", true},
		{"other.test", false},
		{"foo.wild.test", true},
		{"a.b.wild.test", false},
		{"wild.test", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := m.HasCertificate(tc.host); got != tc.want {
			t.Fatalf("HasCertificate(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}
