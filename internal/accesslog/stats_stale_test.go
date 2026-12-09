package accesslog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatsForServesStaleWhileRefreshing(t *testing.T) {
	dir := t.TempDir()
	l := NewWithPersistence(dir, "", 100, 30)
	defer l.Close()

	now := time.Now()
	path := filepath.Join(dir, "access-"+now.Format("2006-01-02")+".jsonl")
	appendEntry := func(ip string) {
		e := Entry{Time: now.Add(-time.Hour), ClientIP: ip, Domain: "app.test", Host: "app.test", Status: 200}
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	appendEntry("10.0.0.1")
	appendEntry("10.0.0.2")

	since := now.Add(-24 * time.Hour)
	if got := l.StatsFor(since).Total; got != 2 {
		t.Fatalf("first query total = %d, want 2", got)
	}
	// Age the cached snapshot and add a request. A query for the next
	// five-minute bucket must return the stale snapshot immediately and
	// refresh in the background.
	l.mu.Lock()
	for k, e := range l.windowCache {
		e.at = time.Now().Add(-3 * time.Minute)
		l.windowCache[k] = e
	}
	l.mu.Unlock()
	appendEntry("10.0.0.3")

	next := since.Add(-5 * time.Minute)
	start := time.Now()
	got := l.StatsFor(next).Total
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("stale query took %s, want an immediate response", elapsed)
	}
	if got != 2 {
		t.Fatalf("stale total = %d, want 2", got)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if l.StatsFor(next).Total == 3 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("background refresh did not pick up the new entry")
}

func TestTopStatsServesStaleWhileRefreshing(t *testing.T) {
	dir := t.TempDir()
	l := NewWithPersistence(dir, "", 100, 30)
	defer l.Close()

	now := time.Now()
	path := filepath.Join(dir, "access-"+now.Format("2006-01-02")+".jsonl")
	appendEntry := func(ip string) {
		e := Entry{Time: now.Add(-time.Hour), ClientIP: ip, Domain: "app.test", Host: "app.test", Status: 200}
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	appendEntry("10.0.0.1")
	appendEntry("10.0.0.2")

	q := TopQuery{Since: now.Add(-24 * time.Hour), Domains: map[string]bool{"app.test": true}, Limit: 10}
	if got := l.TopStatsSince(q).Total; got != 2 {
		t.Fatalf("first query total = %d, want 2", got)
	}
	l.topMu.Lock()
	for k, e := range l.topCache {
		e.at = time.Now().Add(-6 * time.Minute)
		l.topCache[k] = e
	}
	l.topMu.Unlock()
	appendEntry("10.0.0.3")

	q2 := q
	q2.Since = q.Since.Add(-5 * time.Minute)
	start := time.Now()
	got := l.TopStatsSince(q2).Total
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("stale query took %s, want an immediate response", elapsed)
	}
	if got != 2 {
		t.Fatalf("stale total = %d, want 2", got)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if l.TopStatsSince(q2).Total == 3 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("background refresh did not pick up the new entry")
}
