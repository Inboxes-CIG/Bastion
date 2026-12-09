package accesslog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/inboxes-cig/bastion/internal/bot"
)

const (
	// Bound the transient aggregation maps. The top lists only need the
	// heavy hitters; without a cap a 30-day scan keeps every IP and agent in
	// memory until the scan finishes. Pruning keeps the highest counts, so
	// the top entries stay accurate while the peak heap stays bounded.
	topMaxIPs    = 20000
	topMaxAgents = 5000
)

type IPStat struct {
	IP       string           `json:"ip"`
	Country  string           `json:"country,omitempty"`
	Count    int64            `json:"count"`
	Reasons  map[string]int64 `json:"reasons,omitempty"`
	LastSeen time.Time        `json:"last_seen"`
}

type AgentStat struct {
	Label    string    `json:"label"`
	BotID    string    `json:"bot_id,omitempty"`
	Category string    `json:"category,omitempty"`
	Count    int64     `json:"count"`
	LastSeen time.Time `json:"last_seen"`
}

type TopStats struct {
	Since      time.Time   `json:"since"`
	Total      int64       `json:"total"`
	Blocked    int64       `json:"blocked"`
	Allowed    int64       `json:"allowed"`
	BlockedIPs []IPStat    `json:"blocked_ips"`
	AllowedIPs []IPStat    `json:"allowed_ips"`
	Agents     []AgentStat `json:"agents"`
	Bots       []AgentStat `json:"bots"`
}

type TopQuery struct {
	Since       time.Time
	Domains     map[string]bool
	IPFilter    string
	AgentFilter string
	Limit       int
}

type topCacheEntry struct {
	at    time.Time
	stats TopStats
}

type ipCounter struct {
	count     int64
	reasons   map[string]int64
	countries map[string]int64
	last      time.Time
}

// TopStatsSince aggregates the most frequent IPs and agents for the requested
// time range, optionally limited to tenant/site domains and IP/agent filters.
// Results are cached for five minutes.
func (l *Logger) TopStatsSince(q TopQuery) TopStats {
	if !q.Since.IsZero() {
		// Round the window so the cache key stays stable for a few minutes.
		q.Since = q.Since.Truncate(5 * time.Minute)
	}
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 10
	}
	key := topCacheKey(q)
	l.topMu.Lock()
	if l.topCache != nil {
		if e, ok := l.topCache[key]; ok {
			if time.Since(e.at) < 5*time.Minute {
				st := e.stats
				l.topMu.Unlock()
				return st
			}
			// Serve the stale snapshot immediately and refresh in the
			// background so the statistics page never waits for the scan.
			stale := e.stats
			if !l.topRefreshing[key] {
				if l.topRefreshing == nil {
					l.topRefreshing = map[string]bool{}
				}
				l.topRefreshing[key] = true
				l.topMu.Unlock()
				go func() {
					res := l.computeTopStats(q)
					l.topMu.Lock()
					if l.topCache == nil || len(l.topCache) > 500 {
						l.topCache = map[string]topCacheEntry{}
					}
					l.topCache[key] = topCacheEntry{at: time.Now(), stats: res}
					delete(l.topRefreshing, key)
					l.topMu.Unlock()
				}()
				return stale
			}
			l.topMu.Unlock()
			return stale
		}
	}
	l.topMu.Unlock()
	// No snapshot for this bucket: use the newest snapshot with the same
	// filters while refreshing, so a bucket rollover never blocks a request.
	l.topMu.Lock()
	var best topCacheEntry
	var bestAt time.Time
	suffix := key[strings.IndexByte(key, '|'):]
	for k, e := range l.topCache {
		if strings.HasSuffix(k, suffix) && e.at.After(bestAt) {
			best, bestAt = e, e.at
		}
	}
	if !bestAt.IsZero() {
		stale := best.stats
		if !l.topRefreshing[key] {
			if l.topRefreshing == nil {
				l.topRefreshing = map[string]bool{}
			}
			l.topRefreshing[key] = true
			l.topMu.Unlock()
			go func() {
				res := l.computeTopStats(q)
				l.topMu.Lock()
				if l.topCache == nil || len(l.topCache) > 500 {
					l.topCache = map[string]topCacheEntry{}
				}
				l.topCache[key] = topCacheEntry{at: time.Now(), stats: res}
				delete(l.topRefreshing, key)
				l.topMu.Unlock()
			}()
			return stale
		}
		l.topMu.Unlock()
		return stale
	}
	l.topMu.Unlock()
	res := l.computeTopStats(q)
	l.topMu.Lock()
	if l.topCache == nil || len(l.topCache) > 500 {
		l.topCache = map[string]topCacheEntry{}
	}
	l.topCache[key] = topCacheEntry{at: time.Now(), stats: res}
	l.topMu.Unlock()
	return res
}

func (l *Logger) computeTopStats(q TopQuery) TopStats {
	l.mu.Lock()
	dir := l.dir
	l.mu.Unlock()

	res := TopStats{Since: q.Since, BlockedIPs: []IPStat{}, AllowedIPs: []IPStat{}, Agents: []AgentStat{}, Bots: []AgentStat{}}
	if dir == "" {
		return res
	}

	blocked := map[string]*ipCounter{}
	allowed := map[string]int64{}
	lastSeen := map[string]time.Time{}
	agents := map[string]*AgentStat{}
	bots := map[string]*AgentStat{}
	uaCache := map[string]bot.AgentInfo{}
	ipFilter := strings.ToLower(strings.TrimSpace(q.IPFilter))
	agentFilter := strings.ToLower(strings.TrimSpace(q.AgentFilter))

	files, _ := l.Files()
	for _, f := range files {
		if !q.Since.IsZero() {
			name := strings.TrimSuffix(strings.TrimPrefix(f.Name, "access-"), ".jsonl")
			if d, err := time.ParseInLocation("2006-01-02", name, time.Local); err == nil {
				if d.AddDate(0, 0, 1).Before(q.Since) {
					continue
				}
			}
		}
		fh, err := os.Open(filepath.Join(dir, f.Name))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue
			}
			if e.Admin {
				continue
			}
			if !q.Since.IsZero() && e.Time.Before(q.Since) {
				continue
			}
			if !topDomainAllowed(q.Domains, e) {
				continue
			}
			res.Total++
			if e.Blocked {
				res.Blocked++
			} else {
				res.Allowed++
			}

			if ipFilter == "" || strings.Contains(strings.ToLower(e.ClientIP), ipFilter) {
				if e.Blocked {
					c := blocked[e.ClientIP]
					if c == nil {
						c = &ipCounter{reasons: map[string]int64{}}
						blocked[e.ClientIP] = c
					}
					c.count++
					c.reasons[blockReasonLabel(e)]++
					if e.Country != "" {
						if c.countries == nil {
							c.countries = map[string]int64{}
						}
						c.countries[e.Country]++
					}
				} else {
					allowed[e.ClientIP]++
				}
				if e.Time.After(lastSeen[e.ClientIP]) {
					lastSeen[e.ClientIP] = e.Time
				}
				if len(blocked) > 2*topMaxIPs || len(allowed) > 2*topMaxIPs {
					pruneTopIPs(blocked, allowed, lastSeen)
				}
			}

			ai := cachedAgentInfo(e.UserAgent, uaCache)
			if agentFilter == "" || strings.Contains(strings.ToLower(ai.Label), agentFilter) {
				target := agents
				if ai.IsBot {
					target = bots
				}
				a := target[ai.Label]
				if a == nil {
					a = &AgentStat{Label: ai.Label, BotID: ai.BotID, Category: ai.Category}
					target[ai.Label] = a
				}
				a.Count++
				if e.Time.After(a.LastSeen) {
					a.LastSeen = e.Time
				}
				if len(target) > 2*topMaxAgents {
					pruneAgentStats(target, topMaxAgents)
				}
			}
		}
		_ = fh.Close()
	}

	blockedIPs := make([]IPStat, 0, len(blocked))
	for ip, c := range blocked {
		blockedIPs = append(blockedIPs, IPStat{IP: ip, Country: topCountry(c.countries), Count: c.count, Reasons: c.reasons, LastSeen: lastSeen[ip]})
	}
	sort.Slice(blockedIPs, func(i, j int) bool {
		if blockedIPs[i].Count == blockedIPs[j].Count {
			return blockedIPs[i].IP < blockedIPs[j].IP
		}
		return blockedIPs[i].Count > blockedIPs[j].Count
	})
	if len(blockedIPs) > q.Limit {
		blockedIPs = blockedIPs[:q.Limit]
	}

	allowedIPs := make([]IPStat, 0, len(allowed))
	for ip, count := range allowed {
		allowedIPs = append(allowedIPs, IPStat{IP: ip, Count: count, LastSeen: lastSeen[ip]})
	}
	sort.Slice(allowedIPs, func(i, j int) bool {
		if allowedIPs[i].Count == allowedIPs[j].Count {
			return allowedIPs[i].IP < allowedIPs[j].IP
		}
		return allowedIPs[i].Count > allowedIPs[j].Count
	})
	if len(allowedIPs) > q.Limit {
		allowedIPs = allowedIPs[:q.Limit]
	}

	buildAgentList := func(src map[string]*AgentStat) []AgentStat {
		out := make([]AgentStat, 0, len(src))
		for _, a := range src {
			out = append(out, *a)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Count == out[j].Count {
				return out[i].Label < out[j].Label
			}
			return out[i].Count > out[j].Count
		})
		if len(out) > q.Limit {
			out = out[:q.Limit]
		}
		return out
	}

	res.BlockedIPs = blockedIPs
	res.AllowedIPs = allowedIPs
	res.Agents = buildAgentList(agents)
	res.Bots = buildAgentList(bots)
	return res
}

func pruneTopIPs(blocked map[string]*ipCounter, allowed map[string]int64, lastSeen map[string]time.Time) {
	pruneBlocked(blocked, topMaxIPs)
	pruneAllowed(allowed, topMaxIPs)
	for ip := range lastSeen {
		if _, ok := blocked[ip]; ok {
			continue
		}
		if _, ok := allowed[ip]; ok {
			continue
		}
		delete(lastSeen, ip)
	}
}

func pruneBlocked(m map[string]*ipCounter, max int) {
	if len(m) <= max {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]].count == m[keys[j]].count {
			return keys[i] < keys[j]
		}
		return m[keys[i]].count > m[keys[j]].count
	})
	for _, k := range keys[max:] {
		delete(m, k)
	}
}

func pruneAllowed(m map[string]int64, max int) {
	if len(m) <= max {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] == m[keys[j]] {
			return keys[i] < keys[j]
		}
		return m[keys[i]] > m[keys[j]]
	})
	for _, k := range keys[max:] {
		delete(m, k)
	}
}

func pruneAgentStats(m map[string]*AgentStat, max int) {
	if len(m) <= max {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]].Count == m[keys[j]].Count {
			return keys[i] < keys[j]
		}
		return m[keys[i]].Count > m[keys[j]].Count
	})
	for _, k := range keys[max:] {
		delete(m, k)
	}
}

// topCountry returns the most frequent country code for an IP; ties are
// broken alphabetically so the output is stable.
func topCountry(counts map[string]int64) string {
	var best string
	var max int64
	for cc, n := range counts {
		if n > max || (n == max && (best == "" || cc < best)) {
			best, max = cc, n
		}
	}
	return best
}

func topDomainAllowed(domains map[string]bool, e Entry) bool {
	if domains == nil {
		return true
	}
	if domains[strings.ToLower(e.Domain)] {
		return true
	}
	return domains[normalizeHost(e.Host)]
}

func cachedAgentInfo(ua string, cache map[string]bot.AgentInfo) bot.AgentInfo {
	if v, ok := cache[ua]; ok {
		return v
	}
	info := bot.Classify(ua)
	cache[ua] = info
	return info
}

func topCacheKey(q TopQuery) string {
	domains := make([]string, 0, len(q.Domains))
	for d := range q.Domains {
		domains = append(domains, d)
	}
	sort.Strings(domains)
	return fmt.Sprintf("%d|%s|%s|%s|%d",
		q.Since.Unix()/60,
		strings.Join(domains, ","),
		strings.ToLower(strings.TrimSpace(q.IPFilter)),
		strings.ToLower(strings.TrimSpace(q.AgentFilter)),
		q.Limit,
	)
}
