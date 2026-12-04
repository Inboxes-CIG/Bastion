package certnotify

import (
	"strings"
	"testing"
	"time"

	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/settings"
)

func TestThresholdFor(t *testing.T) {
	cfg := settings.Notifications{DefaultDaysBefore: 25}
	if got := thresholdFor(cfg, db.Tenant{NotifyDaysBefore: 40}, true); got != 40 {
		t.Fatalf("tenant threshold = %d", got)
	}
	if got := thresholdFor(cfg, db.Tenant{}, true); got != 25 {
		t.Fatalf("default threshold = %d", got)
	}
	if got := thresholdFor(settings.Notifications{}, db.Tenant{}, false); got != 30 {
		t.Fatalf("fallback threshold = %d", got)
	}
}

func TestRecipientsFor(t *testing.T) {
	cfg := settings.Notifications{FallbackRecipients: []string{"fallback@example.test"}}
	cert := db.Certificate{Domain: "app.example.test"}
	got := recipientsFor(&cert, db.Tenant{}, false, cfg)
	if len(got) != 1 || got[0] != "fallback@example.test" {
		t.Fatalf("fallback recipients = %+v", got)
	}
	cert.Email = "owner@example.test"
	got = recipientsFor(&cert, db.Tenant{}, false, cfg)
	if len(got) != 1 || got[0] != "owner@example.test" {
		t.Fatalf("cert email recipients = %+v", got)
	}
	got = recipientsFor(&cert, db.Tenant{NotifyRecipients: db.StringArray{"tenant@example.test"}}, true, cfg)
	if len(got) != 1 || got[0] != "tenant@example.test" {
		t.Fatalf("tenant recipients = %+v", got)
	}
}

func TestBuildMessage(t *testing.T) {
	na := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cert := db.Certificate{Domain: "app.example.test", Issuer: "test", Source: "manual", NotAfter: &na}
	subject, body := buildMessage(&cert, []string{"app.example.test", "www.app.example.test"}, 12)
	if !strings.Contains(subject, "12 Tagen") {
		t.Fatalf("subject = %q", subject)
	}
	for _, want := range []string{"app.example.test", "www.app.example.test", "Aussteller: test", "Verbleibende Tage: 12"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	subject, _ = buildMessage(&cert, nil, -1)
	if !strings.Contains(subject, "abgelaufen") {
		t.Fatalf("expired subject = %q", subject)
	}
}
