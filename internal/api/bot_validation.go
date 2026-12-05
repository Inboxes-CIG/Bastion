package api

import (
	"fmt"
	"strings"

	"github.com/inboxes-cig/bastion/internal/bot"
	"github.com/inboxes-cig/bastion/internal/db"
)

func normalizeBotPolicy(mode string, allow, block []string, allowInherit bool) (string, db.StringArray, db.StringArray, error) {
	def := "off"
	if allowInherit {
		def = "inherit"
	}
	m, err := bot.NormalizeMode(mode, def, allowInherit)
	if err != nil {
		return "", nil, nil, err
	}
	a, err := bot.NormalizeIDs(allow)
	if err != nil {
		return "", nil, nil, err
	}
	b, err := bot.NormalizeIDs(block)
	if err != nil {
		return "", nil, nil, err
	}
	return m, db.StringArray(a), db.StringArray(b), nil
}

func normalizeCustomBots(mode string, rules []db.CustomBot, allowInherit bool) (string, []db.CustomBot, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		if allowInherit {
			m = "inherit"
		} else {
			m = "own"
		}
	}
	if m == "inherit" && !allowInherit {
		m = "own"
	}
	if m != "inherit" && m != "own" {
		return "", nil, fmt.Errorf("custom_bots_mode must be inherit or own")
	}
	if m == "inherit" {
		return m, nil, nil
	}
	if len(rules) > 50 {
		return "", nil, fmt.Errorf("at most 50 custom bot rules are allowed")
	}
	out := make([]db.CustomBot, 0, len(rules))
	for i, r := range rules {
		r.Name = strings.TrimSpace(r.Name)
		r.Match = strings.TrimSpace(r.Match)
		r.Action = strings.ToLower(strings.TrimSpace(r.Action))
		if r.Match == "" {
			return "", nil, fmt.Errorf("rule %d: match string required", i+1)
		}
		if len(r.Match) > 512 || strings.ContainsAny(r.Match, "\r\n") {
			return "", nil, fmt.Errorf("rule %d: invalid match string", i+1)
		}
		if r.Name == "" {
			r.Name = r.Match
		}
		if r.Action == "" {
			r.Action = "allow"
		}
		if r.Action != "allow" && r.Action != "block" {
			return "", nil, fmt.Errorf("rule %d: action must be allow or block", i+1)
		}
		out = append(out, r)
	}
	return m, out, nil
}
