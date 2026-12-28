package api

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/accesslog"
	"github.com/inboxes-cig/bastion/internal/adminaccess"
	"github.com/inboxes-cig/bastion/internal/apikeys"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/autoban"
	"github.com/inboxes-cig/bastion/internal/cache"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/certnotify"
	"github.com/inboxes-cig/bastion/internal/clientip"
	"github.com/inboxes-cig/bastion/internal/corazaengine"
	"github.com/inboxes-cig/bastion/internal/crowdsec"
	"github.com/inboxes-cig/bastion/internal/extblocklist"
	"github.com/inboxes-cig/bastion/internal/geoip"
	"github.com/inboxes-cig/bastion/internal/iplist"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/inboxes-cig/bastion/internal/siteaccess"
	"github.com/inboxes-cig/bastion/internal/wafaudit"
	"github.com/inboxes-cig/bastion/internal/web"
	"gorm.io/gorm"
)

type Deps struct {
	DB                   *gorm.DB
	JWTSecret            string
	SessionSecret        string
	Certs                *cert.Manager
	CrowdSec             *crowdsec.Client
	Log                  *accesslog.Logger
	AdminHosts           []string
	IPList               *iplist.List
	External             *extblocklist.Manager
	Cache                *cache.Cache
	Access               *siteaccess.Cache
	CORSOrigins          []string
	AllowPrivateUpstream bool
	AllowedUpstreamHosts []string
	AdminAccess          *adminaccess.Cache
	GeoIP                *geoip.Lookup
	APIKeys              *apikeys.Service
	Settings             *settings.Store
	Coraza               *corazaengine.Engine
	WAFLog               *wafaudit.Store
	Notifier             *certnotify.Service
	AutoBan              *autoban.Detector
	Trusted              *clientip.Trusted
	WorkerName           string
	DatabaseURL          string
	Version              string
	IsMaster             bool
	MasterAPI            string
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

func cors(origins []string) gin.HandlerFunc {
	allowed := map[string]bool{}
	for _, o := range origins {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}

func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.Logger())
	r.Use(securityHeaders())
	r.Use(cors(d.CORSOrigins))
	r.Use(audit.Middleware(d.DB, d.WorkerName))

	mfaKey := d.SessionSecret
	if mfaKey == "" {
		mfaKey = d.JWTSecret
	}
	authH := &AuthHandler{
		DB:        d.DB,
		JWTSecret: d.JWTSecret,
		MFAKey:    mfaKey,
		Limiter:   auth.NewLoginLimiter(3, 10*time.Minute, 10*time.Minute),
	}
	tenantH := &TenantHandler{DB: d.DB}
	userH := &UserHandler{DB: d.DB}
	roleH := &RoleHandler{DB: d.DB}
	certH := &CertHandler{DB: d.DB, Certs: d.Certs}
	acmeProvH := &ACMEProviderHandler{DB: d.DB, SecretKey: mfaKey}
	tmplH := &TemplateHandler{DB: d.DB, AllowPrivateUpstream: d.AllowPrivateUpstream, AllowedUpstreamHosts: d.AllowedUpstreamHosts}
	siteH := &SiteHandler{DB: d.DB, Cache: d.Cache, Version: d.Version, AllowPrivateUpstream: d.AllowPrivateUpstream, AllowedUpstreamHosts: d.AllowedUpstreamHosts}
	locH := &LocationHandler{DB: d.DB, Cache: d.Cache, AllowPrivateUpstream: d.AllowPrivateUpstream, AllowedUpstreamHosts: d.AllowedUpstreamHosts}
	geoipH := &GeoIPHandler{DB: d.DB}
	statsH := &StatsHandler{DB: d.DB, Log: d.Log}
	csH := &CrowdSecHandler{CS: d.CrowdSec}
	auditH := &AuditHandler{DB: d.DB}
	gaH := &GoodActorHandler{DB: d.DB, CS: d.CrowdSec}
	notifH := &NotificationHandler{DB: d.DB, Settings: d.Settings, Notifier: d.Notifier}
	badH := &BadBehaviorHandler{Settings: d.Settings, AutoBan: d.AutoBan}
	wafH := &WAFHandler{DB: d.DB, Settings: d.Settings, Engine: d.Coraza, Audit: d.WAFLog}
	botH := &BotHandler{}
	versionH := &VersionHandler{CachePath: "/var/lib/bastion/version_cache.json"}
	accessH := &SiteAccessHandler{DB: d.DB, Access: d.Access}
	adminH := &AdminHandler{DB: d.DB, AdminHosts: d.AdminHosts}
	adminSecH := &AdminSecurityHandler{DB: d.DB, Access: d.AdminAccess, GeoIP: d.GeoIP, Trusted: d.Trusted}
	apiKeyH := &APIKeyHandler{DB: d.DB, Keys: d.APIKeys, Trusted: d.Trusted}
	iplH := &IPListHandler{DB: d.DB, IPs: d.IPList}
	extH := &ExternalBlocklistHandler{DB: d.DB, Manager: d.External}
	cacheH := &CacheHandler{DB: d.DB, Cache: d.Cache}
	// Workers can read the master's aggregated logs through the master's
	// internal API. The same token/API-key auth is used; the internal listener
	// is bound to a private address and restricted by the firewall.
	var logProxy *httputil.ReverseProxy
	if d.MasterAPI != "" {
		if u, err := url.Parse(d.MasterAPI); err == nil && u.Scheme != "" && u.Host != "" {
			logProxy = httputil.NewSingleHostReverseProxy(u)
			logProxy.FlushInterval = -1
			orig := logProxy.Director
			logProxy.Director = func(req *http.Request) {
				orig(req)
				req.Host = u.Host
			}
		} else {
			log.Printf("api: invalid master_api %q", d.MasterAPI)
		}
	}
	backupH := &BackupHandler{Settings: d.Settings, DatabaseURL: d.DatabaseURL, Version: d.Version, IsMaster: d.IsMaster}
	workerH := &WorkerHandler{DB: d.DB, Current: d.WorkerName}

	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })

	v1 := r.Group("/api/v1")
	{
		v1.POST("/auth/login", authH.Login)
		v1.POST("/auth/refresh", authH.Refresh)
		v1.POST("/auth/login/mfa", authH.MFALogin)

		protected := v1.Group("")
		protected.Use(apiKeyAuthMiddleware(d.JWTSecret, d.APIKeys, d.Trusted))
		protected.Use(PasswordChangeGuard(d.DB))
		{
			protected.GET("/auth/me", authH.Me)
			protected.POST("/auth/change-password", authH.ChangePassword)
			protected.POST("/auth/logout", authH.Logout)
			protected.POST("/auth/mfa/setup", authH.MFASetup)
			protected.POST("/auth/mfa/enable", authH.MFAEnable)
			protected.POST("/auth/mfa/disable", authH.MFADisable)
			protected.GET("/stats", statsH.Get)
			protected.GET("/stats/sites", statsH.SiteStats)
			protected.GET("/stats/top", statsH.Top)
			protected.GET("/admin/info", adminH.Info)

			// Admin GUI access policy (superadmin only)
			protected.GET("/admin/ip-rules", auth.RequireRole("superadmin"), adminSecH.ListIPRules)
			protected.POST("/admin/ip-rules", auth.RequireRole("superadmin"), adminSecH.CreateIPRule)
			protected.PUT("/admin/ip-rules/:id", auth.RequireRole("superadmin"), adminSecH.UpdateIPRule)
			protected.DELETE("/admin/ip-rules/:id", auth.RequireRole("superadmin"), adminSecH.DeleteIPRule)
			protected.GET("/admin/geo", auth.RequireRole("superadmin"), adminSecH.GetGeo)
			protected.PUT("/admin/geo", auth.RequireRole("superadmin"), adminSecH.SetGeo)

			// API keys and the API IP allowlist
			protected.POST("/auth/api-keys", auth.RequireRole("superadmin", "tenant_admin"), apiKeyH.Create)
			protected.GET("/auth/api-keys", auth.RequireRole("superadmin", "tenant_admin"), apiKeyH.List)
			protected.DELETE("/auth/api-keys/:id", auth.RequireRole("superadmin", "tenant_admin"), apiKeyH.Delete)
			protected.GET("/admin/api-keys", auth.RequireRole("superadmin"), apiKeyH.AdminList)
			protected.GET("/admin/api-ip-rules", auth.RequireRole("superadmin"), apiKeyH.ListIPRules)
			protected.POST("/admin/api-ip-rules", auth.RequireRole("superadmin"), apiKeyH.CreateIPRule)
			protected.PUT("/admin/api-ip-rules/:id", auth.RequireRole("superadmin"), apiKeyH.UpdateIPRule)
			protected.DELETE("/admin/api-ip-rules/:id", auth.RequireRole("superadmin"), apiKeyH.DeleteIPRule)
			protected.GET("/admin/api-settings", auth.RequireRole("superadmin"), apiKeyH.GetSettings)
			protected.PUT("/admin/api-settings", auth.RequireRole("superadmin"), apiKeyH.SetSettings)

			// Local IP allow/deny lists
			protected.GET("/cache", cacheH.Get)
			protected.PUT("/cache/config", auth.RequireRole("superadmin"), cacheH.Update)
			protected.POST("/cache/clear", auth.RequireRole("superadmin", "tenant_admin"), cacheH.Clear)

			protected.GET("/settings/notifications", notifH.GetGlobal)
			protected.PUT("/settings/notifications", auth.RequireRole("superadmin"), notifH.UpdateGlobal)
			protected.POST("/settings/notifications/test", auth.RequireRole("superadmin"), notifH.Test)
			protected.POST("/settings/notifications/check", auth.RequireRole("superadmin"), notifH.Check)
			protected.GET("/settings/notifications/tenant", notifH.GetTenant)
			protected.PUT("/settings/notifications/tenant", auth.RequireRole("superadmin", "tenant_admin"), notifH.UpdateTenant)

			protected.GET("/settings/bad-behavior", auth.RequireRole("superadmin"), badH.Get)
			protected.PUT("/settings/bad-behavior", auth.RequireRole("superadmin"), badH.Update)

			// WAF engine settings and Coraza audit log
			protected.GET("/waf/settings", wafH.GetSettings)
			protected.PUT("/waf/settings", auth.RequireRole("superadmin"), wafH.UpdateSettings)
			protected.GET("/waf/audit", auth.RequireRole("superadmin"), wafH.ListAudit)
			protected.DELETE("/waf/audit", auth.RequireRole("superadmin"), wafH.ClearAudit)

			// Backup schedule and archives
			protected.GET("/settings/backup", auth.RequireRole("superadmin"), backupH.Get)
			protected.PUT("/settings/backup", auth.RequireRole("superadmin"), backupH.Update)
			protected.GET("/admin/backups", auth.RequireRole("superadmin"), backupH.List)
			protected.POST("/admin/backups/run", auth.RequireRole("superadmin"), backupH.Run)

			// Worker registry (shared database)
			protected.GET("/admin/workers", auth.RequireRole("superadmin"), workerH.List)

			protected.GET("/bots", botH.List)

			protected.GET("/iplist", auth.RequireRole("superadmin"), iplH.List)
			protected.POST("/iplist", auth.RequireRole("superadmin"), iplH.Create)
			protected.PUT("/iplist/:id", auth.RequireRole("superadmin"), iplH.Update)
			protected.DELETE("/iplist/:id", auth.RequireRole("superadmin"), iplH.Delete)
			protected.GET("/external-blocklists", auth.RequireRole("superadmin"), extH.List)
			protected.PUT("/external-blocklists/:id", auth.RequireRole("superadmin"), extH.Update)
			protected.POST("/external-blocklists/:id/refresh", auth.RequireRole("superadmin"), extH.Refresh)
			if logProxy != nil {
				protected.GET("/logs", gin.WrapH(logProxy))
				protected.GET("/logs/stream", gin.WrapH(logProxy))
				protected.GET("/logs/files", gin.WrapH(logProxy))
				protected.GET("/logs/workers", gin.WrapH(logProxy))
			} else {
				protected.GET("/logs", statsH.Logs)
				protected.GET("/logs/stream", statsH.LogsStream)
				protected.GET("/logs/files", statsH.LogFiles)
				protected.GET("/logs/workers", statsH.LogWorkers)
			}

			protected.GET("/roles", roleH.List)

			protected.GET("/tenants", tenantH.List)
			protected.GET("/tenants/:id", tenantH.Get)
			protected.POST("/tenants", auth.RequireRole("superadmin"), tenantH.Create)
			protected.PUT("/tenants/:id", auth.RequireRole("superadmin"), tenantH.Update)
			protected.DELETE("/tenants/:id", auth.RequireRole("superadmin"), tenantH.Delete)

			protected.GET("/users", userH.List)
			protected.GET("/users/:id", userH.Get)
			protected.POST("/users", auth.RequireRole("superadmin", "tenant_admin"), userH.Create)
			protected.PUT("/users/:id", auth.RequireRole("superadmin", "tenant_admin"), userH.Update)
			protected.DELETE("/users/:id", auth.RequireRole("superadmin", "tenant_admin"), userH.Delete)

			protected.GET("/certificates", certH.List)
			protected.GET("/certificates/:id", certH.Get)
			protected.GET("/certificates/:id/csr", certH.DownloadCSR)
			protected.POST("/certificates", auth.RequireRole("superadmin", "tenant_admin"), certH.Upload)
			protected.POST("/certificates/issue", auth.RequireRole("superadmin", "tenant_admin"), certH.Issue)
			protected.POST("/certificates/self-signed", auth.RequireRole("superadmin", "tenant_admin"), certH.SelfSigned)
			protected.PUT("/certificates/:id", auth.RequireRole("superadmin", "tenant_admin"), certH.Update)
			protected.DELETE("/certificates/:id", auth.RequireRole("superadmin", "tenant_admin"), certH.Delete)
			protected.GET("/acme/providers", acmeProvH.List)
			protected.POST("/acme/providers", auth.RequireRole("superadmin"), acmeProvH.Create)
			protected.POST("/acme/providers/test", auth.RequireRole("superadmin"), acmeProvH.Test)
			protected.PUT("/acme/providers/:id", auth.RequireRole("superadmin"), acmeProvH.Update)
			protected.DELETE("/acme/providers/:id", auth.RequireRole("superadmin"), acmeProvH.Delete)

			protected.GET("/sites/:id/locations", locH.List)
			protected.POST("/sites/:id/locations", auth.RequireRole("superadmin", "tenant_admin"), locH.Create)
			protected.PUT("/sites/:id/locations/:lid", auth.RequireRole("superadmin", "tenant_admin"), locH.Update)
			protected.DELETE("/sites/:id/locations/:lid", auth.RequireRole("superadmin", "tenant_admin"), locH.Delete)

			protected.GET("/sites/:id/locations/:lid/users", accessH.ListUsers)
			protected.POST("/sites/:id/locations/:lid/users", auth.RequireRole("superadmin", "tenant_admin"), accessH.CreateUser)
			protected.PUT("/sites/:id/locations/:lid/users/:uid", auth.RequireRole("superadmin", "tenant_admin"), accessH.UpdateUser)
			protected.DELETE("/sites/:id/locations/:lid/users/:uid", auth.RequireRole("superadmin", "tenant_admin"), accessH.DeleteUser)
			protected.GET("/sites/:id/locations/:lid/ip-rules", accessH.ListIPRules)
			protected.POST("/sites/:id/locations/:lid/ip-rules", auth.RequireRole("superadmin", "tenant_admin"), accessH.CreateIPRule)
			protected.PUT("/sites/:id/locations/:lid/ip-rules/:rid", auth.RequireRole("superadmin", "tenant_admin"), accessH.UpdateIPRule)
			protected.DELETE("/sites/:id/locations/:lid/ip-rules/:rid", auth.RequireRole("superadmin", "tenant_admin"), accessH.DeleteIPRule)

			protected.GET("/sites/:id/users", accessH.ListUsers)
			protected.POST("/sites/:id/users", auth.RequireRole("superadmin", "tenant_admin"), accessH.CreateUser)
			protected.PUT("/sites/:id/users/:uid", auth.RequireRole("superadmin", "tenant_admin"), accessH.UpdateUser)
			protected.DELETE("/sites/:id/users/:uid", auth.RequireRole("superadmin", "tenant_admin"), accessH.DeleteUser)
			protected.GET("/sites/:id/ip-rules", accessH.ListIPRules)
			protected.POST("/sites/:id/ip-rules", auth.RequireRole("superadmin", "tenant_admin"), accessH.CreateIPRule)
			protected.PUT("/sites/:id/ip-rules/:rid", auth.RequireRole("superadmin", "tenant_admin"), accessH.UpdateIPRule)
			protected.DELETE("/sites/:id/ip-rules/:rid", auth.RequireRole("superadmin", "tenant_admin"), accessH.DeleteIPRule)

			protected.GET("/sites", siteH.List)
			protected.GET("/sites/:id", siteH.Get)
			protected.GET("/sites/:id/export", siteH.Export)
			protected.POST("/sites", auth.RequireRole("superadmin", "tenant_admin"), siteH.Create)
			protected.PUT("/sites/:id", auth.RequireRole("superadmin", "tenant_admin"), siteH.Update)
			protected.DELETE("/sites/:id", auth.RequireRole("superadmin", "tenant_admin"), siteH.Delete)

			// Templates
			protected.GET("/templates", tmplH.List)
			protected.GET("/templates/:id", tmplH.Get)
			protected.POST("/templates", auth.RequireRole("superadmin", "tenant_admin"), tmplH.Create)
			protected.POST("/templates/:id/copy", auth.RequireRole("superadmin", "tenant_admin"), tmplH.Copy)
			protected.PUT("/templates/:id", auth.RequireRole("superadmin", "tenant_admin"), tmplH.Update)
			protected.DELETE("/templates/:id", auth.RequireRole("superadmin", "tenant_admin"), tmplH.Delete)

			protected.GET("/geoip/countries", geoipH.Countries)

			// CrowdSec
			protected.GET("/crowdsec/status", csH.Status)
			protected.GET("/crowdsec/decisions", csH.Decisions)
			protected.POST("/crowdsec/decisions", auth.RequireRole("superadmin"), csH.Add)
			protected.DELETE("/crowdsec/decisions/:id", auth.RequireRole("superadmin"), csH.Delete)
			protected.GET("/crowdsec/alerts", csH.Alerts)
			protected.GET("/crowdsec/good-actors", gaH.List)
			protected.POST("/crowdsec/good-actors", auth.RequireRole("superadmin"), gaH.Create)
			protected.PUT("/crowdsec/good-actors/:id", auth.RequireRole("superadmin"), gaH.Update)
			protected.DELETE("/crowdsec/good-actors/:id", auth.RequireRole("superadmin"), gaH.Delete)

			protected.GET("/audit", auditH.List)
			protected.GET("/version", versionH.Get)
			protected.GET("/geoip/rules", geoipH.ListRules)
			protected.POST("/geoip/rules", auth.RequireRole("superadmin", "tenant_admin"), geoipH.CreateRule)
			protected.DELETE("/geoip/rules/:id", auth.RequireRole("superadmin", "tenant_admin"), geoipH.DeleteRule)
		}
	}

	// SPA fallback for frontend. Unknown API paths must be JSON 404s instead
	// of the SPA index, otherwise probes look like successful requests.
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if p == "/api" || strings.HasPrefix(p, "/api/") {
			NotFound(c, "not found")
			return
		}
		web.Handler().ServeHTTP(c.Writer, c.Request)
	})

	return r
}
