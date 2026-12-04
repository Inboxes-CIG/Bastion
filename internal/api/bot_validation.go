package api

import (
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
