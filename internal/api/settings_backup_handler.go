package api

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/backup"
	"github.com/inboxes-cig/bastion/internal/settings"
)

type BackupHandler struct {
	Settings    *settings.Store
	DatabaseURL string
	Version     string
	IsMaster    bool
}

func (h *BackupHandler) Get(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	OK(c, h.Settings.Get().Backup)
}

type backupRequest struct {
	Enabled  bool   `json:"enabled"`
	Time     string `json:"time"`
	KeepDays int    `json:"keep_days"`
}

func (h *BackupHandler) Update(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	var req backupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if _, _, ok := settings.ParseClock(req.Time); !ok {
		BadRequest(c, "time must be HH:MM (00:00-23:59)")
		return
	}
	if req.KeepDays < 1 || req.KeepDays > 365 {
		BadRequest(c, "keep_days must be between 1 and 365")
		return
	}
	b := settings.Backup{Enabled: req.Enabled, Time: req.Time, KeepDays: req.KeepDays}
	if err := h.Settings.UpdateBackup(b); err != nil {
		InternalError(c, err.Error())
		return
	}
	audit.SetDetail(c, "Backup-Zeitplan geändert")
	OK(c, h.Settings.Get().Backup)
}

type backupFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (h *BackupHandler) List(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	if !h.IsMaster {
		OK(c, gin.H{"dir": "", "files": []backupFile{}, "running": false, "master": false})
		return
	}
	files := backup.List(backup.DefaultPaths())
	out := make([]backupFile, 0, len(files))
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		out = append(out, backupFile{Name: filepath.Base(path), Size: info.Size(), Modified: info.ModTime()})
	}
	OK(c, gin.H{
		"dir":     backup.DefaultPaths().BackupDir,
		"files":   out,
		"running": backupRunning(),
		"master":  true,
	})
}

// Run starts a backup in the background and returns immediately.
func (h *BackupHandler) Run(c *gin.Context) {
	if !requireSuperadmin(c) {
		return
	}
	if !h.IsMaster {
		Forbidden(c, "backups run on the master instance")
		return
	}
	opts := backup.Options{
		DatabaseURL: h.DatabaseURL,
		Paths:       backup.DefaultPaths(),
		KeepDays:    h.Settings.Get().Backup.KeepDays,
		Version:     h.Version,
	}
	go func() {
		if _, err := backup.RunNow(opts, time.Now()); err != nil {
			// The next tick/cron run will retry; the error is visible in the
			// service journal.
			log.Printf("backup: manual run: %v", err)
		}
	}()
	audit.SetDetail(c, "Backup manuell gestartet")
	c.JSON(202, gin.H{"status": "started"})
}

func backupRunning() bool {
	_, err := os.Stat(filepath.Join(backup.DefaultPaths().StateDir, "backup.lock"))
	return err == nil
}
