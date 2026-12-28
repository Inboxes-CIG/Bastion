package api

import (
	"reflect"
	"testing"
)

func TestNormalizeDomainList(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"comma separated", []string{"www.example.com, shop.example.com"}, []string{"www.example.com", "shop.example.com"}},
		{"space and newline separated", []string{"www.example.com  shop.example.com\napi.example.com"}, []string{"www.example.com", "shop.example.com", "api.example.com"}},
		{"semicolon and duplicates", []string{"A.example.com; b.example.com", "a.example.com"}, []string{"A.example.com", "b.example.com"}},
		{"empty entries", []string{"", "  ", ","}, []string{}},
	}
	for _, tc := range cases {
		got := normalizeDomainList(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: normalizeDomainList(%v) = %v, want %v", tc.name, tc.in, got, tc.want)
		}
	}
}
