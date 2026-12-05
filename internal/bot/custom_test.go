package bot

import (
	"testing"

	"github.com/inboxes-cig/bastion/internal/db"
)

func TestEffectiveCustomBots(t *testing.T) {
	loc := []db.CustomBot{{Name: "loc", Match: "loc"}}
	site := []db.CustomBot{{Name: "site", Match: "site"}}
	tmpl := []db.CustomBot{{Name: "tmpl", Match: "tmpl"}}
	if got := EffectiveCustomBots("own", loc, "own", site, "own", tmpl); got[0].Name != "loc" {
		t.Fatalf("location should win: %+v", got)
	}
	if got := EffectiveCustomBots("inherit", loc, "own", site, "own", tmpl); got[0].Name != "site" {
		t.Fatalf("site should win: %+v", got)
	}
	if got := EffectiveCustomBots("inherit", loc, "inherit", site, "own", tmpl); got[0].Name != "tmpl" {
		t.Fatalf("template should win: %+v", got)
	}
}

func TestMatchCustom(t *testing.T) {
	rules := []db.CustomBot{
		{Name: "disabled", Match: "MyBot", Action: "allow", Enabled: false},
		{Name: "block", Match: "BadBot", Action: "block", Enabled: true},
		{Name: "allow", Match: "MyBot", Action: "allow", Enabled: true},
	}
	if got := MatchCustom(rules, "Mozilla/5.0 MyBot/1.0"); got == nil || got.Name != "allow" {
		t.Fatalf("allow rule not matched: %+v", got)
	}
	if got := MatchCustom(rules, "Mozilla/5.0 badbot/2.0"); got == nil || got.Action != "block" {
		t.Fatalf("block rule not matched: %+v", got)
	}
	if got := MatchCustom(rules, "Mozilla/5.0 Chrome/157"); got != nil {
		t.Fatalf("unexpected match: %+v", got)
	}
	if got := MatchCustom(rules, ""); got != nil {
		t.Fatalf("empty UA matched: %+v", got)
	}
}
