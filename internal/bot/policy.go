package bot

import (
	"fmt"
	"strings"

	"github.com/inboxes-cig/bastion/internal/db"
)

type Effective struct {
	Mode      string
	Allow     []string
	Block     []string
	Verify    bool
	Exempt    bool
	GeoExempt bool
}

func NormalizeMode(mode, def string, allowInherit bool) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = def
	}
	switch m {
	case "inherit":
		if !allowInherit {
			return "off", nil
		}
		return "inherit", nil
	case "off", "allowlist", "blocklist":
		return m, nil
	}
	return "", fmt.Errorf("bot_mode must be inherit, off, allowlist or blocklist")
}

func NormalizeIDs(ids []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !ValidID(id) {
			return nil, fmt.Errorf("unknown bot %q", raw)
		}
		seen[id] = true
		out = append(out, id)
	}
	// Stable catalog order keeps the UI predictable.
	order := map[string]int{}
	for i, info := range List() {
		order[info.ID] = i
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && order[out[j]] < order[out[j-1]]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// EffectivePolicy resolves bot settings from location, site and template.
func EffectivePolicy(
	locMode string, locAllow, locBlock []string, locVerify, locExempt, locGeoExempt *bool,
	siteMode string, siteAllow, siteBlock []string, siteVerify, siteExempt, siteGeoExempt *bool,
	tmplMode string, tmplAllow, tmplBlock []string, tmplVerify, tmplExempt, tmplGeoExempt *bool,
) Effective {
	out := Effective{Mode: "off", Verify: true, Exempt: true}
	if m, err := NormalizeMode(locMode, "inherit", true); err == nil && m != "inherit" {
		out.Mode, out.Allow, out.Block = m, locAllow, locBlock
	} else if m, err := NormalizeMode(siteMode, "inherit", true); err == nil && m != "inherit" {
		out.Mode, out.Allow, out.Block = m, siteAllow, siteBlock
	} else if m, err := NormalizeMode(tmplMode, "off", false); err == nil && m != "inherit" {
		out.Mode, out.Allow, out.Block = m, tmplAllow, tmplBlock
	}
	switch {
	case locVerify != nil:
		out.Verify = *locVerify
	case siteVerify != nil:
		out.Verify = *siteVerify
	case tmplVerify != nil:
		out.Verify = *tmplVerify
	}
	switch {
	case locExempt != nil:
		out.Exempt = *locExempt
	case siteExempt != nil:
		out.Exempt = *siteExempt
	case tmplExempt != nil:
		out.Exempt = *tmplExempt
	}
	switch {
	case locGeoExempt != nil:
		out.GeoExempt = *locGeoExempt
	case siteGeoExempt != nil:
		out.GeoExempt = *siteGeoExempt
	case tmplGeoExempt != nil:
		out.GeoExempt = *tmplGeoExempt
	}
	return out
}

// EffectiveCustomBots resolves the custom bot rule list from location, site
// and template. "own" replaces the parent list; "inherit" keeps it.
func EffectiveCustomBots(
	locMode string, loc []db.CustomBot,
	siteMode string, site []db.CustomBot,
	tmplMode string, tmpl []db.CustomBot,
) []db.CustomBot {
	if strings.EqualFold(strings.TrimSpace(locMode), "own") {
		return loc
	}
	if strings.EqualFold(strings.TrimSpace(siteMode), "own") {
		return site
	}
	return tmpl
}

// MatchCustom returns the first enabled custom rule whose Match substring is
// contained in the user agent.
func MatchCustom(rules []db.CustomBot, ua string) *db.CustomBot {
	if ua == "" {
		return nil
	}
	lower := strings.ToLower(ua)
	for i := range rules {
		if !rules[i].Enabled || strings.TrimSpace(rules[i].Match) == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(strings.TrimSpace(rules[i].Match))) {
			return &rules[i]
		}
	}
	return nil
}
