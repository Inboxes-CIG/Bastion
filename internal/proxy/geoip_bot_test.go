package proxy

import "testing"

func TestGeoCountryBlocked(t *testing.T) {
	if !geoCountryBlocked("block", []string{"US"}, "us") {
		t.Fatal("block mode must match countries case-insensitively")
	}
	if geoCountryBlocked("block", []string{"DE"}, "US") {
		t.Fatal("block mode must allow countries outside the list")
	}
	if geoCountryBlocked("block", nil, "US") || geoCountryBlocked("block", nil, "") {
		t.Fatal("empty block list must not block")
	}
	if !geoCountryBlocked("allow", []string{"DE"}, "US") {
		t.Fatal("allow mode must block countries outside a non-empty list")
	}
	if geoCountryBlocked("allow", []string{"US"}, "US") {
		t.Fatal("allow mode must allow listed countries")
	}
	if geoCountryBlocked("allow", nil, "US") {
		t.Fatal("allow mode with empty list must not block")
	}
}

func TestShouldBlockGeoIPWithBotExemption(t *testing.T) {
	if !shouldBlockGeoIP(true, false) {
		t.Fatal("geo block must apply when bot exemption is off")
	}
	if shouldBlockGeoIP(true, true) {
		t.Fatal("geo block must be skipped for exempt allowlisted bots")
	}
	if shouldBlockGeoIP(false, false) || shouldBlockGeoIP(false, true) {
		t.Fatal("unblocked request must stay allowed")
	}
}
