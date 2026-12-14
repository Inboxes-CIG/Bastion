package api

import (
	"strings"
	"testing"
)

func TestWriteExportGroupResolvesTemplate(t *testing.T) {
	siteMap := map[string]any{"http2_enabled": nil}
	tplMap := map[string]any{"http2_enabled": true}
	var b strings.Builder
	writeExportGroup(&b, "HTTP & TLS", "http", siteMap, tplMap, nil, "Default", false, map[string]string{})
	out := b.String()
	if !strings.Contains(out, "| HTTP/2 | — | an | an | Template: Default |") {
		t.Fatalf("unexpected table:\n%s", out)
	}
}

func TestWriteExportGroupLocationOverride(t *testing.T) {
	siteMap := map[string]any{"http3_enabled": true}
	tplMap := map[string]any{"http3_enabled": true}
	locMap := map[string]any{"http3_enabled": false}
	var b strings.Builder
	writeExportGroup(&b, "HTTP & TLS", "http", siteMap, tplMap, locMap, "Default", true, map[string]string{})
	out := b.String()
	if !strings.Contains(out, "| HTTP/3 | aus | an | an | aus | Location |") {
		t.Fatalf("unexpected location table:\n%s", out)
	}
}

func TestExportValueAndEscaping(t *testing.T) {
	if got := exportValue(false); got != "aus" {
		t.Fatalf("false = %q", got)
	}
	if got := exportValue([]any{"GET", "POST"}); got != "GET, POST" {
		t.Fatalf("list = %q", got)
	}
	if got := markdownCell("a|b"); got != "a\\|b" {
		t.Fatalf("escaping = %q", got)
	}
}
