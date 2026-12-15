// Package wafaudit persists Coraza/CRS rule matches asynchronously so the
// request path is never blocked by the audit database.
package wafaudit

import (
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
	"gorm.io/gorm"
)

type Entry struct {
	Time          time.Time
	SiteID        *uuid.UUID
	Domain        string
	ClientIP      string
	Country       string
	Method        string
	Path          string
	UserAgent     string
	TransactionID string
	RuleID        string
	Message       string
	Data          string
	Severity      string
	Tags          string
	Phase         string
	Action        string
	Status        int
}

type Store struct {
	db     *gorm.DB
	worker string
	ch     chan db.WAFLog
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once

	mu            sync.Mutex
	retentionDays int
}

func New(database *gorm.DB, worker string, retentionDays int) *Store {
	if retentionDays <= 0 {
		retentionDays = 30
	}
	s := &Store{
		db:            database,
		worker:        worker,
		ch:            make(chan db.WAFLog, 4096),
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
		retentionDays: retentionDays,
	}
	go s.run()
	return s
}

func (s *Store) SetRetentionDays(days int) {
	if days < 1 || days > 365 {
		return
	}
	s.mu.Lock()
	s.retentionDays = days
	s.mu.Unlock()
}

func (s *Store) Record(e Entry) {
	if s == nil || s.db == nil {
		return
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	row := db.WAFLog{
		Time:          e.Time,
		SiteID:        e.SiteID,
		Domain:        e.Domain,
		ClientIP:      e.ClientIP,
		Country:       e.Country,
		Method:        e.Method,
		Path:          e.Path,
		UserAgent:     e.UserAgent,
		TransactionID: e.TransactionID,
		RuleID:        e.RuleID,
		Message:       e.Message,
		Data:          e.Data,
		Severity:      e.Severity,
		Tags:          e.Tags,
		Phase:         e.Phase,
		Action:        e.Action,
		Status:        e.Status,
		Worker:        s.worker,
	}
	select {
	case s.ch <- row:
	default:
		// Drop instead of blocking the proxy when the audit queue is full.
	}
}

func (s *Store) run() {
	defer close(s.done)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	pruneTicker := time.NewTicker(time.Hour)
	defer pruneTicker.Stop()
	batch := make([]db.WAFLog, 0, 256)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := s.db.CreateInBatches(batch, 100).Error; err != nil {
			log.Printf("wafaudit: insert: %v", err)
		}
		batch = batch[:0]
	}
	for {
		select {
		case row := <-s.ch:
			batch = append(batch, row)
			if len(batch) >= 256 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-pruneTicker.C:
			flush()
			s.mu.Lock()
			days := s.retentionDays
			s.mu.Unlock()
			_ = s.Prune(days)
		case <-s.stop:
			for {
				select {
				case row := <-s.ch:
					batch = append(batch, row)
				default:
					flush()
					return
				}
			}
		}
	}
}

// Prune removes audit entries older than days.
func (s *Store) Prune(days int) error {
	if s == nil || s.db == nil || days <= 0 {
		return nil
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	return s.db.Where("time < ?", cutoff).Delete(&db.WAFLog{}).Error
}

func (s *Store) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		close(s.stop)
		<-s.done
	})
}
