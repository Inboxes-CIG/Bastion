package accesslog

import "testing"

func TestBlockReasonLabel(t *testing.T) {
	cases := []struct {
		reason  string
		country string
		want    string
	}{
		{"geoip", "US", "geoip (US)"},
		{"geoip", "", "geoip"},
		{"", "US", "unknown"},
		{"auto_ban", "US", "auto_ban"},
		{"geoip (FR)", "US", "geoip (FR)"},
	}
	for _, tc := range cases {
		got := blockReasonLabel(Entry{BlockReason: tc.reason, Country: tc.country})
		if got != tc.want {
			t.Errorf("blockReasonLabel(%q, %q) = %q, want %q", tc.reason, tc.country, got, tc.want)
		}
	}
}
