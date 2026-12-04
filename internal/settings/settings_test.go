package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeDefaults(t *testing.T) {
	n := Notifications{}
	n.normalize()
	if n.TLS != "starttls" || n.Port != 587 || n.DefaultDaysBefore != 30 {
		t.Fatalf("unexpected defaults: %+v", n)
	}
	n = Notifications{Port: 465}
	n.normalize()
	if n.TLS != "tls" || n.Port != 465 {
		t.Fatalf("unexpected tls defaults: %+v", n)
	}
	n = Notifications{DefaultDaysBefore: 99}
	n.normalize()
	if n.DefaultDaysBefore != 30 {
		t.Fatalf("threshold not clamped: %d", n.DefaultDaysBefore)
	}
}

func TestStorePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := New(path)
	n := Notifications{
		Enabled:            true,
		Host:               "smtp.example.test",
		Port:               587,
		TLS:                "starttls",
		Username:           "user",
		Password:           "secret",
		From:               "bastion@example.test",
		FallbackRecipients: []string{"ops@example.test"},
		DefaultDaysBefore:  21,
	}
	if err := s.UpdateNotifications(n); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	reloaded := New(path).Get().Notifications
	if reloaded.Host != n.Host || reloaded.Password != n.Password || reloaded.DefaultDaysBefore != 21 {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
	if len(reloaded.FallbackRecipients) != 1 || reloaded.FallbackRecipients[0] != "ops@example.test" {
		t.Fatalf("recipients mismatch: %+v", reloaded.FallbackRecipients)
	}
}
