package api

import "strings"

func normalizeWAFMode(v *string) *string {
	if v == nil {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(*v))
	switch mode {
	case "off", "audit", "block":
		return &mode
	default:
		return nil
	}
}
