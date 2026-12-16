package cert

import (
	"reflect"
	"testing"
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
