package accesslog

import (
	"fmt"
	"testing"
	"time"
)

func TestTopStatsSince(t *testing.T) {
	l := NewWithPersistence(t.TempDir(), "", 100, 30)
	now := time.Now()
	countries := map[string]string{"10.0.0.3": "RU"}
	add := func(ip, domain, reason, ua string, blocked bool) {
		l.Record(Entry{
			Time: now, ClientIP: ip, Domain: domain, Host: domain,
			Status: 200, Blocked: blocked, BlockReason: reason, Country: countries[ip], UserAgent: ua,
		})
	}
	uaGPT := "Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)"
	uaChrome := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/157.0.0.0 Safari/537.36"
	add("10.0.0.1", "app.test", "waf_lfi", uaChrome, true)
	add("10.0.0.1", "app.test", "waf_lfi", uaChrome, true)
	add("10.0.0.1", "app.test", "bot_block", uaGPT, true)
	add("10.0.0.2", "app.test", "", uaChrome, false)
	add("10.0.0.2", "app.test", "", uaGPT, false)
	add("10.0.0.3", "app.test", "geoip", uaChrome, true)
	add("10.0.0.4", "other.test", "crowdsec", uaChrome, true)
	l.Close()

	res := l.TopStatsSince(TopQuery{Since: now.Add(-time.Hour), Domains: map[string]bool{"app.test": true}, Limit: 10})
	if res.Total != 6 || res.Blocked != 4 || res.Allowed != 2 {
		t.Fatalf("totals: %+v", res)
	}
	if len(res.BlockedIPs) != 2 || res.BlockedIPs[0].IP != "10.0.0.1" || res.BlockedIPs[0].Count != 3 {
		t.Fatalf("blocked ips: %+v", res.BlockedIPs)
	}
	if res.BlockedIPs[0].Reasons["waf_lfi"] != 2 || res.BlockedIPs[0].Reasons["bot_block"] != 1 {
		t.Fatalf("reasons: %+v", res.BlockedIPs[0].Reasons)
	}
	if res.BlockedIPs[1].Country != "RU" || res.BlockedIPs[1].Reasons["geoip (RU)"] != 1 {
		t.Fatalf("blocked country: %+v", res.BlockedIPs[1])
	}
	if len(res.AllowedIPs) != 1 || res.AllowedIPs[0].IP != "10.0.0.2" || res.AllowedIPs[0].Count != 2 {
		t.Fatalf("allowed ips: %+v", res.AllowedIPs)
	}
	agents := map[string]int64{}
	for _, a := range res.Agents {
		agents[a.Label] = a.Count
	}
	if agents["Chrome 157 · Windows"] != 4 {
		t.Fatalf("agents: %+v", agents)
	}
	bots := map[string]int64{}
	for _, b := range res.Bots {
		bots[b.Label] = b.Count
	}
	if bots["GPTBot (OpenAI)"] != 2 {
		t.Fatalf("bots: %+v", bots)
	}

	res = l.TopStatsSince(TopQuery{Since: now.Add(-time.Hour), Domains: map[string]bool{"app.test": true}, IPFilter: "10.0.0.1", Limit: 10})
	if len(res.BlockedIPs) != 1 || len(res.AllowedIPs) != 0 {
		t.Fatalf("ip filter: %+v", res)
	}

	res = l.TopStatsSince(TopQuery{Since: now.Add(-time.Hour), Domains: map[string]bool{"app.test": true}, AgentFilter: "gptbot", Limit: 10})
	if len(res.Bots) != 1 || res.Bots[0].Label != "GPTBot (OpenAI)" || res.Bots[0].Count != 2 {
		t.Fatalf("agent filter: %+v", res.Bots)
	}
	if len(res.Agents) != 0 {
		t.Fatalf("agent filter leaked agents: %+v", res.Agents)
	}

	res = l.TopStatsSince(TopQuery{Since: now.Add(-time.Hour), Domains: map[string]bool{"app.test": true}, Limit: 1})
	if len(res.BlockedIPs) != 1 || len(res.AllowedIPs) != 1 || len(res.Agents) != 1 || len(res.Bots) != 1 {
		t.Fatalf("limit: %+v", res)
	}
}

func TestPruneTopIPsKeepsHeaviest(t *testing.T) {
	blocked := map[string]*ipCounter{}
	allowed := map[string]int64{}
	lastSeen := map[string]time.Time{}
	now := time.Now()
	ipFor := func(i int) string {
		return fmt.Sprintf("10.%d.%d.%d", (i>>16)&255, (i>>8)&255, i&255)
	}
	total := 2*topMaxIPs + 100
	for i := 0; i < total; i++ {
		ip := ipFor(i)
		blocked[ip] = &ipCounter{count: int64(i), reasons: map[string]int64{}}
		lastSeen[ip] = now
	}
	allowed["192.0.2.1"] = 1
	lastSeen["192.0.2.1"] = now

	pruneTopIPs(blocked, allowed, lastSeen)
	if len(blocked) != topMaxIPs {
		t.Fatalf("blocked entries = %d, want %d", len(blocked), topMaxIPs)
	}
	if _, ok := blocked[ipFor(total-1)]; !ok {
		t.Fatalf("heaviest IP was pruned")
	}
	if _, ok := allowed["192.0.2.1"]; !ok {
		t.Fatalf("allowed IP was pruned")
	}
	if len(lastSeen) != topMaxIPs+1 {
		t.Fatalf("lastSeen entries = %d, want %d", len(lastSeen), topMaxIPs+1)
	}
}
