package customfilter

import (
	"testing"

	"github.com/inboxes-cig/bastion/internal/db"
)

func TestCompileAndMatch(t *testing.T) {
	set, err := Compile([]db.CustomFilter{
		{
			Name:           "reports bot",
			Enabled:        true,
			Action:         "block",
			UserAgentMatch: "contains",
			UserAgentValue: "xyz",
			PathMatch:      "prefix",
			PathValue:      "/berichte/",
			Method:         "GET",
		},
		{
			Name:           "regex bot",
			Enabled:        true,
			Action:         "log",
			UserAgentMatch: "regex",
			UserAgentValue: `(?i)trustedbypeoplecheck/\d+`,
			PathMatch:      "regex",
			PathValue:      `^/berichte/.*`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := set.Match("Mozilla/5.0 XYZ", "/berichte/2026", "GET"); !ok || r.Name != "reports bot" {
		t.Fatalf("expected reports bot, got %+v %v", r, ok)
	}
	if _, ok := set.Match("Mozilla/5.0 XYZ", "/other", "GET"); ok {
		t.Fatal("path should not match")
	}
	if r, ok := set.Match("TrustedByPeopleCheck/42", "/berichte/a", "GET"); !ok || r.Name != "regex bot" {
		t.Fatalf("expected regex bot, got %+v %v", r, ok)
	}
	if _, ok := set.Match("TrustedByPeopleCheck/42", "/other", "GET"); ok {
		t.Fatal("path regex should not match")
	}
}

func TestInvalidRegexRejected(t *testing.T) {
	err := Validate([]db.CustomFilter{{
		Name:           "broken",
		Enabled:        true,
		UserAgentMatch: "regex",
		UserAgentValue: "[",
	}})
	if err == nil {
		t.Fatal("expected invalid regex error")
	}
}

func TestDisabledRuleIgnored(t *testing.T) {
	set, err := Compile([]db.CustomFilter{{
		Name:           "off",
		Enabled:        false,
		UserAgentMatch: "contains",
		UserAgentValue: "bot",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set.Match("bot", "/", "GET"); ok {
		t.Fatal("disabled rule matched")
	}
}
