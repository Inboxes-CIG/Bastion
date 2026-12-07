package settings

import "testing"

func newMemoryStore() (*Store, map[string]string) {
	kv := map[string]string{}
	s := newStore(
		func(key string) (string, bool) { v, ok := kv[key]; return v, ok },
		func(key, value string) error { kv[key] = value; return nil },
		"",
	)
	return s, kv
}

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

func TestBackupDefaults(t *testing.T) {
	var b Backup
	b.normalize()
	if b.Enabled || b.Time != "03:00" || b.KeepDays != 14 {
		t.Fatalf("unexpected backup defaults: %+v", b)
	}
	b = Backup{Time: "7:5", KeepDays: 999}
	b.normalize()
	if b.Time != "07:05" || b.KeepDays != 365 {
		t.Fatalf("backup not normalized: %+v", b)
	}
	for _, bad := range []string{"", "24:00", "12:60", "abc", "1:2:3"} {
		if _, _, ok := ParseClock(bad); ok {
			t.Fatalf("ParseClock(%q) accepted invalid value", bad)
		}
	}
}

func TestStorePersists(t *testing.T) {
	s, kv := newMemoryStore()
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
	if _, ok := kv[keyNotifications]; !ok {
		t.Fatal("notifications were not written")
	}
	reloaded := newStore(
		func(key string) (string, bool) { v, ok := kv[key]; return v, ok },
		func(key, value string) error { kv[key] = value; return nil },
		"",
	).Get().Notifications
	if reloaded.Host != n.Host || reloaded.Password != n.Password || reloaded.DefaultDaysBefore != 21 {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
	if len(reloaded.FallbackRecipients) != 1 || reloaded.FallbackRecipients[0] != "ops@example.test" {
		t.Fatalf("recipients mismatch: %+v", reloaded.FallbackRecipients)
	}
}

func TestStorePersistsBackup(t *testing.T) {
	s, kv := newMemoryStore()
	if err := s.UpdateBackup(Backup{Enabled: true, Time: "04:30", KeepDays: 30}); err != nil {
		t.Fatal(err)
	}
	reloaded := newStore(
		func(key string) (string, bool) { v, ok := kv[key]; return v, ok },
		func(key, value string) error { kv[key] = value; return nil },
		"",
	).Get().Backup
	if !reloaded.Enabled || reloaded.Time != "04:30" || reloaded.KeepDays != 30 {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
}
