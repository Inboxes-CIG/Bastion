package backup

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/inboxes-cig/bastion/internal/config"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/inboxes-cig/bastion/internal/version"
)

// Run implements the hidden "bastion backup ..." command used by the cron job
// and for manual disaster recovery.
func Run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	cfgPath := os.Getenv("BASTION_CONFIG")
	if cfgPath == "" {
		cfgPath = "/etc/bastion/config.yaml"
	}
	cmd := args[0]
	if cmd == "help" || cmd == "-h" || cmd == "--help" {
		usage()
		return 0
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Printf("backup: config: %v", err)
		return 1
	}
	opts := Options{
		DatabaseURL: cfg.Database.URL,
		Paths:       DefaultPaths(),
		KeepDays:    DefaultKeepDays,
		Version:     version.Version,
	}

	if cmd == "restore" {
		return runRestore(opts, args[1:])
	}

	database, err := db.Connect(cfg.Database.URL)
	if err != nil {
		log.Printf("backup: db: %v", err)
		return 1
	}
	store := settings.New(database, "/var/lib/bastion/settings.json")
	sched := store.Get().Backup
	if sched.KeepDays > 0 {
		opts.KeepDays = sched.KeepDays
	}

	switch cmd {
	case "tick":
		file, ran, err := RunScheduled(opts, sched.Enabled, sched.Time, time.Now())
		if err != nil {
			log.Printf("backup: %v", err)
			return 1
		}
		if ran {
			fmt.Println("backup written:", file)
		}
		return 0
	case "now":
		file, err := RunNow(opts, time.Now())
		if err != nil {
			log.Printf("backup: %v", err)
			return 1
		}
		fmt.Println("backup written:", file)
		return 0
	case "list":
		files := List(opts.Paths)
		if len(files) == 0 {
			fmt.Println("no backups found in", opts.Paths.BackupDir)
			return 0
		}
		for _, f := range files {
			info, _ := os.Stat(f)
			size := int64(0)
			if info != nil {
				size = info.Size()
			}
			fmt.Printf("%s  %8.1f MiB\n", f, float64(size)/(1024*1024))
		}
		return 0
	default:
		usage()
		return 2
	}
}

func runRestore(opts Options, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: bastion backup restore <archive.tar.gz> [--yes]")
		return 2
	}
	archive := args[0]
	assumeYes := false
	for _, a := range args[1:] {
		if a == "--yes" || a == "-y" {
			assumeYes = true
		}
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "restore must run as root")
		return 1
	}
	if !assumeYes {
		fmt.Printf("This replaces the database and configuration with %s.\nType 'yes' to continue: ", archive)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.ToLower(strings.TrimSpace(line)) != "yes" {
			fmt.Println("aborted")
			return 1
		}
	}

	stopped := false
	if exec.Command("systemctl", "is-active", "--quiet", "bastion").Run() == nil {
		fmt.Println("stopping bastion...")
		if err := exec.Command("systemctl", "stop", "bastion").Run(); err != nil {
			fmt.Fprintf(os.Stderr, "stop bastion: %v\n", err)
			return 1
		}
		stopped = true
	}
	if stopped {
		defer func() {
			fmt.Println("starting bastion...")
			if err := exec.Command("systemctl", "start", "bastion").Run(); err != nil {
				fmt.Fprintf(os.Stderr, "start bastion: %v\n", err)
			}
		}()
	}

	if err := Restore(opts, archive); err != nil {
		fmt.Fprintf(os.Stderr, "restore failed: %v\n", err)
		return 1
	}
	fmt.Println("restore complete")
	return 0
}

func usage() {
	fmt.Print(`Bastion backup

Usage:
  bastion backup tick                run the scheduled backup if it is due (cron)
  bastion backup now                 create a backup immediately
  bastion backup list                list available backups
  bastion backup restore <file> [--yes]
                                     restore database and files (as root)

The daily job reads the configured time and retention from the database.
`)
}
