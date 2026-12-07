// Package worker registers a Bastion instance in the shared database and
// coordinates background jobs between instances through short-lived locks.
package worker

import (
	"context"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

const (
	HeartbeatInterval = 30 * time.Second
	// A worker without a heartbeat for this long is shown as offline. Its
	// locks expire on their own and are taken over by another worker.
	DeadAfter = 2 * time.Minute
)

type Registry struct {
	DB       *gorm.DB
	ID       uuid.UUID
	Name     string
	Hostname string
	IP       string

	mu sync.RWMutex
}

// New resolves the worker identity from the configured name or the hostname.
func New(d *gorm.DB, name string) *Registry {
	host, _ := os.Hostname()
	host = strings.TrimSpace(host)
	if host == "" {
		host = "localhost"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = host
	}
	r := &Registry{DB: d, Name: name, Hostname: host, IP: localIP()}
	return r
}

// Register creates or refreshes this worker's row and records the first
// heartbeat.
func (r *Registry) Register() error {
	var w db.Worker
	err := r.DB.Where("name = ?", r.Name).First(&w).Error
	if err == gorm.ErrRecordNotFound {
		w = db.Worker{Name: r.Name, Hostname: r.Hostname, IP: r.IP, LastHeartbeat: time.Now()}
		if cerr := r.DB.Create(&w).Error; cerr != nil {
			// Another instance may have created the same name concurrently.
			if err2 := r.DB.Where("name = ?", r.Name).First(&w).Error; err2 != nil {
				return cerr
			}
		}
	} else if err != nil {
		return err
	}
	r.mu.Lock()
	r.ID = w.ID
	r.mu.Unlock()
	return r.heartbeat()
}

func (r *Registry) heartbeat() error {
	r.mu.RLock()
	id := r.ID
	r.mu.RUnlock()
	if id == uuid.Nil {
		return nil
	}
	return r.DB.Model(&db.Worker{}).Where("id = ?", id).Updates(map[string]interface{}{
		"hostname":       r.Hostname,
		"ip":             r.IP,
		"last_heartbeat": time.Now(),
	}).Error
}

// Run sends a heartbeat every 30 seconds until ctx is cancelled.
func (r *Registry) Run(ctx context.Context) {
	ticker := time.NewTicker(HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.heartbeat(); err != nil {
				log.Printf("worker: heartbeat: %v", err)
			}
		}
	}
}

// WorkerID returns the registered database ID (zero before Register).
func (r *Registry) WorkerID() uuid.UUID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.ID
}

// TryLock acquires a named lock for ttl. An expired lock or a lock already
// owned by this worker is taken over.
func (r *Registry) TryLock(name string, ttl time.Duration) (bool, error) {
	r.mu.RLock()
	id := r.ID
	r.mu.RUnlock()
	if id == uuid.Nil {
		return false, nil
	}
	if ttl <= 0 {
		ttl = time.Minute
	}
	now := time.Now()
	expires := now.Add(ttl)
	res := r.DB.Exec(`INSERT INTO worker_locks (name, worker_id, expires_at, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (name) DO UPDATE SET
  worker_id = EXCLUDED.worker_id,
  expires_at = EXCLUDED.expires_at,
  updated_at = EXCLUDED.updated_at
WHERE worker_locks.worker_id = EXCLUDED.worker_id OR worker_locks.expires_at < ?`,
		name, id, expires, now, now)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// RenewLock extends a lock this worker already owns.
func (r *Registry) RenewLock(name string, ttl time.Duration) error {
	r.mu.RLock()
	id := r.ID
	r.mu.RUnlock()
	if id == uuid.Nil {
		return nil
	}
	if ttl <= 0 {
		ttl = time.Minute
	}
	return r.DB.Model(&db.WorkerLock{}).
		Where("name = ? AND worker_id = ?", name, id).
		Updates(map[string]interface{}{"expires_at": time.Now().Add(ttl)}).Error
}

// Unlock releases a lock owned by this worker.
func (r *Registry) Unlock(name string) {
	r.DB.Where("name = ? AND worker_id = ?", name, r.WorkerID()).Delete(&db.WorkerLock{})
}

// LockLeaders maps a lock name to its holder (for monitoring).
func LockLeaders(d *gorm.DB) (map[string]uuid.UUID, error) {
	var locks []db.WorkerLock
	if err := d.Find(&locks).Error; err != nil {
		return nil, err
	}
	out := make(map[string]uuid.UUID, len(locks))
	for _, l := range locks {
		out[l.Name] = l.WorkerID
	}
	return out, nil
}

// WithLock runs fn only if this worker can acquire the named lock. The lock is
// renewed while fn runs and released afterwards.
func (r *Registry) WithLock(name string, ttl time.Duration, fn func()) bool {
	if r.WorkerID() == uuid.Nil {
		// Registration failed: keep the single-instance behaviour rather than
		// silently disabling background jobs.
		fn()
		return true
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	ok, err := r.TryLock(name, ttl)
	if err != nil {
		log.Printf("worker: lock %s: %v", name, err)
		return false
	}
	if !ok {
		return false
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		interval := ttl / 3
		if interval < 5*time.Second {
			interval = 5 * time.Second
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if err := r.RenewLock(name, ttl); err != nil {
					log.Printf("worker: renew lock %s: %v", name, err)
				}
			}
		}
	}()
	defer func() {
		close(stop)
		wg.Wait()
		r.Unlock(name)
	}()
	fn()
	return true
}

func localIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}
