package cert

import (
	"reflect"
	"testing"
	"time"

	"github.com/inboxes-cig/bastion/internal/db"
)

func TestGroupSiteDomainsUsesOnlyConfiguredNames(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []SiteDomainGroup
	}{
		{
			name: "apex and configured www form one group",
			in:   []string{"example.com", "www.example.com", "shop.example.com"},
			want: []SiteDomainGroup{
				{Key: "example.com", Domains: []string{"example.com", "www.example.com"}},
				{Key: "shop.example.com", Domains: []string{"shop.example.com"}},
			},
		},
		{
			name: "apex without www alias stays alone",
			in:   []string{"example.com"},
			want: []SiteDomainGroup{{Key: "example.com", Domains: []string{"example.com"}}},
		},
		{
			name: "www without apex stays alone",
			in:   []string{"www.example.com"},
			want: []SiteDomainGroup{{Key: "www.example.com", Domains: []string{"www.example.com"}}},
		},
		{
			name: "www primary and apex alias form one group",
			in:   []string{"www.example.com", "example.com"},
			want: []SiteDomainGroup{{Key: "example.com", Domains: []string{"example.com", "www.example.com"}}},
		},
		{
			name: "subdomain and configured www subdomain form one group",
			in:   []string{"shop.example.com", "www.shop.example.com"},
			want: []SiteDomainGroup{{Key: "shop.example.com", Domains: []string{"shop.example.com", "www.shop.example.com"}}},
		},
		{
			name: "normalize case trailing dot and duplicates",
			in:   []string{" Example.COM. ", "www.example.com", "EXAMPLE.com"},
			want: []SiteDomainGroup{{Key: "example.com", Domains: []string{"example.com", "www.example.com"}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := GroupSiteDomains(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("GroupSiteDomains(%v) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

func TestRenewalWindowAdaptsToLifetime(t *testing.T) {
	now := time.Now()
	mk := func(days int) *db.Certificate {
		nb := now.Add(-time.Hour)
		na := nb.Add(time.Duration(days) * 24 * time.Hour)
		return &db.Certificate{NotBefore: &nb, NotAfter: &na}
	}
	cases := []struct {
		days int
		lead time.Duration
	}{
		{90, 30 * 24 * time.Hour},
		{365, 30 * 24 * time.Hour},
		{30, 10 * 24 * time.Hour},
		{6, 2 * 24 * time.Hour},
		{1, 8 * time.Hour},
	}
	for _, tc := range cases {
		c := mk(tc.days)
		if got := RenewalLead(c); got != tc.lead {
			t.Fatalf("lifetime %d days: lead = %v, want %v", tc.days, got, tc.lead)
		}
	}
	c := mk(6)
	if RenewalDue(c, now) {
		t.Fatal("6-day cert must not renew immediately")
	}
	if !RenewalDue(c, now.Add(4*24*time.Hour)) {
		t.Fatal("6-day cert must renew within 2 days of expiry")
	}
	if RenewalLead(&db.Certificate{}) != 30*24*time.Hour {
		t.Fatal("nil dates must fall back to 30 days")
	}
}

func TestRenewalLeadConfiguredDays(t *testing.T) {
	now := time.Now()
	nb := now.Add(-time.Hour)
	na90 := nb.Add(90 * 24 * time.Hour)
	c90 := &db.Certificate{NotBefore: &nb, NotAfter: &na90}
	if got := RenewalLeadForDays(c90, 30); got != 30*24*time.Hour {
		t.Fatalf("90d configured 30d lead = %v", got)
	}
	if got := RenewalLeadForDays(c90, 80); got != 60*24*time.Hour {
		t.Fatalf("lead must cap at 2/3 lifetime, got %v", got)
	}
	if got := RenewalLeadForDays(c90, 0); got != 30*24*time.Hour {
		t.Fatalf("0 must keep automatic lead, got %v", got)
	}
	na6 := nb.Add(6 * 24 * time.Hour)
	c6 := &db.Certificate{NotBefore: &nb, NotAfter: &na6}
	if got := RenewalLeadForDays(c6, 2); got != 2*24*time.Hour {
		t.Fatalf("6d configured 2d lead = %v", got)
	}
	if got := RenewalLeadForDays(c6, 5); got != 4*24*time.Hour {
		t.Fatalf("6d lead cap = %v, want 4d", got)
	}
	if RenewalDueWithDays(c6, now.Add(3*24*time.Hour), 2) {
		t.Fatal("6d cert with 2d lead must not renew 3d before expiry")
	}
	if !RenewalDueWithDays(c6, now.Add(4*24*time.Hour), 2) {
		t.Fatal("6d cert with 2d lead must renew 4d after issue (2d before expiry)")
	}
}
