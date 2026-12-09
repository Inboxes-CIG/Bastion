package accesslog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSiteStatsDayCacheInvalidatesOnFileGrowth(t *testing.T) {
	dir := t.TempDir()
	l := NewWithPersistence(dir, "", 100, 30)
	defer l.Close()

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	path := filepath.Join(dir, "access-"+yesterday.Format("2006-01-02")+".jsonl")
	appendEntries := func(entries ...Entry) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			b, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write(append(b, '\n')); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	entry := func(ip string, status int, blocked bool) Entry {
		return Entry{Time: yesterday, ClientIP: ip, Domain: "app.test", Host: "app.test", Status: status, Blocked: blocked, BlockReason: "waf_test"}
	}
	appendEntries(entry("10.0.0.1", 200, false), entry("10.0.0.2", 403, true))

	hosts := map[string]string{"app.test": "app.test"}
	since := now.Add(-48 * time.Hour)
	got := l.SiteStatsSince(since, hosts)["app.test"]
	if got.Total != 2 || got.Blocked != 1 || got.Allowed != 1 {
		t.Fatalf("first query: %+v", got)
	}

	// A different window key bypasses the result cache. The stale snapshot is
	// served immediately while the per-day cache is refreshed; the refresh
	// must notice the larger file and pick up the new entry.
	appendEntries(entry("10.0.0.3", 200, false))
	got = l.SiteStatsSince(now.Add(-49*time.Hour), hosts)["app.test"]
	if got.Total != 2 {
		t.Fatalf("stale total = %d, want 2", got.Total)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if l.SiteStatsSince(now.Add(-49*time.Hour), hosts)["app.test"].Total == 3 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("background refresh did not pick up the new entry")
}
