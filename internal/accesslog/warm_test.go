package accesslog

import (
	"testing"
	"time"
)

func TestWarmStatsPopulatesCaches(t *testing.T) {
	l := NewWithPersistence(t.TempDir(), "", 100, 30)
	defer l.Close()

	l.warmStats(map[string]string{"app.test": "app.test"}, time.Now())

	l.siteStatsMu.Lock()
	nSite := len(l.siteStatsCache)
	l.siteStatsMu.Unlock()
	l.topMu.Lock()
	nTop := len(l.topCache)
	l.topMu.Unlock()
	l.mu.Lock()
	nWindow := len(l.windowCache)
	l.mu.Unlock()

	if nSite == 0 || nTop == 0 || nWindow == 0 {
		t.Fatalf("caches not warmed: site=%d top=%d window=%d", nSite, nTop, nWindow)
	}
}
