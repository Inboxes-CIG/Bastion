package cert

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	acmeLockTTL   = 10 * time.Minute
	acmeLockRenew = acmeLockTTL / 3
)

// DBStorage implements certmagic.Storage on top of PostgreSQL. Every worker
// uses the same storage, so the ACME account, HTTP-01 challenge tokens and
// distributed locks are shared: any worker can answer a challenge initiated by
// another one, and only one worker obtains/renews a certificate at a time.
type DBStorage struct {
	DB    *gorm.DB
	owner string

	mu       sync.Mutex
	renewers map[string]chan struct{}
}

func NewDBStorage(d *gorm.DB) *DBStorage {
	return &DBStorage{
		DB:       d,
		owner:    uuid.NewString(),
		renewers: map[string]chan struct{}{},
	}
}

func (s *DBStorage) Store(ctx context.Context, key string, value []byte) error {
	obj := db.ACMEObject{Key: key, Value: value}
	return s.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"value":      value,
			"updated_at": time.Now(),
		}),
	}).Create(&obj).Error
}

func (s *DBStorage) Load(ctx context.Context, key string) ([]byte, error) {
	var obj db.ACMEObject
	if err := s.DB.WithContext(ctx).First(&obj, "key = ?", key).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fs.ErrNotExist
		}
		return nil, err
	}
	return obj.Value, nil
}

func (s *DBStorage) Delete(ctx context.Context, key string) error {
	return s.DB.WithContext(ctx).
		Where("key = ? OR key LIKE ? ESCAPE '\\'", key, escapeLike(key)+"/%").
		Delete(&db.ACMEObject{}).Error
}

func (s *DBStorage) Exists(ctx context.Context, key string) bool {
	var count int64
	err := s.DB.WithContext(ctx).Model(&db.ACMEObject{}).
		Where("key = ? OR key LIKE ? ESCAPE '\\'", key, escapeLike(key)+"/%").
		Count(&count).Error
	return err == nil && count > 0
}

// List mirrors certmagic.FileStorage: recursive lists every stored key;
// non-recursive returns only the immediate children (files and directories).
func (s *DBStorage) List(ctx context.Context, prefix string, recursive bool) ([]string, error) {
	var keys []string
	err := s.DB.WithContext(ctx).Model(&db.ACMEObject{}).
		Where("key LIKE ? ESCAPE '\\'", escapeLike(prefix)+"/%").
		Pluck("key", &keys).Error
	if err != nil {
		return nil, err
	}
	if recursive {
		sort.Strings(keys)
		return keys, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		suffix := strings.TrimPrefix(k, prefix)
		suffix = strings.TrimPrefix(suffix, "/")
		if suffix == "" {
			continue
		}
		part := suffix
		if i := strings.IndexByte(suffix, '/'); i >= 0 {
			part = suffix[:i]
		}
		full := prefix + "/" + part
		if !seen[full] {
			seen[full] = true
			out = append(out, full)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (s *DBStorage) Stat(ctx context.Context, key string) (certmagic.KeyInfo, error) {
	var obj db.ACMEObject
	err := s.DB.WithContext(ctx).First(&obj, "key = ?", key).Error
	if err == nil {
		return certmagic.KeyInfo{
			Key:        key,
			Modified:   obj.UpdatedAt,
			Size:       int64(len(obj.Value)),
			IsTerminal: true,
		}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return certmagic.KeyInfo{}, err
	}
	var count int64
	if err := s.DB.WithContext(ctx).Model(&db.ACMEObject{}).
		Where("key LIKE ? ESCAPE '\\'", escapeLike(key)+"/%").
		Count(&count).Error; err != nil {
		return certmagic.KeyInfo{}, err
	}
	if count > 0 {
		return certmagic.KeyInfo{Key: key, IsTerminal: false}, nil
	}
	return certmagic.KeyInfo{}, fs.ErrNotExist
}

// Lock blocks until the shared lock is acquired. The lease is renewed while
// the operation runs so a long ACME issuance is not taken over prematurely.
func (s *DBStorage) Lock(ctx context.Context, name string) error {
	key := s.lockKey(name)
	for {
		ok, err := s.tryLock(ctx, key)
		if err != nil {
			return err
		}
		if ok {
			s.startRenewer(key)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (s *DBStorage) TryLock(ctx context.Context, name string) (bool, error) {
	key := s.lockKey(name)
	ok, err := s.tryLock(ctx, key)
	if err != nil {
		return false, err
	}
	if ok {
		s.startRenewer(key)
	}
	return ok, nil
}

func (s *DBStorage) Unlock(ctx context.Context, name string) error {
	key := s.lockKey(name)
	s.mu.Lock()
	if stop, ok := s.renewers[key]; ok {
		close(stop)
		delete(s.renewers, key)
	}
	s.mu.Unlock()
	return s.DB.WithContext(ctx).
		Where("name = ? AND owner = ?", key, s.owner).
		Delete(&db.ACMELock{}).Error
}

// RenewLockLease is certmagic's optional lease-renewal hook.
func (s *DBStorage) RenewLockLease(ctx context.Context, name string, _ time.Duration) error {
	key := s.lockKey(name)
	now := time.Now()
	return s.DB.WithContext(ctx).Model(&db.ACMELock{}).
		Where("name = ? AND owner = ?", key, s.owner).
		Updates(map[string]interface{}{
			"expires_at": now.Add(acmeLockTTL),
			"updated_at": now,
		}).Error
}

func (s *DBStorage) tryLock(ctx context.Context, key string) (bool, error) {
	now := time.Now()
	res := s.DB.WithContext(ctx).Exec(`INSERT INTO acme_locks (name, owner, expires_at, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (name) DO UPDATE SET
  owner = EXCLUDED.owner,
  expires_at = EXCLUDED.expires_at,
  updated_at = EXCLUDED.updated_at
WHERE acme_locks.owner = EXCLUDED.owner OR acme_locks.expires_at < ?`,
		key, s.owner, now.Add(acmeLockTTL), now, now)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (s *DBStorage) startRenewer(key string) {
	s.mu.Lock()
	if _, ok := s.renewers[key]; ok {
		s.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	s.renewers[key] = stop
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(acmeLockRenew)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				now := time.Now()
				s.DB.Exec(`UPDATE acme_locks SET expires_at = ?, updated_at = ?
WHERE name = ? AND owner = ?`, now.Add(acmeLockTTL), now, key, s.owner)
			}
		}
	}()
}

func (s *DBStorage) lockKey(name string) string {
	sum := sha256.Sum256([]byte(name))
	return "certmagic:" + hex.EncodeToString(sum[:])
}

// ImportDir migrates an existing certmagic FileStorage directory into the
// database. Existing database values win, so a restart never overwrites newer
// state with stale files. Challenge tokens and lock files are skipped.
func (s *DBStorage) ImportDir(dir string) (int, error) {
	if dir == "" {
		return 0, nil
	}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return 0, nil
	}
	imported := 0
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if strings.HasPrefix(key, "locks/") || strings.Contains(key, "/challenge_tokens/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		obj := db.ACMEObject{Key: key, Value: data}
		res := s.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoNothing: true,
		}).Create(&obj)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			imported++
		}
		return nil
	})
	return imported, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
