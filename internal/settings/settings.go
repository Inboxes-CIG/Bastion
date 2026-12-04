package settings

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Notifications is the global SMTP configuration plus defaults for
// certificates that have no tenant.
type Notifications struct {
	Enabled            bool     `json:"enabled"`
	Host               string   `json:"host"`
	Port               int      `json:"port"`
	TLS                string   `json:"tls"` // none | starttls | tls
	Username           string   `json:"username"`
	Password           string   `json:"password,omitempty"`
	From               string   `json:"from"`
	FallbackRecipients []string `json:"fallback_recipients"`
	DefaultDaysBefore  int      `json:"default_days_before"`
	IncludeSelfSigned  bool     `json:"include_self_signed"`
}

func (n *Notifications) normalize() {
	n.Host = strings.TrimSpace(n.Host)
	n.Username = strings.TrimSpace(n.Username)
	n.From = strings.TrimSpace(n.From)
	n.TLS = strings.ToLower(strings.TrimSpace(n.TLS))
	if n.TLS == "" {
		switch n.Port {
		case 465:
			n.TLS = "tls"
		case 25:
			n.TLS = "none"
		default:
			n.TLS = "starttls"
		}
	}
	switch n.TLS {
	case "none", "starttls", "tls":
	default:
		n.TLS = "starttls"
	}
	if n.Port <= 0 || n.Port > 65535 {
		switch n.TLS {
		case "tls":
			n.Port = 465
		case "none":
			n.Port = 25
		default:
			n.Port = 587
		}
	}
	if n.DefaultDaysBefore < 10 || n.DefaultDaysBefore > 40 {
		n.DefaultDaysBefore = 30
	}
}

var defaultBadStatuses = []int{400, 401, 403, 404, 405, 406, 408, 409, 410, 422}

// BadBehavior controls the response-status based auto-ban detector.
type BadBehavior struct {
	Enabled       bool   `json:"enabled"`
	Statuses      []int  `json:"statuses"`
	Threshold     int    `json:"threshold"`
	WindowSeconds int    `json:"window_seconds"`
	FirstBan      string `json:"first_ban"`
	SecondBan     string `json:"second_ban"`
}

func (b *BadBehavior) normalize() {
	seen := map[int]bool{}
	out := make([]int, 0, len(b.Statuses))
	for _, s := range b.Statuses {
		if s < 400 || s > 499 || s == 429 || s == 444 || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		out = append([]int(nil), defaultBadStatuses...)
	}
	sort.Ints(out)
	b.Statuses = out
	if b.Threshold <= 0 {
		b.Threshold = 50
	}
	if b.WindowSeconds <= 0 {
		b.WindowSeconds = 600
	}
	if d, err := time.ParseDuration(strings.TrimSpace(b.FirstBan)); err != nil || d <= 0 {
		b.FirstBan = "10m"
	}
	if d, err := time.ParseDuration(strings.TrimSpace(b.SecondBan)); err != nil || d <= 0 {
		b.SecondBan = "24h"
	}
}

type Security struct {
	BadBehavior BadBehavior `json:"bad_behavior"`
}

type Config struct {
	Notifications Notifications `json:"notifications"`
	Security      Security      `json:"security"`
}

type Store struct {
	mu             sync.RWMutex
	cfg            Config
	path           string
	hasBadBehavior bool
}

func New(path string) *Store {
	s := &Store{path: path}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var c Config
			if err := json.Unmarshal(b, &c); err == nil {
				s.cfg = c
			} else {
				log.Printf("settings: parse %s: %v", path, err)
			}
		}
	}
	bb := s.cfg.Security.BadBehavior
	s.hasBadBehavior = bb.Enabled || len(bb.Statuses) > 0 || bb.Threshold > 0 ||
		bb.WindowSeconds > 0 || bb.FirstBan != "" || bb.SecondBan != ""
	s.cfg.Notifications.normalize()
	s.cfg.Security.BadBehavior.normalize()
	return s
}

// EnsureBadBehavior installs defaults when no bad-behavior settings have been
// persisted yet. It is used to migrate the old config.yaml values once.
func (s *Store) EnsureBadBehavior(def BadBehavior) error {
	s.mu.Lock()
	changed := !s.hasBadBehavior
	if changed {
		def.normalize()
		s.cfg.Security.BadBehavior = def
		s.hasBadBehavior = true
	}
	s.mu.Unlock()
	if changed {
		return s.persist()
	}
	return nil
}

func copyStrings(in []string) []string {
	if in == nil {
		return nil
	}
	return append([]string(nil), in...)
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.cfg
	c.Notifications.FallbackRecipients = copyStrings(s.cfg.Notifications.FallbackRecipients)
	c.Security.BadBehavior.Statuses = append([]int(nil), s.cfg.Security.BadBehavior.Statuses...)
	return c
}

func (s *Store) UpdateNotifications(n Notifications) error {
	n.normalize()
	s.mu.Lock()
	s.cfg.Notifications = n
	s.mu.Unlock()
	return s.persist()
}

func (s *Store) UpdateBadBehavior(b BadBehavior) error {
	b.normalize()
	s.mu.Lock()
	s.cfg.Security.BadBehavior = b
	s.hasBadBehavior = true
	s.mu.Unlock()
	return s.persist()
}

func (s *Store) persist() error {
	s.mu.RLock()
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.path)
}
