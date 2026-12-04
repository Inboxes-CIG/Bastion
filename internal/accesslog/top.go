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

type IPStat struct {
	IP       string           `json:"ip"`
	Count    int64            `json:"count"`
	Reasons  map[string]int64 `json:"reasons,omitempty"`
	LastSeen time.Time        `json:"last_seen"`
}

type AgentStat struct {
	Label    string `json:"label"`
	BotID    string `json:"bot_id,omitempty"`
	Category string `json:"category,omitempty"`
	Count    int64  `json:"count"`
}

type TopStats struct {
	Since      time.Time   `json:"since"`
	Total      int64       `json:"total"`
	Blocked    int64       `json:"blocked"`
	Allowed    int64       `json:"allowed"`
	BlockedIPs []IPStat    `json:"blocked_ips"`
	AllowedIPs []IPStat    `json:"allowed_ips"`
	Agents     []AgentStat `json:"agents"`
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
	count   int64
	reasons map[string]int64
	last    time.Time
}

type agentInfo struct {
	label    string
	botID    string
	category string
}

// TopStatsSince aggregates the most frequent IPs and agents for the requested
// time range, optionally limited to tenant/site domains and IP/agent filters.
// Results are cached for 30 seconds.
func (l *Logger) TopStatsSince(q TopQuery) TopStats {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 10
	}
	key := topCacheKey(q)
	l.topMu.Lock()
	if l.topCache != nil {
		if e, ok := l.topCache[key]; ok && time.Since(e.at) < 30*time.Second {
			st := e.stats
			l.topMu.Unlock()
			return st
		}
	}
	l.topMu.Unlock()

	l.mu.Lock()
	dir := l.dir
	l.mu.Unlock()

	res := TopStats{Since: q.Since, BlockedIPs: []IPStat{}, AllowedIPs: []IPStat{}, Agents: []AgentStat{}}
	if dir == "" {
		return res
	}

	blocked := map[string]*ipCounter{}
	allowed := map[string]int64{}
	lastSeen := map[string]time.Time{}
	agents := map[string]*AgentStat{}
	uaCache := map[string]agentInfo{}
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
					reason := e.BlockReason
					if reason == "" {
						reason = "unknown"
					}
					c.reasons[reason]++
				} else {
					allowed[e.ClientIP]++
				}
				if e.Time.After(lastSeen[e.ClientIP]) {
					lastSeen[e.ClientIP] = e.Time
				}
			}

			ai := cachedAgentLabel(e.UserAgent, uaCache)
			label := ai.label
			if agentFilter == "" || strings.Contains(strings.ToLower(label+" "+e.UserAgent), agentFilter) {
				a := agents[label]
				if a == nil {
					a = &AgentStat{Label: label, BotID: ai.botID, Category: ai.category}
					agents[label] = a
				}
				a.Count++
			}
		}
		_ = fh.Close()
	}

	blockedIPs := make([]IPStat, 0, len(blocked))
	for ip, c := range blocked {
		blockedIPs = append(blockedIPs, IPStat{IP: ip, Count: c.count, Reasons: c.reasons, LastSeen: lastSeen[ip]})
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

	agentList := make([]AgentStat, 0, len(agents))
	for _, a := range agents {
		agentList = append(agentList, *a)
	}
	sort.Slice(agentList, func(i, j int) bool {
		if agentList[i].Count == agentList[j].Count {
			return agentList[i].Label < agentList[j].Label
		}
		return agentList[i].Count > agentList[j].Count
	})
	if len(agentList) > q.Limit {
		agentList = agentList[:q.Limit]
	}

	res.BlockedIPs = blockedIPs
	res.AllowedIPs = allowedIPs
	res.Agents = agentList

	l.topMu.Lock()
	if l.topCache == nil || len(l.topCache) > 500 {
		l.topCache = map[string]topCacheEntry{}
	}
	l.topCache[key] = topCacheEntry{at: time.Now(), stats: res}
	l.topMu.Unlock()
	return res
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

func cachedAgentLabel(ua string, cache map[string]agentInfo) agentInfo {
	if v, ok := cache[ua]; ok {
		return v
	}
	info := agentInfo{label: "(unbekannt)"}
	if b := bot.Detect(ua); b != nil {
		info = agentInfo{label: b.Name, botID: b.ID, category: b.Category}
	} else if strings.TrimSpace(ua) != "" {
		label := strings.TrimSpace(ua)
		if len(label) > 120 {
			label = label[:120] + "…"
		}
		info.label = label
	}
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
