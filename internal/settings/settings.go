package settings

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

type Config struct {
	Notifications Notifications `json:"notifications"`
}

type Store struct {
	mu   sync.RWMutex
	cfg  Config
	path string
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
	s.cfg.Notifications.normalize()
	return s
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
	return c
}

func (s *Store) UpdateNotifications(n Notifications) error {
	n.normalize()
	s.mu.Lock()
	s.cfg.Notifications = n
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
