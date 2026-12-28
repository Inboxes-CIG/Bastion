package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/accesslog"
	"github.com/inboxes-cig/bastion/internal/adminaccess"
	"github.com/inboxes-cig/bastion/internal/api"
	"github.com/inboxes-cig/bastion/internal/apikeys"
	"github.com/inboxes-cig/bastion/internal/autoban"
	"github.com/inboxes-cig/bastion/internal/backup"
	"github.com/inboxes-cig/bastion/internal/cache"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/certnotify"
	"github.com/inboxes-cig/bastion/internal/clientip"
	"github.com/inboxes-cig/bastion/internal/config"
	"github.com/inboxes-cig/bastion/internal/corazaengine"
	"github.com/inboxes-cig/bastion/internal/crowdsec"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/extblocklist"
	"github.com/inboxes-cig/bastion/internal/geoip"
	"github.com/inboxes-cig/bastion/internal/iplist"
	"github.com/inboxes-cig/bastion/internal/proxy"
	"github.com/inboxes-cig/bastion/internal/ratelimit"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/inboxes-cig/bastion/internal/siteaccess"
	"github.com/inboxes-cig/bastion/internal/system"
	"github.com/inboxes-cig/bastion/internal/version"
	"github.com/inboxes-cig/bastion/internal/wafaudit"
	"github.com/inboxes-cig/bastion/internal/worker"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "backup":
			os.Exit(backup.Run(os.Args[2:]))
		case "--version", "-version", "version":
			fmt.Println(version.Version)
			return
		}
	}

	cfgPath := os.Getenv("BASTION_CONFIG")
	if cfgPath == "" {
		cfgPath = "/etc/bastion/config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("config validate: %v", err)
	}
	trustedProxies, err := clientip.Parse(cfg.Server.TrustedProxies)
	if err != nil {
		log.Fatalf("trusted proxies: %v", err)
	}
	if len(cfg.Server.TrustedProxies) > 0 {
		log.Printf("trusted proxies: %v", cfg.Server.TrustedProxies)
	}

	database, err := db.Connect(cfg.Database.URL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	if err := db.AutoMigrate(database); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	_ = crowdsec.WriteGoodActors(database, "/var/lib/bastion/good-actors.yaml")

	if res, err := db.Seed(database); err != nil {
		log.Fatalf("seed: %v", err)
	} else if res.Password != "" {
		log.Printf("=== INITIAL SUPERADMIN CREATED ===")
		log.Printf("Email: %s", res.Email)
		log.Printf("Password: %s", res.Password)
		log.Printf("Please change this password after first login!")
		log.Printf("===================================")
	}

	// Worker identity + heartbeat. Every instance may do everything; the
	// database locks elect one instance for recurring background jobs.
	registry := worker.New(database, cfg.Server.WorkerName)
	if err := registry.Register(); err != nil {
		log.Printf("worker: register: %v", err)
	} else {
		log.Printf("worker: registered as %q (%s)", registry.Name, registry.WorkerID())
	}
	go registry.Run(context.Background())
	leader := func(name string, ttl time.Duration) func(func()) {
		return func(fn func()) { registry.WithLock(name, ttl, fn) }
	}

	cm := cert.NewManager(database, cfg.Certs.StorageDir)
	cm.SecretKey = cfg.Auth.SessionSecret
	if cm.SecretKey == "" {
		cm.SecretKey = cfg.Auth.JWTSecret
	}
	if err := cm.MigrateManual(); err != nil {
		log.Printf("cert migration: %v", err)
	}

	g := geoip.NewLookup(cfg.GeoIP.DBPath)
	if err := g.Load(); err != nil {
		log.Printf("geoip db not loaded (download it first): %v", err)
	}

	system.Prime()
	accessLog := accesslog.NewWithPersistence(cfg.Logging.Dir, cfg.Logging.AggregateDir, cfg.Logging.MaxMemory, cfg.Logging.RetentionDays)
	accessLog.SetWorker(registry.Name)
	defer accessLog.Close()

	// Warm the common statistics windows in the background so the first
	// dashboard/statistics request after a restart is served from cache.
	var warmSites []db.Site
	if err := database.Select("domain", "extra_domains").Find(&warmSites).Error; err == nil {
		hostToDomain := make(map[string]string, len(warmSites))
		for _, s := range warmSites {
			hostToDomain[strings.ToLower(s.Domain)] = s.Domain
			for _, d := range s.ExtraDomains {
				hostToDomain[strings.ToLower(d)] = s.Domain
			}
		}
		accessLog.WarmStats(hostToDomain)
	}

	cacheEnabled := true
	if cfg.Cache.Enabled != nil {
		cacheEnabled = *cfg.Cache.Enabled
	}
	respCache := cache.New(cache.Config{
		Enabled:     cacheEnabled,
		TTLSeconds:  cfg.Cache.TTLSeconds,
		MaxEntries:  cfg.Cache.MaxEntries,
		MaxObjectKB: cfg.Cache.MaxObjectKB,
		MaxTotalMB:  cfg.Cache.MaxTotalMB,
	}, "/var/lib/bastion/cache.json")

	rl := ratelimit.New()
	access := siteaccess.New(database)
	lockout := siteaccess.NewLockout()
	ipL := iplist.New(database)
	_ = ipL.Reload()
	go ipL.Run(60 * time.Second)

	if err := extblocklist.SeedPresets(database); err != nil {
		log.Printf("external blocklists seed: %v", err)
	}
	extBL := extblocklist.New(database, "/var/lib/bastion/blocklists")
	extBL.Leader = leader("extblocklist-refresh", 30*time.Minute)
	if err := extBL.Load(); err != nil {
		log.Printf("external blocklists load: %v", err)
	}
	go extBL.Run(30 * time.Second)

	adminAccess := adminaccess.New(database)
	if err := adminAccess.Reload(); err != nil {
		log.Printf("admin access policy: %v", err)
	}
	if adminAccess.GeoEnabled() && (g == nil || !g.Loaded()) {
		log.Printf("WARNING: admin GeoIP policy is enabled but the GeoIP database is not loaded; the policy fails open")
	}
	go adminAccess.Run(60 * time.Second)

	apiKeys := apikeys.New(database)
	if err := apiKeys.Reload(); err != nil {
		log.Printf("api key policy: %v", err)
	}
	go apiKeys.Run(60 * time.Second)

	var cs *crowdsec.Client
	if cfg.CrowdSec.Enabled {
		cs = crowdsec.New(cfg.CrowdSec.LAPIURL, cfg.CrowdSec.APIKey)
		interval := cfg.CrowdSec.RefreshSeconds
		go cs.Run(time.Duration(interval) * time.Second)
		log.Printf("CrowdSec bouncer enabled (LAPI %s)", cfg.CrowdSec.LAPIURL)
	}
	if err := cm.LoadAll(); err != nil {
		log.Printf("cert load: %v", err)
	}
	// Certificates are stored in the shared database. Reload them regularly so
	// certificates issued on another worker become available here without a
	// restart.
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := cm.LoadAll(); err != nil {
				log.Printf("cert reload: %v", err)
			}
		}
	}()
	settingsStore := settings.New(database, "/var/lib/bastion/settings.json")
	if err := settingsStore.EnsureBackup(settings.Backup{Enabled: true, Time: "03:00", KeepDays: 14}); err != nil {
		log.Printf("settings: backup defaults: %v", err)
	}
	autoBanEnabled := true
	if cfg.Security.AutoBan404.Enabled != nil {
		autoBanEnabled = *cfg.Security.AutoBan404.Enabled
	}
	if err := settingsStore.EnsureBadBehavior(settings.BadBehavior{
		Enabled:       autoBanEnabled,
		Statuses:      append([]int(nil), autoban.DefaultStatuses...),
		Threshold:     cfg.Security.AutoBan404.Threshold,
		WindowSeconds: cfg.Security.AutoBan404.WindowSeconds,
		FirstBan:      cfg.Security.AutoBan404.FirstBan,
		SecondBan:     cfg.Security.AutoBan404.SecondBan,
	}); err != nil {
		log.Printf("settings: bad behavior defaults: %v", err)
	}

	wafCfg := settingsStore.Get().Security.WAF
	wafAudit := wafaudit.New(database, registry.Name, wafCfg.AuditRetentionDays)
	defer wafAudit.Close()
	corazaEngine, corazaErr := corazaengine.New(corazaengine.ConfigFromSettings(wafCfg))
	if corazaErr != nil {
		log.Printf("coraza: init: %v", corazaErr)
		corazaEngine = nil
	} else {
		log.Printf("coraza: ready (CRS %s, Coraza %s)", corazaengine.CRSVersion, corazaengine.CorazaVersion)
	}
	notifier := certnotify.New(database, cm, settingsStore)
	notifier.Leader = leader("cert-notify", 15*time.Minute)
	go notifier.Run(6*time.Hour, time.Minute)
	adminHosts := cfg.Server.AdminHosts
	if len(adminHosts) == 0 {
		adminHosts = []string{"localhost"}
	}
	bootstrapHosts := append([]string{}, adminHosts...)
	bootstrapHosts = append(bootstrapHosts, localIPs()...)
	if err := cm.BootstrapAdmin(bootstrapHosts); err != nil {
		log.Fatalf("bootstrap admin cert: %v", err)
	}

	// Proxy server
	ps := proxy.NewServer(database, cm, g, cs, accessLog, ipL, rl, respCache, cfg.Server.HTTPAddr, cfg.Server.HTTPSAddr, adminHosts)
	h3 := true
	if cfg.Server.HTTP3 != nil {
		h3 = *cfg.Server.HTTP3
	}
	ps.HTTP3Enabled = h3
	ps.WAFScanBodyKB = cfg.Security.WAF.ScanBodyKB
	ps.Settings = settingsStore
	ps.Coraza = corazaEngine
	ps.WAFLog = wafAudit
	ps.External = extBL
	ps.Access = access
	ps.Lockout = lockout
	ps.AllowPrivateUpstream = cfg.Security.Upstream.AllowPrivate
	ps.AllowedUpstreamHosts = cfg.Security.Upstream.AllowedHosts
	ps.AdminAccess = adminAccess
	ps.Trusted = trustedProxies

	bb := settingsStore.Get().Security.BadBehavior
	ps.AutoBan = autoban.New(autoban.Config{
		Enabled:       bb.Enabled,
		Statuses:      bb.Statuses,
		Threshold:     bb.Threshold,
		WindowSeconds: bb.WindowSeconds,
	}, func(ip string) {
		now := time.Now()
		bb := settingsStore.Get().Security.BadBehavior
		firstBanDur, fderr := time.ParseDuration(bb.FirstBan)
		if fderr != nil || firstBanDur <= 0 {
			firstBanDur = 10 * time.Minute
		}
		secondBanDur, sderr := time.ParseDuration(bb.SecondBan)
		if sderr != nil || secondBanDur <= 0 {
			secondBanDur = 24 * time.Hour
		}

		// Escalation tier from the persisted strike counter; strikes decay
		// after 30 days of good behaviour.
		var strike db.BanStrike
		fresh := false
		if err := database.Where("ip = ?", ip).First(&strike).Error; err != nil {
			strike = db.BanStrike{IP: ip}
			fresh = true
		} else if now.Sub(strike.LastAt) > 30*24*time.Hour {
			strike.Strikes = 0
		}
		strike.Strikes++
		strike.LastAt = now

		// A manual deny (no expiry or still active) already covers this IP.
		var active db.IPListEntry
		database.Where("kind = ? AND value = ? AND (expires_at IS NULL OR expires_at > ?)", "deny", ip, now).First(&active)
		if active.ID != uuid.Nil && active.Source != "auto_ban" {
			if fresh {
				database.Create(&strike)
			} else {
				database.Save(&strike)
			}
			return
		}

		var exp *time.Time
		var tier string
		switch {
		case strike.Strikes <= 1:
			t := now.Add(firstBanDur)
			exp = &t
			tier = "Stufe 1 (" + bb.FirstBan + ")"
			time.AfterFunc(firstBanDur+2*time.Second, func() { ps.AutoBan.Forget(ip) })
		case strike.Strikes == 2:
			t := now.Add(secondBanDur)
			exp = &t
			tier = "Stufe 2 (" + bb.SecondBan + ")"
			time.AfterFunc(secondBanDur+2*time.Second, func() { ps.AutoBan.Forget(ip) })
		default:
			tier = "Stufe " + strconv.Itoa(strike.Strikes) + " (dauerhaft)"
		}

		// Replace previous auto-ban rows for this IP, then insert the new tier.
		database.Where("kind = ? AND value = ? AND source = ?", "deny", ip, "auto_ban").Delete(&db.IPListEntry{})
		if err := database.Create(&db.IPListEntry{Kind: "deny", Value: ip, Note: "Bad Behavior – auto (" + tier + ")", ExpiresAt: exp, Source: "auto_ban"}).Error; err != nil {
			log.Printf("auto-ban %s: %v", ip, err)
			return
		}
		if fresh {
			if err := database.Create(&strike).Error; err != nil {
				database.Model(&db.BanStrike{}).Where("ip = ?", ip).Updates(map[string]interface{}{"strikes": strike.Strikes, "last_at": strike.LastAt})
			}
		} else {
			database.Save(&strike)
		}
		_ = database.Create(&db.AuditLog{
			Action:     "auto_ban",
			Resource:   "ip",
			ResourceID: ip,
			Method:     "AUTO",
			Path:       "/",
			Status:     403,
			IP:         ip,
			Worker:     registry.Name,
			Details:    "Auto-Ban " + tier + " nach wiederholten Fehlerantworten",
		}).Error
		if err := ipL.Reload(); err != nil {
			log.Printf("auto-ban reload ip list: %v", err)
		}
		log.Printf("auto-ban: blocked %s – %s", ip, tier)
	})
	// Pick up settings changed through another worker.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			settingsStore.Refresh()
			b := settingsStore.Get().Security.BadBehavior
			ps.AutoBan.UpdateConfig(autoban.Config{
				Enabled:       b.Enabled,
				Statuses:      b.Statuses,
				Threshold:     b.Threshold,
				WindowSeconds: b.WindowSeconds,
			})
			wafCfg := settingsStore.Get().Security.WAF
			wafAudit.SetRetentionDays(wafCfg.AuditRetentionDays)
			if corazaEngine != nil {
				if err := corazaEngine.Update(corazaengine.ConfigFromSettings(wafCfg)); err != nil {
					log.Printf("coraza: reload: %v", err)
				}
			}
		}
	}()
	go func() {
		if err := ps.Start(); err != nil {
			log.Fatalf("proxy: %v", err)
		}
	}()

	// ACME renewal runs on every worker. A per-certificate worker lock ensures
	// only one instance renews a given certificate, while the shared ACME
	// storage lets any instance answer the HTTP-01 challenge.
	go func() {
		runRenewal := func() {
			var maxRenew int
			_ = database.Model(&db.ACMEProvider{}).Select("COALESCE(MAX(renew_before_days), 0)").Scan(&maxRenew).Error
			window := 30 * 24 * time.Hour
			if d := time.Duration(maxRenew) * 24 * time.Hour; d > window {
				window = d
			}
			now := time.Now()
			cutoff := now.Add(window)
			var certs []db.Certificate
			if err := database.Where("not_after IS NOT NULL AND not_after < ? AND (source = ? OR (source = ? AND auto_renew = ?))", cutoff, cert.SourceLetsEncrypt, cert.SourceACME, true).Find(&certs).Error; err != nil {
				return
			}
			for _, c := range certs {
				id := c.ID
				registry.WithLock("acme-renew:"+id.String(), 30*time.Minute, func() {
					var fresh db.Certificate
					if err := database.First(&fresh, "id = ?", id).Error; err != nil {
						return
					}
					if !cert.IsACMESource(fresh.Source) || (fresh.Source == cert.SourceACME && !fresh.AutoRenew) {
						return
					}
					renewBeforeDays := 0
					if fresh.Source == cert.SourceACME && fresh.ACMEProviderID != nil {
						var prov db.ACMEProvider
						if err := database.Select("id, renew_before_days").First(&prov, "id = ?", *fresh.ACMEProviderID).Error; err == nil {
							renewBeforeDays = prov.RenewBeforeDays
						}
					}
					if !cert.RenewalDueWithDays(&fresh, time.Now(), renewBeforeDays) {
						return
					}
					tenant := ""
					if fresh.TenantID != uuid.Nil {
						tenant = fresh.TenantID.String()
					}
					domains := cm.SANsFromPEM(fresh.CertPEM)
					if len(domains) == 0 {
						domains = []string{fresh.Domain}
					}
					providerID := cert.BuiltinACMEProviderID
					if fresh.Source == cert.SourceACME {
						if fresh.ACMEProviderID == nil {
							log.Printf("renew %s: missing ACME provider", fresh.Domain)
							return
						}
						providerID = fresh.ACMEProviderID.String()
					}
					siteID := ""
					if fresh.SiteID != nil {
						siteID = fresh.SiteID.String()
					}
					_, err := cm.IssueACME(cert.IssueRequest{
						ProviderID: providerID,
						Domains:    domains,
						Email:      fresh.Email,
						TenantID:   tenant,
						SiteID:     siteID,
						GroupKey:   fresh.ACMEGroupKey,
						ExistingID: &fresh.ID,
					})
					if err != nil {
						log.Printf("renew %s: %v", fresh.Domain, err)
					} else {
						log.Printf("renewed ACME certificate for %s", fresh.Domain)
					}
				})
			}
		}
		time.Sleep(2 * time.Minute)
		runRenewal()
		ticker := time.NewTicker(12 * time.Hour)
		for range ticker.C {
			runRenewal()
		}
	}()

	router := api.NewRouter(api.Deps{
		DB:                   database,
		JWTSecret:            cfg.Auth.JWTSecret,
		SessionSecret:        cfg.Auth.SessionSecret,
		Certs:                cm,
		CrowdSec:             cs,
		Log:                  accessLog,
		AdminHosts:           adminHosts,
		IPList:               ipL,
		External:             extBL,
		Cache:                respCache,
		Access:               access,
		CORSOrigins:          cfg.Server.CORSOrigins,
		AllowPrivateUpstream: cfg.Security.Upstream.AllowPrivate,
		AllowedUpstreamHosts: cfg.Security.Upstream.AllowedHosts,
		AdminAccess:          adminAccess,
		GeoIP:                g,
		APIKeys:              apiKeys,
		Settings:             settingsStore,
		Coraza:               corazaEngine,
		WAFLog:               wafAudit,
		Notifier:             notifier,
		AutoBan:              ps.AutoBan,
		Trusted:              trustedProxies,
		WorkerName:           registry.Name,
		DatabaseURL:          cfg.Database.URL,
		Version:              version.Version,
		IsMaster:             cfg.IsMaster(),
		MasterAPI:            cfg.Server.MasterAPI,
	})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
		<-sig
		wafAudit.Close()
		accessLog.Close()
		os.Exit(0)
	}()

	// Optional internal API listener for workers (e.g. aggregated logs). The
	// router is the same and still requires a valid token/API key; bind this
	// only to a private address and restrict it with the firewall.
	if internal := cfg.Server.APIInternalAddr; internal != "" {
		go func() {
			log.Printf("Bastion internal API listening on %s", internal)
			if err := http.ListenAndServe(internal, router); err != nil {
				log.Printf("internal API: %v", err)
			}
		}()
	}

	addr := cfg.Server.APIAddr
	log.Printf("Bastion API listening on %s", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func localIPs() []string {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ips
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				ips = append(ips, ip4.String())
			}
		}
	}
	return ips
}
