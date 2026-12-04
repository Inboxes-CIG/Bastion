package traffic

import (
	"strings"
	"testing"

	"github.com/inboxes-cig/bastion/internal/db"
)

func TestNormalizeMethods(t *testing.T) {
	mode, list, err := NormalizeMethods("", nil, true)
	if err != nil || mode != ModeInherit || list != nil {
		t.Fatalf("inherit default: %q %v %v", mode, list, err)
	}
	mode, list, err = NormalizeMethods("custom", []string{"post", "GET", "GET"}, true)
	if err != nil || mode != ModeCustom || strings.Join(list, ",") != "GET,POST" {
		t.Fatalf("custom: %q %v %v", mode, list, err)
	}
	if _, _, err := NormalizeMethods("custom", nil, true); err == nil {
		t.Fatal("empty custom list accepted")
	}
	if _, _, err := NormalizeMethods("custom", []string{"TRACE"}, true); err == nil {
		t.Fatal("unknown method accepted")
	}
	mode, _, err = NormalizeMethods("inherit", nil, false)
	if err != nil || mode != ModeAll {
		t.Fatalf("template inherit should become all: %q %v", mode, err)
	}
}

func TestEffectiveMethods(t *testing.T) {
	if m, _ := EffectiveMethods("custom", []string{"GET"}, "custom", []string{"POST"}, "", nil); m != ModeCustom {
		t.Fatal("location should win")
	}
	if m, list := EffectiveMethods("inherit", nil, "custom", []string{"POST"}, "", nil); m != ModeCustom || list[0] != "POST" {
		t.Fatal("site should win")
	}
	if m, list := EffectiveMethods("inherit", nil, "inherit", nil, "custom", []string{"PUT"}); m != ModeCustom || list[0] != "PUT" {
		t.Fatal("template should win")
	}
	if m, _ := EffectiveMethods("", nil, "", nil, "", nil); m != ModeAll {
		t.Fatal("default should be all")
	}
}

func TestAllowed(t *testing.T) {
	if ok, _ := Allowed("HEAD", ModeCustom, []string{"GET"}); !ok {
		t.Fatal("HEAD should follow GET")
	}
	ok, allow := Allowed("POST", ModeCustom, []string{"GET"})
	if ok || strings.Join(allow, ",") != "GET,HEAD" {
		t.Fatalf("allow header: %v %v", ok, allow)
	}
	if ok, _ := Allowed("POST", ModeCustom, nil); !ok {
		t.Fatal("empty custom list should fail open")
	}
}

func TestMatchRedirectAndLocation(t *testing.T) {
	rules := []db.RedirectRule{
		{Enabled: true, Match: "prefix", From: "/old", To: "/new", Status: 301, PreservePath: true, KeepQuery: true},
		{Enabled: true, Match: "prefix", From: "/old/deep", To: "/deep", Status: 302},
		{Enabled: true, Match: "exact", From: "/exact", To: "https://example.test/x", Status: 308},
	}
	if r := MatchRedirect(rules, "/older"); r != nil {
		t.Fatal("boundary match should not hit /older")
	}
	r := MatchRedirect(rules, "/old/deep/a")
	if r == nil || r.From != "/old/deep" {
		t.Fatalf("longest match expected, got %+v", r)
	}
	r = MatchRedirect(rules, "/old/a")
	if r == nil || r.From != "/old" {
		t.Fatalf("prefix match expected, got %+v", r)
	}
	if got := RedirectLocation(*r, "/old/a", "x=1"); got != "/new/a?x=1" {
		t.Fatalf("target = %q", got)
	}
	r = MatchRedirect(rules, "/exact")
	if r == nil || r.From != "/exact" {
		t.Fatal("exact match expected")
	}
	if got := RedirectLocation(*r, "/exact", ""); got != "https://example.test/x" {
		t.Fatalf("exact target = %q", got)
	}
}

func TestValidateRedirects(t *testing.T) {
	ok, err := ValidateRedirects([]db.RedirectRule{
		{Enabled: true, From: "/a", To: "/b", Status: 301},
		{Enabled: true, From: "/c", To: "https://example.test/x", Status: 308, PreservePath: true},
	})
	if err != nil || len(ok) != 2 || ok[0].Match != "prefix" {
		t.Fatalf("valid redirects: %+v %v", ok, err)
	}
	bad := [][]db.RedirectRule{
		{{From: "/a", To: "/a", Status: 301}},
		{{From: "a", To: "/b", Status: 301}},
		{{From: "/a", To: "javascript:alert(1)", Status: 301}},
		{{From: "/a", To: "/b", Status: 200}},
		{{From: "/a", To: "/a/x", Status: 301, PreservePath: true}},
	}
	for i, rules := range bad {
		if _, err := ValidateRedirects(rules); err == nil {
			t.Fatalf("bad rule set %d accepted", i)
		}
	}
}

func TestMaintenanceHTML(t *testing.T) {
	page := MaintenanceHTML("app.example.test", "", 120)
	if !strings.Contains(page, "app.example.test") || !strings.Contains(page, "120") {
		t.Fatalf("default page: %s", page)
	}
	custom := `<h1>{{site}}</h1><p>{{retry_after}}</p>`
	page = MaintenanceHTML("<app>", custom, 5)
	if !strings.Contains(page, "&lt;app&gt;") || !strings.Contains(page, "5") {
		t.Fatalf("custom page: %s", page)
	}
}
