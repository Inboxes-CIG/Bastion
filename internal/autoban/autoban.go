package autoban

import (
	"sync"
	"time"
)

// DefaultStatuses are the client-error responses that count as bad behavior.
var DefaultStatuses = []int{400, 401, 403, 404, 405, 406, 408, 409, 410, 422}

// Config controls the bad-behavior detector.
type Config struct {
	Enabled       bool
	Statuses      []int
	Threshold     int
	WindowSeconds int
}

// Detector counts tracked responses per client IP inside a fixed window and
// calls OnBan once when the threshold is reached. It is safe for concurrent
// use and supports live configuration updates.
type Detector struct {
	cfg   Config
	onBan func(ip string)

	mu          sync.Mutex
	counts      map[string]*counter
	banned      map[string]time.Time
	lastCleanup time.Time
}

type counter struct {
	count int
	first time.Time
}

func normalizeConfig(cfg Config) Config {
	if cfg.Threshold <= 0 {
		cfg.Threshold = 50
	}
	if cfg.WindowSeconds <= 0 {
		cfg.WindowSeconds = 600
	}
	if len(cfg.Statuses) == 0 {
		cfg.Statuses = append([]int(nil), DefaultStatuses...)
	}
	return cfg
}

func New(cfg Config, onBan func(ip string)) *Detector {
	return &Detector{
		cfg:         normalizeConfig(cfg),
		onBan:       onBan,
		counts:      map[string]*counter{},
		banned:      map[string]time.Time{},
		lastCleanup: time.Now(),
	}
}

// UpdateConfig applies new settings without discarding in-flight counters or
// active bans.
func (d *Detector) UpdateConfig(cfg Config) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.cfg = normalizeConfig(cfg)
	d.mu.Unlock()
}

func (d *Detector) Config() Config {
	if d == nil {
		return Config{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.cfg
	c.Statuses = append([]int(nil), d.cfg.Statuses...)
	return c
}

// Observe records one response. Admin requests, allow-listed clients and
// statuses that are not configured are ignored. 429 and our own silent 444
// blocks never count.
func (d *Detector) Observe(ip string, status int, admin, allowed bool) {
	if d == nil || ip == "" || admin || allowed {
		return
	}
	now := time.Now()

	d.mu.Lock()
	if !d.cfg.Enabled || !statusTracked(d.cfg.Statuses, status) {
		d.mu.Unlock()
		return
	}
	window := time.Duration(d.cfg.WindowSeconds) * time.Second
	if _, ok := d.banned[ip]; ok {
		d.mu.Unlock()
		return
	}
	c := d.counts[ip]
	if c == nil || now.Sub(c.first) > window {
		c = &counter{first: now}
		d.counts[ip] = c
	}
	c.count++
	reached := c.count >= d.cfg.Threshold
	if reached {
		d.banned[ip] = now
		delete(d.counts, ip)
	}
	if now.Sub(d.lastCleanup) > window {
		d.cleanupLocked(now, window)
	}
	d.mu.Unlock()

	if reached && d.onBan != nil {
		go d.onBan(ip)
	}
}

func statusTracked(statuses []int, status int) bool {
	if status == 429 || status == 444 || status < 400 || status > 499 {
		return false
	}
	for _, s := range statuses {
		if s == status {
			return true
		}
	}
	return false
}

// Forget clears the suppression and counter for an IP. main.go calls it when
// a timed auto-ban expires so the next occurrence escalates to the next tier
// instead of being silently dropped.
func (d *Detector) Forget(ip string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.banned, ip)
	delete(d.counts, ip)
}

// cleanupLocked drops expired counters and forgets bans after 24h so the map
// does not grow without bound. The blocklist entry itself remains until an
// administrator removes it or its expiry passes.
func (d *Detector) cleanupLocked(now time.Time, window time.Duration) {
	for ip, c := range d.counts {
		if now.Sub(c.first) > window {
			delete(d.counts, ip)
		}
	}
	for ip, at := range d.banned {
		if now.Sub(at) > 24*time.Hour {
			delete(d.banned, ip)
		}
	}
	d.lastCleanup = now
}
