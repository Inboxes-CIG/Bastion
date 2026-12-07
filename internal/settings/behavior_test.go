package settings

import "testing"

func TestBadBehaviorDefaults(t *testing.T) {
	var b BadBehavior
	b.normalize()
	if b.Threshold != 50 || b.WindowSeconds != 600 || b.FirstBan != "10m" || b.SecondBan != "24h" {
		t.Fatalf("unexpected defaults: %+v", b)
	}
	if len(b.Statuses) != len(defaultBadStatuses) {
		t.Fatalf("statuses = %v", b.Statuses)
	}
	b = BadBehavior{Statuses: []int{401, 429, 444, 401, 500, 403}}
	b.normalize()
	if len(b.Statuses) != 2 || b.Statuses[0] != 401 || b.Statuses[1] != 403 {
		t.Fatalf("filtered statuses = %v", b.Statuses)
	}
}

func TestEnsureBadBehavior(t *testing.T) {
	s, kv := newMemoryStore()
	def := BadBehavior{Enabled: true, Statuses: []int{401, 404}, Threshold: 7, WindowSeconds: 120, FirstBan: "5m", SecondBan: "2h"}
	if err := s.EnsureBadBehavior(def); err != nil {
		t.Fatal(err)
	}
	got := newStore(
		func(key string) (string, bool) { v, ok := kv[key]; return v, ok },
		func(key, value string) error { kv[key] = value; return nil },
		"",
	).Get().Security.BadBehavior
	if !got.Enabled || got.Threshold != 7 || got.WindowSeconds != 120 || got.FirstBan != "5m" {
		t.Fatalf("reloaded = %+v", got)
	}
	if len(got.Statuses) != 2 {
		t.Fatalf("statuses = %v", got.Statuses)
	}
	// A second call must not overwrite persisted values.
	if err := s.EnsureBadBehavior(BadBehavior{Threshold: 99}); err != nil {
		t.Fatal(err)
	}
	if got := s.Get().Security.BadBehavior; got.Threshold != 7 {
		t.Fatalf("Ensure overwrote persisted settings: %+v", got)
	}
}
