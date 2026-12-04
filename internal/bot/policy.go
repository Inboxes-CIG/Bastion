package bot

import (
	"fmt"
	"strings"
)

type Effective struct {
	Mode   string
	Allow  []string
	Block  []string
	Verify bool
	Exempt bool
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
	locMode string, locAllow, locBlock []string, locVerify, locExempt *bool,
	siteMode string, siteAllow, siteBlock []string, siteVerify, siteExempt *bool,
	tmplMode string, tmplAllow, tmplBlock []string, tmplVerify, tmplExempt *bool,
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
	return out
}
