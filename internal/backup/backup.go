// Package backup creates and restores the daily Bastion backup on the master.
// The archive contains a plain SQL dump of the shared database plus the files
// that are not stored in PostgreSQL (config, secrets, ACME storage, blocklist
// snapshots, runtime cache).
package backup

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultDir      = "/var/lib/bastion/backups"
	DefaultDataDir  = "/var/lib/bastion"
	DefaultConfDir  = "/etc/bastion"
	DefaultKeepDays = 14
)

type Paths struct {
	BackupDir string
	DataDir   string
	ConfigDir string
	StateDir  string
}

func DefaultPaths() Paths {
	return Paths{
		BackupDir: DefaultDir,
		DataDir:   DefaultDataDir,
		ConfigDir: DefaultConfDir,
		StateDir:  DefaultDataDir,
	}
}

type Options struct {
	DatabaseURL string
	Paths       Paths
	KeepDays    int
	Version     string
}

type State struct {
	LastDate string `json:"last_date"`
	LastFile string `json:"last_file"`
}

type manifest struct {
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Hostname  string    `json:"hostname"`
	Database  string    `json:"database"`
	Files     []string  `json:"files"`
}

// Due reports whether the scheduled backup should run now. The job runs once
// per day at or after the configured local time.
func Due(enabled bool, clock string, state State, now time.Time) bool {
	if !enabled {
		return false
	}
	h, m, ok := parseClock(clock)
	if !ok {
		return false
	}
	scheduled := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	if now.Before(scheduled) {
		return false
	}
	return state.LastDate != now.Format("2006-01-02")
}

func parseClock(s string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func statePath(p Paths) string {
	return filepath.Join(p.StateDir, "backup_state.json")
}

func lockPath(p Paths) string {
	return filepath.Join(p.StateDir, "backup.lock")
}

func LoadState(p Paths) State {
	var s State
	b, err := os.ReadFile(statePath(p))
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, &s)
	return s
}

func SaveState(p Paths, s State) error {
	if err := os.MkdirAll(filepath.Dir(statePath(p)), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := statePath(p) + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o666); err != nil {
		return err
	}
	return os.Rename(tmp, statePath(p))
}

// acquireLock prevents two cron ticks from running a backup at the same time.
func acquireLock(p Paths) (func(), error) {
	path := lockPath(p)
	if f, err := os.Open(path); err == nil {
		info, _ := f.Stat()
		f.Close()
		if info != nil && time.Since(info.ModTime()) < 6*time.Hour {
			return nil, fmt.Errorf("backup already running (lock %s)", path)
		}
		_ = os.Remove(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	// 0666 so both the root cron job and the bastion service (manual run via
	// the GUI) can inspect and remove the lock.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return nil, fmt.Errorf("backup already running: %w", err)
	}
	fmt.Fprintf(f, "%d\n", os.Getpid())
	f.Close()
	return func() { _ = os.Remove(path) }, nil
}

// Create builds a new archive and returns its path.
func Create(opts Options, now time.Time) (string, error) {
	if strings.TrimSpace(opts.DatabaseURL) == "" {
		return "", fmt.Errorf("database url required")
	}
	p := opts.Paths
	if p.BackupDir == "" {
		p = DefaultPaths()
	}
	if err := os.MkdirAll(p.BackupDir, 0o750); err != nil {
		return "", err
	}
	work, err := os.MkdirTemp(p.BackupDir, ".work-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	files := []string{}
	// Database dump (plain SQL, includes DROP ... IF EXISTS).
	dbFile := filepath.Join(work, "db.sql")
	if err := dumpDatabase(opts.DatabaseURL, dbFile); err != nil {
		return "", err
	}
	files = append(files, "db.sql")

	// Config and secrets.
	if err := copyTree(p.ConfigDir, filepath.Join(work, "etc-bastion")); err != nil {
		return "", fmt.Errorf("config: %w", err)
	}
	files = append(files, "etc-bastion")

	// Data that is not in the database.
	for _, item := range []string{"certs", "blocklists", "cache.json", "good-actors.yaml"} {
		src := filepath.Join(p.DataDir, item)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(work, "var-lib-bastion", item)
		if err := copyTree(src, dst); err != nil {
			return "", fmt.Errorf("%s: %w", item, err)
		}
		files = append(files, "var-lib-bastion/"+item)
	}

	host, _ := os.Hostname()
	m := manifest{Version: opts.Version, CreatedAt: now, Hostname: host, Database: "db.sql", Files: files}
	mb, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(work, "manifest.json"), append(mb, '\n'), 0o640); err != nil {
		return "", err
	}

	name := "bastion-backup-" + now.Format("2006-01-02-1504") + ".tar.gz"
	final := filepath.Join(p.BackupDir, name)
	tmp := final + ".tmp"
	// Create the archive file ourselves with 0600 so secrets are never briefly
	// world-readable while tar is still writing.
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("tar", "-czf", "-", "-C", work, ".")
	cmd.Stdout = f
	var stderr strings.Builder
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	closeErr := f.Close()
	if runErr != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("tar: %v: %s", runErr, strings.TrimSpace(stderr.String()))
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return "", closeErr
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	prune(p.BackupDir, opts.KeepDays, now)
	return final, nil
}

// RunScheduled creates a backup when the schedule is due and records it.
func RunScheduled(opts Options, enabled bool, clock string, now time.Time) (string, bool, error) {
	p := opts.Paths
	if p.BackupDir == "" {
		p = DefaultPaths()
	}
	state := LoadState(p)
	if !Due(enabled, clock, state, now) {
		return "", false, nil
	}
	unlock, err := acquireLock(p)
	if err != nil {
		return "", false, err
	}
	defer unlock()
	file, err := Create(opts, now)
	if err != nil {
		return "", false, err
	}
	_ = SaveState(p, State{LastDate: now.Format("2006-01-02"), LastFile: file})
	return file, true, nil
}

// RunNow ignores the schedule and creates a backup immediately.
func RunNow(opts Options, now time.Time) (string, error) {
	p := opts.Paths
	if p.BackupDir == "" {
		p = DefaultPaths()
	}
	unlock, err := acquireLock(p)
	if err != nil {
		return "", err
	}
	defer unlock()
	// A manual run deliberately does not update the schedule state, so the
	// daily job still runs at its configured time.
	return Create(opts, now)
}

func prune(dir string, keepDays int, now time.Time) {
	if keepDays <= 0 {
		keepDays = DefaultKeepDays
	}
	cutoff := now.AddDate(0, 0, -keepDays)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "bastion-backup-") || !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// List returns the available archives, newest first.
func List(p Paths) []string {
	if p.BackupDir == "" {
		p = DefaultPaths()
	}
	entries, err := os.ReadDir(p.BackupDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "bastion-backup-") || !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		out = append(out, filepath.Join(p.BackupDir, e.Name()))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// Restore unpacks an archive and restores the database and files. The caller
// must stop the Bastion service before restoring the database.
func Restore(opts Options, archive string) error {
	if _, err := os.Stat(archive); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	work, err := os.MkdirTemp("", "bastion-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	cmd := exec.Command("tar", "-xzf", archive, "-C", work)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("tar: %v: %s", err, strings.TrimSpace(string(out)))
	}
	p := opts.Paths
	if p.DataDir == "" {
		p = DefaultPaths()
	}
	dbFile := filepath.Join(work, "db.sql")
	if _, err := os.Stat(dbFile); err != nil {
		return fmt.Errorf("archive has no db.sql")
	}
	if err := restoreDatabase(opts.DatabaseURL, dbFile); err != nil {
		return err
	}
	if err := copyContents(filepath.Join(work, "etc-bastion"), p.ConfigDir); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := copyContents(filepath.Join(work, "var-lib-bastion"), p.DataDir); err != nil {
		return fmt.Errorf("data: %w", err)
	}
	_ = exec.Command("chown", "-R", "bastion:bastion", p.DataDir).Run()
	_ = exec.Command("chown", "root:bastion", p.ConfigDir).Run()
	_ = exec.Command("chmod", "750", p.ConfigDir).Run()
	_ = exec.Command("chown", "-R", "root:bastion", p.ConfigDir).Run()
	_ = exec.Command("chmod", "640", filepath.Join(p.ConfigDir, "config.yaml")).Run()
	return nil
}

// --- helpers ---

type dbConn struct {
	args []string
	env  []string
}

func parseDBURL(raw string) (dbConn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return dbConn{}, err
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return dbConn{}, fmt.Errorf("unsupported database url scheme %q", u.Scheme)
	}
	var c dbConn
	host := u.Hostname()
	port := u.Port()
	user := ""
	if u.User != nil {
		user = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			c.env = append(c.env, "PGPASSWORD="+pw)
		}
	}
	if host != "" {
		c.args = append(c.args, "-h", host)
	}
	if port != "" {
		c.args = append(c.args, "-p", port)
	}
	if user != "" {
		c.args = append(c.args, "-U", user)
	}
	db := strings.TrimPrefix(u.Path, "/")
	if db != "" {
		c.args = append(c.args, "-d", db)
	}
	if q := u.Query(); q.Get("sslmode") != "" {
		c.env = append(c.env, "PGSSLMODE="+q.Get("sslmode"))
	}
	return c, nil
}

func dumpDatabase(rawURL, out string) error {
	c, err := parseDBURL(rawURL)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	args := append([]string{"--no-owner", "--no-privileges", "--clean", "--if-exists", "--format=plain"}, c.args...)
	cmd := exec.Command("pg_dump", args...)
	cmd.Env = append(os.Environ(), c.env...)
	cmd.Stdout = f
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pg_dump: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func restoreDatabase(rawURL, file string) error {
	c, err := parseDBURL(rawURL)
	if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	args := append([]string{"-v", "ON_ERROR_STOP=1"}, c.args...)
	cmd := exec.Command("psql", args...)
	cmd.Env = append(os.Environ(), c.env...)
	cmd.Stdin = f
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("psql: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst, info.Mode().Perm())
	}
	return filepath.Walk(src, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			// A manual backup triggered from the GUI runs as the unprivileged
			// bastion user. Unreadable files (e.g. root-only leftovers in
			// /etc/bastion) must not abort the whole archive.
			if os.IsPermission(err) {
				log.Printf("backup: skip %s: %v", path, err)
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			if err := os.MkdirAll(target, fi.Mode().Perm()); err != nil {
				if os.IsPermission(err) {
					log.Printf("backup: skip directory %s: %v", path, err)
					return filepath.SkipDir
				}
				return err
			}
			return nil
		}
		if err := copyFile(path, target, fi.Mode().Perm()); err != nil {
			if os.IsPermission(err) {
				log.Printf("backup: skip file %s: %v", path, err)
				return nil
			}
			return err
		}
		return nil
	})
}

func copyContents(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return err
	}
	return copyTree(src, dst)
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
