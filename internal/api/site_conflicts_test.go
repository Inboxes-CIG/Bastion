package api

import (
	"testing"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
)

func TestFindSiteDomainConflict(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	sites := []db.Site{
		{ID: id1, Domain: "example.com", ExtraDomains: db.StringArray{"www.example.com", "shop.example.com"}},
		{ID: id2, Domain: "other.org"},
	}
	cases := []struct {
		name       string
		domain     string
		extras     []string
		exclude    uuid.UUID
		wantDomain string
		wantOwner  string
	}{
		{"primary conflict", "example.com", nil, uuid.Nil, "example.com", "example.com"},
		{"case and trailing dot", "EXAMPLE.COM.", nil, uuid.Nil, "example.com", "example.com"},
		{"alias conflict", "new.test", []string{"shop.example.com"}, uuid.Nil, "shop.example.com", "example.com"},
		{"self excluded", "example.com", []string{"example.com"}, id1, "", ""},
		{"no conflict", "new.test", []string{"www.new.test"}, uuid.Nil, "", ""},
	}
	for _, tc := range cases {
		dom, owner := findSiteDomainConflict(tc.domain, tc.extras, sites, tc.exclude)
		if dom != tc.wantDomain || owner != tc.wantOwner {
			t.Fatalf("%s: got (%q, %q), want (%q, %q)", tc.name, dom, owner, tc.wantDomain, tc.wantOwner)
		}
	}
}
