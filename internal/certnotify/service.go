package certnotify

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/notify"
	"github.com/inboxes-cig/bastion/internal/settings"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Result struct {
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

type Service struct {
	DB       *gorm.DB
	Certs    *cert.Manager
	Settings *settings.Store
	Send     func(cfg settings.Notifications, to []string, subject, body string) error
	Now      func() time.Time
	// Leader runs fn only on the elected worker. Nil means "run always".
	Leader func(fn func())
}

func New(database *gorm.DB, certs *cert.Manager, store *settings.Store) *Service {
	return &Service{
		DB:       database,
		Certs:    certs,
		Settings: store,
		Send: func(cfg settings.Notifications, to []string, subject, body string) error {
			return notify.New(cfg).Send(to, subject, body)
		},
		Now: time.Now,
	}
}

// Run checks certificates periodically. The initial delay keeps startup fast
// and lets the API and proxy come up first.
func (s *Service) Run(interval, initial time.Duration) {
	if initial > 0 {
		time.Sleep(initial)
	}
	s.runCheck()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		s.runCheck()
	}
}

// runCheck executes Check on the leader worker only. The API's manual "check
// now" action calls Check directly and is not gated.
func (s *Service) runCheck() {
	check := func() {
		if _, err := s.Check(); err != nil {
			log.Printf("cert notify: %v", err)
		}
	}
	if s.Leader != nil {
		s.Leader(check)
		return
	}
	check()
}

// Check scans all certificates and sends one notification per certificate and
// expiry date when it enters the tenant's threshold.
func (s *Service) Check() (Result, error) {
	var res Result
	if s.Settings == nil {
		return res, nil
	}
	cfg := s.Settings.Get().Notifications
	if !cfg.Enabled || strings.TrimSpace(cfg.Host) == "" || strings.TrimSpace(cfg.From) == "" {
		return res, nil
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	current := now()

	var certs []db.Certificate
	if err := s.DB.Find(&certs).Error; err != nil {
		return res, err
	}
	var tenants []db.Tenant
	if err := s.DB.Find(&tenants).Error; err != nil {
		return res, err
	}
	tenantByID := make(map[uuid.UUID]db.Tenant, len(tenants))
	for _, t := range tenants {
		tenantByID[t.ID] = t
	}

	for i := range certs {
		c := &certs[i]
		if c.NotAfter == nil {
			res.Skipped++
			continue
		}
		if c.Source == "selfsigned" && !cfg.IncludeSelfSigned {
			res.Skipped++
			continue
		}
		tenant, hasTenant := tenantByID[c.TenantID]
		if hasTenant && !tenant.NotifyEnabled {
			res.Skipped++
			continue
		}
		threshold := thresholdFor(cfg, tenant, hasTenant)
		daysLeft := int(math.Ceil(c.NotAfter.Sub(current).Hours() / 24))
		if daysLeft > threshold {
			res.Skipped++
			continue
		}
		recipients := recipientsFor(c, tenant, hasTenant, cfg)
		if len(recipients) == 0 {
			res.Skipped++
			continue
		}

		var count int64
		if err := s.DB.Model(&db.CertificateNotice{}).
			Where("cert_id = ? AND not_after = ? AND days = ?", c.ID, *c.NotAfter, threshold).
			Count(&count).Error; err != nil {
			return res, err
		}
		if count > 0 {
			res.Skipped++
			continue
		}

		subject, body := buildMessage(c, s.names(c), daysLeft)
		if err := s.Send(cfg, recipients, subject, body); err != nil {
			res.Failed++
			log.Printf("cert notify: %s: %v", c.Domain, err)
			s.audit(c, 500, fmt.Sprintf("Ablaufbenachrichtigung für %s fehlgeschlagen", c.Domain))
			continue
		}
		notice := db.CertificateNotice{CertID: c.ID, NotAfter: *c.NotAfter, Days: threshold, SentAt: current}
		if err := s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&notice).Error; err != nil {
			log.Printf("cert notify: record %s: %v", c.Domain, err)
		}
		res.Sent++
		s.audit(c, 200, fmt.Sprintf("Ablaufbenachrichtigung für %s an %d Empfänger gesendet", c.Domain, len(recipients)))
	}
	return res, nil
}

func thresholdFor(cfg settings.Notifications, tenant db.Tenant, hasTenant bool) int {
	if hasTenant && tenant.NotifyDaysBefore >= 10 && tenant.NotifyDaysBefore <= 40 {
		return tenant.NotifyDaysBefore
	}
	if cfg.DefaultDaysBefore >= 10 && cfg.DefaultDaysBefore <= 40 {
		return cfg.DefaultDaysBefore
	}
	return 30
}

func recipientsFor(c *db.Certificate, tenant db.Tenant, hasTenant bool, cfg settings.Notifications) []string {
	var out []string
	if hasTenant {
		out = append(out, tenant.NotifyRecipients...)
	}
	if len(out) == 0 && strings.TrimSpace(c.Email) != "" {
		out = append(out, c.Email)
	}
	if len(out) == 0 {
		out = append(out, cfg.FallbackRecipients...)
	}
	valid, err := notify.ParseRecipients(out)
	if err != nil {
		log.Printf("cert notify: invalid recipients for %s: %v", c.Domain, err)
		return nil
	}
	return valid
}

func (s *Service) names(c *db.Certificate) []string {
	if s.Certs != nil {
		return s.Certs.Names(c)
	}
	return []string{c.Domain}
}

func (s *Service) audit(c *db.Certificate, status int, details string) {
	e := db.AuditLog{
		Action:     "notify",
		Resource:   "certificate",
		ResourceID: c.ID.String(),
		Method:     "SYSTEM",
		Path:       "certificate-expiry",
		Status:     status,
		Details:    details,
		UserEmail:  "system",
		CreatedAt:  time.Now(),
	}
	if c.TenantID != uuid.Nil {
		tid := c.TenantID
		e.TenantID = &tid
	}
	_ = s.DB.Create(&e).Error
}

func buildMessage(c *db.Certificate, names []string, daysLeft int) (string, string) {
	expiry := "unbekannt"
	if c.NotAfter != nil {
		expiry = c.NotAfter.Local().Format("02.01.2006 15:04 MST")
	}
	subject := ""
	switch {
	case daysLeft < 0:
		subject = fmt.Sprintf("Bastion: Zertifikat für %s ist abgelaufen", c.Domain)
	case daysLeft == 0:
		subject = fmt.Sprintf("Bastion: Zertifikat für %s läuft heute ab", c.Domain)
	default:
		subject = fmt.Sprintf("Bastion: Zertifikat für %s läuft in %d Tagen ab", c.Domain, daysLeft)
	}
	var b strings.Builder
	b.WriteString("Das TLS-Zertifikat für " + c.Domain + " ")
	if daysLeft < 0 {
		b.WriteString("ist am " + expiry + " abgelaufen.\n")
	} else {
		b.WriteString("läuft am " + expiry + " ab.\n")
	}
	b.WriteString(fmt.Sprintf("Verbleibende Tage: %d\n", daysLeft))
	if len(names) > 0 {
		b.WriteString("Domains (SAN): " + strings.Join(names, ", ") + "\n")
	}
	b.WriteString("Aussteller: " + c.Issuer + "\n")
	b.WriteString("Quelle: " + c.Source + "\n")
	b.WriteString("\nBitte erneuere das Zertifikat rechtzeitig in der Bastion-Zertifikatsverwaltung.\n")
	b.WriteString("\nDiese Nachricht wurde automatisch von Bastion gesendet.\n")
	return subject, b.String()
}
