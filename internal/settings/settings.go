package settings

import (
	"encoding/json"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

const (
	keyNotifications = "notifications"
	keySecurity      = "security"
	keyBackup        = "backup"
)

const (
	DefaultRequestBodyLimitKB = 128
	MaxRequestBodyLimitKB     = 1048576 // 1 GiB, matches Coraza's hard limit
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
	WAF         WAFConfig   `json:"waf"`
}

// WAFConfig selects the active WAF engine and Coraza/CRS options.
type WAFConfig struct {
	Engine             string `json:"engine"` // regex | coraza
	ParanoiaLevel      int    `json:"paranoia_level"`
	AnomalyThreshold   int    `json:"anomaly_threshold"`
	RequestBodyLimitKB int    `json:"request_body_limit_kb"`
	DisabledRuleIDs    string `json:"disabled_rule_ids,omitempty"`
	CustomRules        string `json:"custom_rules,omitempty"`
	AuditEnabled       *bool  `json:"audit_enabled,omitempty"`
	AuditRetentionDays int    `json:"audit_retention_days"`
}

func (w *WAFConfig) normalize() {
	w.Engine = strings.ToLower(strings.TrimSpace(w.Engine))
	if w.Engine != "coraza" && w.Engine != "regex" {
		w.Engine = "regex"
	}
	if w.ParanoiaLevel < 1 || w.ParanoiaLevel > 4 {
		w.ParanoiaLevel = 1
	}
	if w.AnomalyThreshold < 1 || w.AnomalyThreshold > 100 {
		w.AnomalyThreshold = 5
	}
	if w.RequestBodyLimitKB < 1 || w.RequestBodyLimitKB > MaxRequestBodyLimitKB {
		w.RequestBodyLimitKB = DefaultRequestBodyLimitKB
	}
	w.DisabledRuleIDs = strings.TrimSpace(w.DisabledRuleIDs)
	w.CustomRules = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(w.CustomRules, "\r\n", "\n"), "\r", "\n"))
	if w.AuditEnabled == nil {
		v := true
		w.AuditEnabled = &v
	}
	if w.AuditRetentionDays < 1 || w.AuditRetentionDays > 365 {
		w.AuditRetentionDays = 30
	}
}

// AuditLogEnabled reports whether Coraza audit entries should be stored.
func (w WAFConfig) AuditLogEnabled() bool {
	return w.AuditEnabled == nil || *w.AuditEnabled
}

// Backup controls the daily backup job that the installer schedules on the
// master. Time is local server time in 24h "HH:MM" format.
type Backup struct {
	Enabled  bool   `json:"enabled"`
	Time     string `json:"time"`
	KeepDays int    `json:"keep_days"`
}

func (b *Backup) normalize() {
	if _, _, ok := ParseClock(b.Time); !ok {
		b.Time = "03:00"
	}
	b.Time = formatClock(b.Time)
	if b.KeepDays <= 0 {
		b.KeepDays = 14
	}
	if b.KeepDays > 365 {
		b.KeepDays = 365
	}
}

// ParseClock parses an "HH:MM" string and reports whether it is valid.
func ParseClock(s string) (hour, minute int, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func formatClock(s string) string {
	h, m, ok := ParseClock(s)
	if !ok {
		return "03:00"
	}
	return twoDigits(h) + ":" + twoDigits(m)
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

type Config struct {
	Notifications Notifications `json:"notifications"`
	Security      Security      `json:"security"`
	Backup        Backup        `json:"backup"`
}

// Store keeps the cluster-wide settings in the SystemSetting table so every
// worker sees the same values. It reads through to an in-memory cache.
type Store struct {
	mu             sync.RWMutex
	cfg            Config
	hasBadBehavior bool
	hasBackup      bool

	legacyPath string
	load       func(key string) (string, bool)
	save       func(key, value string) error
}

// New creates the store. A non-empty legacyPath points at the old
// /var/lib/bastion/settings.json, which is imported once and then deleted.
func New(d *gorm.DB, legacyPath string) *Store {
	var load func(string) (string, bool)
	var save func(string, string) error
	if d != nil {
		load = func(key string) (string, bool) {
			var row db.SystemSetting
			if err := d.First(&row, "key = ?", key).Error; err != nil {
				return "", false
			}
			return row.Value, true
		}
		save = func(key, value string) error {
			return d.Save(&db.SystemSetting{Key: key, Value: value}).Error
		}
	}
	return newStore(load, save, legacyPath)
}

func newStore(load func(string) (string, bool), save func(string, string) error, legacyPath string) *Store {
	s := &Store{load: load, save: save, legacyPath: legacyPath}
	s.reload()
	return s
}

func (s *Store) reload() {
	loadedNotifications := false
	loadedSecurity := false
	if s.load != nil {
		loadedNotifications = s.loadJSON(keyNotifications, &s.cfg.Notifications)
		loadedSecurity = s.loadJSON(keySecurity, &s.cfg.Security)
		if loadedSecurity {
			s.hasBadBehavior = true
		}
		s.hasBackup = s.loadJSON(keyBackup, &s.cfg.Backup)
	}
	if !loadedNotifications && !loadedSecurity {
		s.migrateLegacy()
	}
	s.cfg.Notifications.normalize()
	s.cfg.Security.BadBehavior.normalize()
	s.cfg.Security.WAF.normalize()
	s.cfg.Backup.normalize()
}

func (s *Store) loadJSON(key string, dst interface{}) bool {
	if s.load == nil {
		return false
	}
	raw, ok := s.load(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return false
	}
	if err := json.Unmarshal([]byte(raw), dst); err != nil {
		log.Printf("settings: parse %s: %v", key, err)
		return false
	}
	return true
}

// migrateLegacy imports the old file-based settings once. The file is removed
// only after all values have been written to the database.
func (s *Store) migrateLegacy() {
	if s.legacyPath == "" {
		return
	}
	b, err := os.ReadFile(s.legacyPath)
	if err != nil {
		return
	}
	var legacy Config
	if err := json.Unmarshal(b, &legacy); err != nil {
		log.Printf("settings: parse %s: %v", s.legacyPath, err)
		return
	}
	legacy.Notifications.normalize()
	legacy.Security.BadBehavior.normalize()
	legacy.Security.WAF.normalize()
	s.cfg.Notifications = legacy.Notifications
	s.cfg.Security = legacy.Security
	bb := legacy.Security.BadBehavior
	s.hasBadBehavior = bb.Enabled || len(bb.Statuses) > 0 || bb.Threshold > 0 ||
		bb.WindowSeconds > 0 || bb.FirstBan != "" || bb.SecondBan != ""

	if s.save != nil {
		if err := s.saveValue(keyNotifications, s.cfg.Notifications); err != nil {
			log.Printf("settings: migrate notifications: %v", err)
			return
		}
		if s.hasBadBehavior {
			if err := s.saveValue(keySecurity, s.cfg.Security); err != nil {
				log.Printf("settings: migrate security: %v", err)
				return
			}
		}
	}
	if err := os.Remove(s.legacyPath); err != nil && !os.IsNotExist(err) {
		log.Printf("settings: remove legacy %s: %v", s.legacyPath, err)
		return
	}
	log.Printf("settings: migrated %s into the database", s.legacyPath)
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
	if !changed {
		return nil
	}
	return s.persistKey(keySecurity)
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
	if s.cfg.Security.WAF.AuditEnabled != nil {
		v := *s.cfg.Security.WAF.AuditEnabled
		c.Security.WAF.AuditEnabled = &v
	}
	return c
}

// Refresh reloads the cached settings from the database. Every worker calls it
// periodically so changes made through another instance become visible.
func (s *Store) Refresh() {
	if s.load == nil {
		return
	}
	var n Notifications
	var sec Security
	var b Backup
	okN := s.loadJSON(keyNotifications, &n)
	okS := s.loadJSON(keySecurity, &sec)
	okB := s.loadJSON(keyBackup, &b)

	s.mu.Lock()
	defer s.mu.Unlock()
	if okN {
		s.cfg.Notifications = n
	}
	if okS {
		s.cfg.Security = sec
		s.hasBadBehavior = true
	}
	if okB {
		s.cfg.Backup = b
		s.hasBackup = true
	}
	s.cfg.Notifications.normalize()
	s.cfg.Security.BadBehavior.normalize()
	s.cfg.Security.WAF.normalize()
	s.cfg.Backup.normalize()
}

// EnsureBackup stores the default schedule when none has been saved yet.
func (s *Store) EnsureBackup(def Backup) error {
	s.mu.Lock()
	changed := !s.hasBackup
	if changed {
		def.normalize()
		s.cfg.Backup = def
		s.hasBackup = true
	}
	s.mu.Unlock()
	if !changed {
		return nil
	}
	return s.persistKey(keyBackup)
}

func (s *Store) UpdateNotifications(n Notifications) error {
	n.normalize()
	s.mu.Lock()
	s.cfg.Notifications = n
	s.mu.Unlock()
	return s.persistKey(keyNotifications)
}

func (s *Store) UpdateBadBehavior(b BadBehavior) error {
	b.normalize()
	s.mu.Lock()
	s.cfg.Security.BadBehavior = b
	s.hasBadBehavior = true
	s.mu.Unlock()
	return s.persistKey(keySecurity)
}

// UpdateWAF stores the global WAF/Coraza settings while preserving the
// unrelated security settings (Bad Behavior).
func (s *Store) UpdateWAF(w WAFConfig) error {
	w.normalize()
	s.mu.Lock()
	s.cfg.Security.WAF = w
	s.mu.Unlock()
	return s.persistKey(keySecurity)
}

func (s *Store) UpdateBackup(b Backup) error {
	b.normalize()
	s.mu.Lock()
	s.cfg.Backup = b
	s.hasBackup = true
	s.mu.Unlock()
	return s.persistKey(keyBackup)
}

func (s *Store) persistKey(key string) error {
	s.mu.RLock()
	var v interface{}
	switch key {
	case keyNotifications:
		v = s.cfg.Notifications
	case keySecurity:
		v = s.cfg.Security
	case keyBackup:
		v = s.cfg.Backup
	default:
		s.mu.RUnlock()
		return nil
	}
	s.mu.RUnlock()
	if s.save == nil {
		return nil
	}
	return s.saveValue(key, v)
}

func (s *Store) saveValue(key string, v interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if s.save == nil {
		return nil
	}
	return s.save(key, string(b))
}
