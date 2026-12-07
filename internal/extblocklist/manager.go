package extblocklist

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/netguard"
	"github.com/inboxes-cig/bastion/internal/version"
	"gorm.io/gorm"
)

const maxFeedBytes = 160 << 20

type Feed struct {
	Slug    string
	Name    string
	Matcher *Matcher
}

type Manager struct {
	db     *gorm.DB
	dir    string
	client *http.Client

	mu       sync.RWMutex
	matchers map[string]*Matcher
	feeds    []*Feed

	refreshMu  sync.Mutex
	refreshing map[string]bool

	// Leader runs a refresh only on the elected worker. Nil means always.
	Leader func(fn func())
}

func New(db *gorm.DB, dir string) *Manager {
	return &Manager{
		db:         db,
		dir:        dir,
		client:     &http.Client{Timeout: 180 * time.Second},
		matchers:   map[string]*Matcher{},
		refreshing: map[string]bool{},
	}
}

// SeedPresets inserts missing built-in feeds and refreshes their metadata
// without touching the operator-controlled enabled/interval values.
func SeedPresets(database *gorm.DB) error {
	for _, p := range Presets {
		var row db.ExternalBlocklist
		err := database.Where("slug = ?", p.Slug).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row = db.ExternalBlocklist{
				Slug:            p.Slug,
				Name:            p.Name,
				URL:             p.URL,
				LicenseNote:     p.LicenseNote,
				Warning:         p.Warning,
				Enabled:         false,
				IntervalSeconds: p.IntervalSeconds,
			}
			if err := database.Create(&row).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		updates := map[string]interface{}{
			"name":         p.Name,
			"url":          p.URL,
			"license_note": p.LicenseNote,
			"warning":      p.Warning,
		}
		if row.IntervalSeconds <= 0 {
			updates["interval_seconds"] = p.IntervalSeconds
		}
		if err := database.Model(&row).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) Load() error {
	return m.Reload()
}

// Reload rebuilds the active in-memory feed set from the database and snapshots.
func (m *Manager) Reload() error {
	var rows []db.ExternalBlocklist
	if err := m.db.Order("name").Find(&rows).Error; err != nil {
		return err
	}
	active := map[string]*Matcher{}
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		m.mu.RLock()
		matcher := m.matchers[row.Slug]
		m.mu.RUnlock()
		if matcher == nil {
			matcher, _ = loadSnapshot(m.snapshotPath(row.Slug))
		}
		if matcher != nil {
			active[row.Slug] = matcher
		}
	}
	feeds := make([]*Feed, 0, len(active))
	for _, row := range rows {
		if matcher := active[row.Slug]; matcher != nil {
			feeds = append(feeds, &Feed{Slug: row.Slug, Name: row.Name, Matcher: matcher})
		}
	}
	m.mu.Lock()
	m.matchers = active
	m.feeds = feeds
	m.mu.Unlock()
	return nil
}

// Match returns the slug of the first enabled feed containing ip.
func (m *Manager) Match(ip string) (string, bool) {
	if m == nil {
		return "", false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return "", false
	}
	m.mu.RLock()
	feeds := m.feeds
	m.mu.RUnlock()
	for _, f := range feeds {
		if f.Matcher.Match(addr) {
			return f.Slug, true
		}
	}
	return "", false
}

// SetEnabled updates the DB flag, refreshes/removes the matcher and triggers a
// first download when enabling a feed without a usable snapshot.
func (m *Manager) SetEnabled(slug string, enabled bool) error {
	if err := m.db.Model(&db.ExternalBlocklist{}).Where("slug = ?", slug).Update("enabled", enabled).Error; err != nil {
		return err
	}
	if err := m.Reload(); err != nil {
		return err
	}
	if enabled {
		m.RefreshAsync(slug)
	}
	return nil
}

func (m *Manager) RefreshAsync(slug string) {
	if slug == "" {
		return
	}
	m.refreshMu.Lock()
	if m.refreshing[slug] {
		m.refreshMu.Unlock()
		return
	}
	m.refreshing[slug] = true
	m.refreshMu.Unlock()

	go func() {
		defer func() {
			m.refreshMu.Lock()
			delete(m.refreshing, slug)
			m.refreshMu.Unlock()
		}()
		run := func() {
			if err := m.Refresh(slug); err != nil {
				log.Printf("external blocklist %s: %v", slug, err)
			}
		}
		if m.Leader != nil {
			m.Leader(run)
			return
		}
		run()
	}()
}

func (m *Manager) Refresh(slug string) error {
	var row db.ExternalBlocklist
	if err := m.db.Where("slug = ?", slug).First(&row).Error; err != nil {
		return err
	}
	now := time.Now()
	matcher, err := m.fetch(row.URL)
	if err != nil {
		m.db.Model(&db.ExternalBlocklist{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
			"last_sync_at": now,
			"last_error":   err.Error(),
		})
		return err
	}
	if err := saveSnapshot(m.snapshotPath(row.Slug), matcher); err != nil {
		m.db.Model(&db.ExternalBlocklist{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
			"last_sync_at": now,
			"last_error":   "snapshot: " + err.Error(),
		})
		return err
	}
	m.mu.Lock()
	m.matchers[row.Slug] = matcher
	m.mu.Unlock()
	if err := m.db.Model(&db.ExternalBlocklist{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
		"last_sync_at":    now,
		"last_success_at": now,
		"entry_count":     matcher.Count(),
		"last_error":      "",
	}).Error; err != nil {
		return err
	}
	return m.Reload()
}

func (m *Manager) fetch(url string) (*Matcher, error) {
	// Feed URLs are presets today, but defend against future custom URLs
	// pointing at private or local targets (SSRF).
	if err := netguard.CheckLive(url, false, nil); err != nil {
		return nil, fmt.Errorf("blocklist URL rejected: %w", err)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bastion/"+version.Version+" external-blocklist")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFeedBytes {
		return nil, fmt.Errorf("feed exceeds %d MB", maxFeedBytes>>20)
	}
	return ParseLines(bytes.NewReader(data))
}

// Run refreshes due feeds periodically. It also performs an initial due check.
func (m *Manager) Run(interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	m.refreshDue()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		m.refreshDue()
	}
}

func (m *Manager) refreshDue() {
	var rows []db.ExternalBlocklist
	if err := m.db.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return
	}
	now := time.Now()
	for _, row := range rows {
		seconds := row.IntervalSeconds
		if seconds <= 0 {
			seconds = 3600
		}
		if row.LastSyncAt != nil && now.Sub(*row.LastSyncAt) < time.Duration(seconds)*time.Second {
			continue
		}
		m.RefreshAsync(row.Slug)
	}
}

func (m *Manager) snapshotPath(slug string) string {
	return filepath.Join(m.dir, slug+".bin")
}

func saveSnapshot(path string, matcher *Matcher) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	b, err := matcher.MarshalBinary()
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadSnapshot(path string) (*Matcher, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return UnmarshalMatcher(b)
}
