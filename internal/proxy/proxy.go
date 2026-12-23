package proxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/accesslog"
	"github.com/inboxes-cig/bastion/internal/adminaccess"
	"github.com/inboxes-cig/bastion/internal/autoban"
	"github.com/inboxes-cig/bastion/internal/bot"
	"github.com/inboxes-cig/bastion/internal/cache"
	"github.com/inboxes-cig/bastion/internal/cert"
	"github.com/inboxes-cig/bastion/internal/clientip"
	"github.com/inboxes-cig/bastion/internal/corazaengine"
	"github.com/inboxes-cig/bastion/internal/crowdsec"
	"github.com/inboxes-cig/bastion/internal/customfilter"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/extblocklist"
	"github.com/inboxes-cig/bastion/internal/geoip"
	"github.com/inboxes-cig/bastion/internal/httpheaders"
	"github.com/inboxes-cig/bastion/internal/iplist"
	"github.com/inboxes-cig/bastion/internal/netguard"
	"github.com/inboxes-cig/bastion/internal/ratelimit"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/inboxes-cig/bastion/internal/siteaccess"
	"github.com/inboxes-cig/bastion/internal/traffic"
	"github.com/inboxes-cig/bastion/internal/waf"
	"github.com/inboxes-cig/bastion/internal/wafaudit"
	"github.com/inboxes-cig/bastion/internal/web"
	"github.com/quic-go/quic-go/http3"
	"gorm.io/gorm"
)

type Server struct {
	DB                   *gorm.DB
	Certs                *cert.Manager
	GeoIP                *geoip.Lookup
	CrowdSec             *crowdsec.Client
	Log                  *accesslog.Logger
	IPList               *iplist.List
	External             *extblocklist.Manager
	Filters              *customfilter.Cache
	RateLimiter          *ratelimit.Limiter
	Cache                *cache.Cache
	HTTP3Enabled         bool
	Access               *siteaccess.Cache
	Lockout              *siteaccess.Lockout
	AutoBan              *autoban.Detector
	Bots                 *bot.Verifier
	Trusted              *clientip.Trusted
	AdminAccess          *adminaccess.Cache
	InsecureTransport    *http.Transport
	HTTPAddr             string
	HTTPSAddr            string
	AdminHosts           map[string]bool
	AllowPrivateUpstream bool
	AllowedUpstreamHosts []string
	WAFScanBodyKB        int
	Settings             *settings.Store
	Coraza               *corazaengine.Engine
	WAFLog               *wafaudit.Store

	tenantMu     sync.Mutex
	tenantAllows map[uuid.UUID]tenantAllowEntry

	h2Mu    sync.Mutex
	h2Cache map[string]h2CacheEntry

	sniMu         sync.Mutex
	sniTransports map[string]*http.Transport
}

type h2CacheEntry struct {
	enabled bool
	at      time.Time
}

type tenantAllowEntry struct {
	hosts []string
	at    time.Time
}

// tenantAllowedHosts returns the upstream allowlist of a tenant, cached for
// 60 seconds so policy edits take effect without a restart. The tenant list is
// the primary place to maintain private upstream permissions.
func (s *Server) tenantAllowedHosts(id uuid.UUID) []string {
	if id == uuid.Nil {
		return nil
	}
	s.tenantMu.Lock()
	if s.tenantAllows == nil {
		s.tenantAllows = map[uuid.UUID]tenantAllowEntry{}
	}
	e, ok := s.tenantAllows[id]
	s.tenantMu.Unlock()
	if ok && time.Since(e.at) < 60*time.Second {
		return e.hosts
	}
	var t db.Tenant
	hosts := []string{}
	if err := s.DB.Select("id, allowed_upstream_hosts").First(&t, "id = ?", id).Error; err == nil {
		hosts = append(hosts, t.AllowedUpstreamHosts...)
	}
	s.tenantMu.Lock()
	s.tenantAllows[id] = tenantAllowEntry{hosts: hosts, at: time.Now()}
	s.tenantMu.Unlock()
	return hosts
}

func NewServer(db *gorm.DB, cm *cert.Manager, g *geoip.Lookup, cs *crowdsec.Client, lg *accesslog.Logger, il *iplist.List, rl *ratelimit.Limiter, ca *cache.Cache, httpAddr, httpsAddr string, adminHosts []string) *Server {
	ah := map[string]bool{}
	for _, h := range adminHosts {
		ah[strings.ToLower(h)] = true
	}
	base, _ := http.DefaultTransport.(*http.Transport)
	if base == nil {
		base = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	insecure := base.Clone()
	insecure.TLSClientConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}
	return &Server{DB: db, Certs: cm, GeoIP: g, CrowdSec: cs, Log: lg, IPList: il, Filters: customfilter.NewCache(), RateLimiter: rl, Cache: ca, Bots: bot.NewVerifier(), InsecureTransport: insecure, HTTPAddr: httpAddr, HTTPSAddr: httpsAddr, AdminHosts: ah}
}

// statusRecorder captures status code and bytes for access logging while
// preserving Flusher/Hijacker support for streaming and WebSocket upgrades.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := r.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijacking not supported")
}

// teeWriter streams the response to the client while buffering it (up to max)
// so a complete, cacheable response can be stored afterwards.
type teeWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	buf         bytes.Buffer
	max         int
	overflow    bool
}

func (t *teeWriter) WriteHeader(code int) {
	if !t.wroteHeader {
		t.status = code
		t.wroteHeader = true
	}
	t.ResponseWriter.WriteHeader(code)
}

func (t *teeWriter) Write(b []byte) (int, error) {
	if !t.wroteHeader {
		t.status = http.StatusOK
		t.wroteHeader = true
	}
	if !t.overflow {
		if t.buf.Len()+len(b) > t.max {
			t.overflow = true
		} else {
			t.buf.Write(b)
		}
	}
	return t.ResponseWriter.Write(b)
}

func (t *teeWriter) Flush() {
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (t *teeWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := t.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijacking not supported")
}

func (s *Server) isAdminHost(host string) bool {
	h := strings.ToLower(strings.SplitN(host, ":", 2)[0])
	if s.AdminHosts[h] {
		return true
	}
	if net.ParseIP(h) != nil {
		return true
	}
	return false
}

func (s *Server) findSite(host string) (*db.Site, error) {
	h := strings.ToLower(strings.SplitN(host, ":", 2)[0])
	var sites []db.Site
	if err := s.DB.Preload("Locations").Find(&sites).Error; err != nil {
		return nil, err
	}
	for i := range sites {
		if strings.ToLower(sites[i].Domain) == h {
			return &sites[i], nil
		}
		for _, d := range sites[i].ExtraDomains {
			if strings.ToLower(d) == h {
				return &sites[i], nil
			}
		}
	}
	return nil, gorm.ErrRecordNotFound
}

// matchLocation returns the enabled location with the longest prefix that
// matches the request path. Prefixes match whole path segments: /api matches
// /api and /api/v1, but not /apix.
func matchLocation(locs []db.SiteLocation, requestPath string) *db.SiteLocation {
	if requestPath == "" {
		requestPath = "/"
	}
	var best *db.SiteLocation
	bestLen := -1
	for i := range locs {
		l := &locs[i]
		if !l.Enabled {
			continue
		}
		prefix, err := normalizeLocationPrefix(l.PathPrefix)
		if err != nil || prefix == "" {
			continue
		}
		if prefix != "/" && requestPath != prefix && !strings.HasPrefix(requestPath, prefix+"/") {
			continue
		}
		if len(prefix) > bestLen {
			best = l
			bestLen = len(prefix)
		}
	}
	return best
}

// normalizeLocationPrefix is a light-weight version of the API validation so
// the proxy also handles rows written before validation existed.
func normalizeLocationPrefix(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", nil
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = strings.TrimSuffix(p, "/")
	}
	return p, nil
}

func remoteIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) clientIP(r *http.Request) string {
	return clientip.Client(r.RemoteAddr, r.Header, s.Trusted)
}

// statusSilentBlock is the nginx-style "closed without response" marker. It is
// only recorded in the access log; no 444 status line is ever sent to clients.
const statusSilentBlock = 444

func loggedRequestURI(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	if uri := r.URL.RequestURI(); uri != "" {
		return uri
	}
	return r.URL.Path
}

func requestHostname(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return strings.TrimSuffix(host, ".")
}

// transportWithSNI clones the base transport and overrides the TLS server name
// for one request. Cloning keeps the shared transport (and its connection pool)
// untouched when different sites need different SNI values.
func transportWithSNI(base *http.Transport, sni string) *http.Transport {
	if base == nil || sni == "" {
		return nil
	}
	tr := base.Clone()
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{}
	}
	tr.TLSClientConfig.ServerName = sni
	return tr
}

// transportForSNI caches one cloned transport per SNI value. Reusing the
// transport keeps upstream connections pooled; separate transports also avoid
// sharing a connection between two sites that resolve to the same upstream.
func (s *Server) transportForSNI(base *http.Transport, sni string, insecure bool) *http.Transport {
	key := sni
	if insecure {
		key = "insecure|" + sni
	}
	s.sniMu.Lock()
	defer s.sniMu.Unlock()
	if s.sniTransports == nil {
		s.sniTransports = map[string]*http.Transport{}
	}
	if tr := s.sniTransports[key]; tr != nil {
		return tr
	}
	tr := transportWithSNI(base, sni)
	if tr == nil {
		return nil
	}
	s.sniTransports[key] = tr
	return tr
}

func silentBlock(w http.ResponseWriter) {
	if sr, ok := w.(*statusRecorder); ok {
		sr.status = statusSilentBlock
	}
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			_ = conn.Close()
			return
		}
	}
	// HTTP/2 (and other protocols without hijacking) cannot drop a single
	// response by closing the TCP connection without affecting other streams.
	// ErrAbortHandler makes net/http abort this stream without sending headers.
	panic(http.ErrAbortHandler)
}

func (s *Server) wafConfig() settings.WAFConfig {
	if s.Settings == nil {
		return settings.WAFConfig{Engine: "regex"}
	}
	cfg := s.Settings.Get().Security.WAF
	if cfg.Engine == "" {
		cfg.Engine = "regex"
	}
	return cfg
}

func effectiveWAFEngine(loc *db.SiteLocation, site *db.Site, global string) string {
	if loc != nil && loc.WAFEngine != "" && !strings.EqualFold(loc.WAFEngine, "inherit") {
		return strings.ToLower(loc.WAFEngine)
	}
	if site != nil && site.WAFEngine != "" && !strings.EqualFold(site.WAFEngine, "inherit") {
		return strings.ToLower(site.WAFEngine)
	}
	if global == "" {
		return "regex"
	}
	return strings.ToLower(global)
}

// processCoraza runs the request through the embedded Coraza/CRS engine,
// stores matched rules in the dedicated audit log and blocks the request with
// a silent 444 when the site is in block mode and the engine interrupted it.
func (s *Server) processCoraza(w http.ResponseWriter, r *http.Request, site *db.Site, entry *accesslog.Entry, wafMode string, cfg settings.WAFConfig) bool {
	block := wafMode == "block"
	res := s.Coraza.Process(r, entry.ClientIP, block)
	action := "audit"
	if block && res.Interrupted {
		action = "block"
	}
	if cfg.AuditLogEnabled() && s.WAFLog != nil && len(res.Matches) > 0 {
		siteID := site.ID
		for _, m := range res.Matches {
			s.WAFLog.Record(wafaudit.Entry{
				Time:          time.Now(),
				SiteID:        &siteID,
				Domain:        entry.Domain,
				ClientIP:      entry.ClientIP,
				Country:       entry.Country,
				Method:        r.Method,
				Path:          entry.Path,
				UserAgent:     r.UserAgent(),
				TransactionID: res.TransactionID,
				RuleID:        m.RuleID,
				Message:       m.Message,
				Data:          m.Data,
				Severity:      m.Severity,
				Tags:          m.Tags,
				Phase:         m.Phase,
				Action:        action,
				Status:        res.Status,
			})
		}
	}
	if block && res.Interrupted {
		entry.Blocked = true
		entry.BlockReason = "waf_coraza"
		ruleID := ""
		if len(res.Matches) > 0 {
			ruleID = res.Matches[0].RuleID
		}
		log.Printf("coraza: block rule=%s host=%s ip=%s path=%s", ruleID, entry.Host, entry.ClientIP, entry.Path)
		silentBlock(w)
		return true
	}
	return false
}

// denyAdmin answers blocked admin requests. API clients still get a JSON 403
// so tooling can report the reason; GUI/document requests are dropped
// silently (444) without an error page that reveals the admin interface or
// the block reason.
func denyAdmin(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"admin access denied"}`))
		return
	}
	silentBlock(w)
}

func (s *Server) proxyHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusRecorder{ResponseWriter: w, status: 200}
	skipLog := false

	entry := accesslog.Entry{
		Time:      start,
		ClientIP:  s.clientIP(r),
		Host:      r.Host,
		Method:    r.Method,
		Path:      loggedRequestURI(r),
		UserAgent: r.UserAgent(),
		Referer:   r.Referer(),
		Proto:     r.Proto,
	}
	allowed := false
	siteAllowedForBan := false
	botExempted := false
	botGeoExempted := false
	peerIP := remoteIP(r)
	incomingForwarded := (r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "") && s.Trusted.IsTrusted(peerIP)
	defer func() {
		entry.Status = sw.status
		entry.Bytes = sw.bytes
		entry.DurationMs = time.Since(start).Milliseconds()
		if !skipLog && s.Log != nil {
			s.Log.Record(entry)
		}
		if s.AutoBan != nil && !skipLog {
			if entry.Admin {
				// Admin hosts are normally exempt from IP blocks to avoid
				// locking out operators, but unauthenticated probes should
				// still feed the detector. Use the real peer IP and skip
				// spoofable forwarding headers.
				if !incomingForwarded && r.Header.Get("Authorization") == "" &&
					(s.IPList == nil || !s.IPList.IsAllowed(peerIP)) {
					s.AutoBan.Observe(peerIP, entry.Status, false, false)
				}
			} else if !allowed && !siteAllowedForBan && !botExempted {
				s.AutoBan.Observe(entry.ClientIP, entry.Status, false, false)
			}
		}
	}()

	host := r.Host

	// Admin host: GUI + API (logged, but excluded from site statistics)
	if s.isAdminHost(host) {
		entry.Domain = "(admin)"
		entry.Admin = true
		if s.IPList != nil && s.IPList.IsAutoBanned(peerIP) {
			entry.Blocked = true
			entry.BlockReason = "auto_ban"
			silentBlock(sw)
			return
		}
		if s.AdminAccess != nil {
			if ok, reason := s.AdminAccess.Check(entry.ClientIP, s.GeoIP); !ok {
				entry.Blocked = true
				entry.BlockReason = reason
				denyAdmin(sw, r)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/healthz" || r.URL.Path == "/favicon.svg" || strings.HasPrefix(r.URL.Path, "/icons") {
			skipLog = true
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
			// Trustworthy client IP for the API IP allowlist: overwrite any
			// client-supplied values with the resolved client address. The
			// inner API trusts X-Real-IP only from loopback/trusted proxies.
			clientAddr := entry.ClientIP
			if clientAddr == "" {
				clientAddr = remoteIP(r)
			}
			r.Header.Set("X-Real-IP", clientAddr)
			r.Header.Set("X-Forwarded-For", clientAddr)
			upstream, _ := url.Parse("http://127.0.0.1:8080")
			rp := httputil.NewSingleHostReverseProxy(upstream)
			rp.ServeHTTP(sw, r)
			return
		}
		web.Handler().ServeHTTP(sw, r)
		return
	}

	// resolve country for stats / ranking (GeoIP db lookup)
	if s.GeoIP != nil {
		if cc, err := s.GeoIP.CountryCode(entry.ClientIP); err == nil {
			entry.Country = cc
		}
	}

	if s.IPList != nil {
		if s.IPList.IsDenied(entry.ClientIP) {
			entry.Blocked = true
			if s.IPList.IsAutoBanned(entry.ClientIP) {
				entry.BlockReason = "auto_ban"
			} else {
				entry.BlockReason = "blacklist"
			}
			silentBlock(sw)
			return
		}
		allowed = s.IPList.IsAllowed(entry.ClientIP)
	}

	// External blocklists are checked after the manual allowlist so an
	// operator can override a false positive without disabling the whole feed.
	if !allowed && s.External != nil {
		if slug, ok := s.External.Match(entry.ClientIP); ok {
			entry.Blocked = true
			entry.BlockReason = "external:" + slug
			silentBlock(sw)
			return
		}
	}

	// CrowdSec ban check (before any upstream contact)
	if !allowed && s.CrowdSec != nil && s.CrowdSec.IsBanned(entry.ClientIP) {
		entry.Blocked = true
		entry.BlockReason = "crowdsec"
		silentBlock(sw)
		return
	}

	site, err := s.findSite(host)
	if err != nil {
		entry.Domain = "(unknown)"
		entry.BlockReason = "unknown_site"
		sw.WriteHeader(http.StatusBadGateway)
		return
	}
	entry.SiteID = site.ID.String()
	entry.Domain = site.Domain

	if !site.Enabled {
		entry.Blocked = true
		entry.BlockReason = "site_disabled"
		silentBlock(sw)
		return
	}

	// Resolve template
	var tmpl *db.SiteTemplate
	if site.TemplateID != nil {
		var t db.SiteTemplate
		if err := s.DB.First(&t, "id = ?", *site.TemplateID).Error; err == nil {
			tmpl = &t
		}
	}

	// Resolve the best matching path location (longest prefix wins). A zero
	// value means "no location", so all overrides are nil and inherit.
	loc := &db.SiteLocation{}
	if l := matchLocation(site.Locations, r.URL.Path); l != nil {
		loc = l
	}
	if s.Access != nil {
		ipData := s.Access.Get(site.ID.String())
		if loc.PathPrefix != "" && loc.IPRulesMode == "own" {
			ipData = s.Access.GetLocation(site.ID.String(), loc.ID.String())
		}
		siteAllowedForBan = ipData.Allowed(entry.ClientIP)
	}

	// Effective response options (site overrides, inherited from the template).
	var tplHSTS, tplWS, tplCompression *bool
	var tplHSTSMaxAge, tplMaxBody *int
	if tmpl != nil {
		tplHSTS = tmpl.HSTSEnabled
		tplHSTSMaxAge = tmpl.HSTSMaxAge
		tplWS = tmpl.WebSocketEnabled
		tplCompression = tmpl.CompressionEnabled
		tplMaxBody = tmpl.MaxBodySizeMB
	}
	hstsEnabled := effBool(site.HSTSEnabled, tplHSTS, false)
	hstsMaxAge := effInt(site.HSTSMaxAge, tplHSTSMaxAge, 31536000)
	if hstsMaxAge <= 0 {
		hstsMaxAge = 31536000
	}
	hstsHeader := ""
	if hstsEnabled {
		hstsHeader = fmt.Sprintf("max-age=%d", hstsMaxAge)
		if r.TLS != nil {
			sw.Header().Set("Strict-Transport-Security", hstsHeader)
		}
	}
	compressionEnabled := effBool(site.CompressionEnabled, tplCompression, false)
	websocketEnabled := effBool(site.WebSocketEnabled, tplWS, true)
	maxBodyMB := effInt(site.MaxBodySizeMB, tplMaxBody, 0)
	wafMode := "off"
	if loc.WAFMode != nil {
		wafMode = *loc.WAFMode
	} else if site.WAFMode != nil {
		wafMode = *site.WAFMode
	} else if tmpl != nil && tmpl.WAFMode != nil {
		wafMode = *tmpl.WAFMode
	}
	wafMode = strings.ToLower(strings.TrimSpace(wafMode))
	if wafMode != "audit" && wafMode != "block" {
		wafMode = "off"
	}
	customHeaders := site.CustomHeaders
	if customHeaders == nil && tmpl != nil {
		customHeaders = tmpl.CustomHeaders
	}
	httpheaders.Apply(sw.Header(), customHeaders)

	var filterRules []db.CustomFilter
	if loc.CustomFilters != nil {
		filterRules = loc.CustomFilters
	} else if site.CustomFilters != nil {
		filterRules = site.CustomFilters
	} else if tmpl != nil {
		filterRules = tmpl.CustomFilters
	}
	// Custom filters are explicit site rules, but the global allowlist stays
	// the highest-priority escape hatch.
	if !allowed && len(filterRules) > 0 {
		if set := s.Filters.Get(filterRules); set != nil {
			if rule, ok := set.Match(r.UserAgent(), r.URL.Path, r.Method); ok {
				entry.BlockReason = "filter:" + rule.Name
				log.Printf("custom filter: match=%q action=%s host=%s ip=%s path=%s", rule.Name, rule.Action, entry.Host, entry.ClientIP, entry.Path)
				if rule.Action != "log" {
					entry.Blocked = true
					silentBlock(sw)
					return
				}
			}
		}
	}

	// Upstream responses are copied into the same header map; clear the early
	// values first so ModifyResponse/Add do not produce duplicates.
	clearInjected := func() {
		if hstsHeader != "" {
			sw.Header().Del("Strict-Transport-Security")
		}
		for k := range customHeaders {
			sw.Header().Del(k)
		}
	}

	// WebSocket upgrades can be disabled per site (default: allowed).
	if isWebSocketUpgrade(r) && !websocketEnabled {
		entry.Blocked = true
		entry.BlockReason = "websocket_disabled"
		sw.WriteHeader(http.StatusForbidden)
		return
	}

	// Request body limit (MB, 0 = unlimited). Content-Length is rejected up
	// front; chunked bodies are capped while they are streamed upstream.
	if maxBodyMB > 0 {
		limit := int64(maxBodyMB) * 1024 * 1024
		if r.ContentLength > limit {
			entry.Blocked = true
			entry.BlockReason = "body_too_large"
			sw.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(sw, r.Body, limit)
	}

	// Opt-in baseline WAF for common XSS/SQLi payloads. Audit mode only
	// records the match; block mode closes the request silently.
	if wafMode != "off" {
		wafCfg := s.wafConfig()
		engineName := effectiveWAFEngine(loc, site, wafCfg.Engine)
		if engineName == "coraza" && s.Coraza != nil && s.Coraza.Ready() {
			if s.processCoraza(sw, r, site, &entry, wafMode, wafCfg) {
				return
			}
		} else {
			scanKB := s.WAFScanBodyKB
			if scanKB <= 0 {
				scanKB = 64
			}
			if m := waf.InspectRequest(r, scanKB*1024); m.Rule != "" {
				entry.BlockReason = "waf_" + m.Category
				log.Printf("waf: match rule=%s category=%s mode=%s host=%s ip=%s path=%s", m.Rule, m.Category, wafMode, entry.Host, entry.ClientIP, entry.Path)
				if wafMode == "block" {
					entry.Blocked = true
					silentBlock(sw)
					return
				}
			}
		}
	}

	// Bot policy (location overrides site, then template). Allowlisted bots
	// can be exempted from rate limiting, bad-behavior counting and GeoIP.
	if !allowed {
		var tplBotMode string
		var tplBotAllow, tplBotBlock []string
		var tplBotVerify, tplBotExempt, tplBotGeoExempt *bool
		if tmpl != nil {
			tplBotMode = tmpl.BotMode
			tplBotAllow = tmpl.BotAllow
			tplBotBlock = tmpl.BotBlock
			tplBotVerify = tmpl.BotVerify
			tplBotExempt = tmpl.BotExempt
			tplBotGeoExempt = tmpl.BotGeoExempt
		}
		policy := bot.EffectivePolicy(
			loc.BotMode, loc.BotAllow, loc.BotBlock, loc.BotVerify, loc.BotExempt, loc.BotGeoExempt,
			site.BotMode, site.BotAllow, site.BotBlock, site.BotVerify, site.BotExempt, site.BotGeoExempt,
			tplBotMode, tplBotAllow, tplBotBlock, tplBotVerify, tplBotExempt, tplBotGeoExempt,
		)
		var tplCustomMode string
		var tplCustom []db.CustomBot
		if tmpl != nil {
			tplCustomMode = tmpl.CustomBotsMode
			tplCustom = tmpl.CustomBots
		}
		customBots := bot.EffectiveCustomBots(
			loc.CustomBotsMode, loc.CustomBots,
			site.CustomBotsMode, site.CustomBots,
			tplCustomMode, tplCustom,
		)
		if custom := bot.MatchCustom(customBots, r.UserAgent()); custom != nil {
			if custom.Action == "block" {
				entry.Blocked = true
				entry.BlockReason = "bot_block"
				log.Printf("bot: block=custom rule=%q host=%s ip=%s", custom.Name, entry.Host, entry.ClientIP)
				silentBlock(sw)
				return
			}
			if policy.Exempt {
				botExempted = true
			}
			if policy.GeoExempt {
				botGeoExempted = true
			}
		} else if info := bot.DetectOrUnknown(r.UserAgent()); info != nil {
			allowListed := bot.Contains(policy.Allow, info.ID)
			blockReason := ""
			switch policy.Mode {
			case "allowlist":
				if !allowListed {
					blockReason = "bot_block"
				}
			case "blocklist":
				if bot.Contains(policy.Block, info.ID) {
					blockReason = "bot_block"
				}
			}
			verification := bot.Unknown
			if policy.Verify && allowListed && len(info.VerifyDomains) > 0 {
				if s.Bots == nil {
					s.Bots = bot.NewVerifier()
				}
				verification = s.Bots.Verify(entry.ClientIP, info)
				if verification == bot.Spoofed && policy.Mode != "off" {
					blockReason = "bot_spoof"
				}
			}
			if blockReason != "" {
				entry.Blocked = true
				entry.BlockReason = blockReason
				botName := info.ID
				if botName == "" {
					botName = info.Name
				}
				log.Printf("bot: block=%s bot=%s host=%s ip=%s", blockReason, botName, entry.Host, entry.ClientIP)
				silentBlock(sw)
				return
			}
			if policy.Exempt && allowListed && verification != bot.Spoofed {
				botExempted = true
			}
			if policy.GeoExempt && allowListed && verification != bot.Spoofed {
				botGeoExempted = true
			}
		}
	}

	// Maintenance mode is shown to everyone except the global and site IP
	// allowlists. Security blocks above still take precedence.
	if site.MaintenanceEnabled && !allowed {
		if !siteAllowedForBan {
			retry := site.MaintenanceRetryAfter
			if retry <= 0 {
				retry = 3600
			}
			entry.BlockReason = "maintenance"
			sw.Header().Set("Retry-After", strconv.Itoa(retry))
			sw.Header().Set("Cache-Control", "no-store")
			sw.Header().Set("Content-Type", "text/html; charset=utf-8")
			sw.WriteHeader(http.StatusServiceUnavailable)
			_, _ = sw.Write([]byte(traffic.MaintenanceHTML(site.Domain, site.MaintenancePage, retry)))
			return
		}
	}

	// Effective HTTP method allowlist (location overrides site, then template).
	var tplMethodsMode string
	var tplMethods []string
	if tmpl != nil {
		tplMethodsMode = tmpl.MethodsMode
		tplMethods = tmpl.AllowedMethods
	}
	methodsMode, allowedMethods := traffic.EffectiveMethods(
		loc.MethodsMode, loc.AllowedMethods,
		site.MethodsMode, site.AllowedMethods,
		tplMethodsMode, tplMethods,
	)
	if ok, allow := traffic.Allowed(r.Method, methodsMode, allowedMethods); !ok {
		entry.BlockReason = "method_not_allowed"
		sw.Header().Set("Allow", strings.Join(allow, ", "))
		sw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// Redirects (location rules replace site rules when a location matches).
	redirects := site.Redirects
	if loc.Redirects != nil {
		redirects = loc.Redirects
	}
	if rule := traffic.MatchRedirect(redirects, r.URL.Path); rule != nil {
		target := traffic.RedirectLocation(*rule, r.URL.Path, r.URL.RawQuery)
		if target != "" {
			status := rule.Status
			switch status {
			case 301, 302, 307, 308:
			default:
				status = 301
			}
			entry.BlockReason = "redirect"
			http.Redirect(sw, r, target, status)
			return
		}
	}

	// Per-site/location access control (IP allow/deny + Basic Auth)
	if s.Access != nil {
		siteData := s.Access.Get(site.ID.String())
		authData := siteData
		ipData := siteData
		hasLocation := loc.PathPrefix != ""
		if hasLocation {
			if loc.AuthUsersMode == "own" {
				authData = s.Access.GetLocation(site.ID.String(), loc.ID.String())
			}
			if loc.IPRulesMode == "own" {
				ipData = s.Access.GetLocation(site.ID.String(), loc.ID.String())
			}
		}
		if ipData.Denied(entry.ClientIP) {
			entry.Blocked = true
			if hasLocation && loc.IPRulesMode == "own" {
				entry.BlockReason = "location_blacklist"
			} else {
				entry.BlockReason = "site_blacklist"
			}
			silentBlock(sw)
			return
		}
		authEnabled := false
		if loc.AuthEnabled != nil {
			authEnabled = *loc.AuthEnabled
		} else if site.AuthEnabled != nil {
			authEnabled = *site.AuthEnabled
		} else if tmpl != nil && tmpl.AuthEnabled != nil {
			authEnabled = *tmpl.AuthEnabled
		}
		if authEnabled {
			// Only the effective allow list bypasses the login; the global
			// whitelist does NOT.
			ipAllowed := ipData.Allowed(entry.ClientIP)
			if !ipAllowed {
				key := site.ID.String() + "|" + entry.ClientIP
				if hasLocation {
					key = site.ID.String() + "|" + loc.ID.String() + "|" + entry.ClientIP
				}
				if s.Lockout != nil && s.Lockout.Locked(key) {
					entry.Blocked = true
					entry.BlockReason = "site_auth_locked"
					sw.Header().Set("Retry-After", "300")
					sw.WriteHeader(http.StatusTooManyRequests)
					return
				}
				user, pass, ok := r.BasicAuth()
				if !ok || !authData.Validate(user, pass) {
					if s.Lockout != nil {
						s.Lockout.Fail(key)
					}
					entry.Blocked = true
					entry.BlockReason = "site_auth"
					sw.Header().Set("WWW-Authenticate", `Basic realm="Protected"`)
					sw.WriteHeader(http.StatusUnauthorized)
					return
				}
				if s.Lockout != nil {
					s.Lockout.Reset(key)
				}
			}
		}
	}

	// Effective upstream URL
	upstreamURL := ""
	if loc.UpstreamURL != nil {
		upstreamURL = *loc.UpstreamURL
	} else if site.UpstreamURL != nil {
		upstreamURL = *site.UpstreamURL
	} else if tmpl != nil && tmpl.UpstreamURL != nil {
		upstreamURL = *tmpl.UpstreamURL
	}
	upstreamHost := ""
	if loc.UpstreamHost != nil {
		upstreamHost = *loc.UpstreamHost
	} else if site.UpstreamHost != nil {
		upstreamHost = *site.UpstreamHost
	} else if tmpl != nil && tmpl.UpstreamHost != nil {
		upstreamHost = *tmpl.UpstreamHost
	}

	// Strict backends (e.g. Apache with SSLPolicy secure) require the TLS SNI
	// to match the HTTP Host. For sites with aliases, use the requested host
	// rather than a fixed value.
	upstreamSNIFromHost := false
	if loc.UpstreamSNIFromHost != nil {
		upstreamSNIFromHost = *loc.UpstreamSNIFromHost
	} else if site.UpstreamSNIFromHost != nil {
		upstreamSNIFromHost = *site.UpstreamSNIFromHost
	} else if tmpl != nil && tmpl.UpstreamSNIFromHost != nil {
		upstreamSNIFromHost = *tmpl.UpstreamSNIFromHost
	}

	// Optionally follow the client's scheme: HTTP requests go to http://,
	// HTTPS requests go to https:// for the backend. Host, port and path from
	// the configured upstream URL are preserved.
	upstreamAutoScheme := false
	if loc.UpstreamAutoScheme != nil {
		upstreamAutoScheme = *loc.UpstreamAutoScheme
	} else if site.UpstreamAutoScheme != nil {
		upstreamAutoScheme = *site.UpstreamAutoScheme
	} else if tmpl != nil && tmpl.UpstreamAutoScheme != nil {
		upstreamAutoScheme = *tmpl.UpstreamAutoScheme
	}

	if upstreamURL == "" {
		entry.BlockReason = "no_upstream"
		sw.WriteHeader(http.StatusBadGateway)
		return
	}

	// GeoIP filter (effective)
	geoEnabled := false
	if loc.GeoIPEnabled != nil {
		geoEnabled = *loc.GeoIPEnabled
	} else if site.GeoIPEnabled != nil {
		geoEnabled = *site.GeoIPEnabled
	} else if tmpl != nil && tmpl.GeoIPEnabled != nil {
		geoEnabled = *tmpl.GeoIPEnabled
	}
	if !allowed && geoEnabled && s.GeoIP != nil {
		blocked := false
		cc := entry.Country
		if cc != "" {
			mode := "block"
			if loc.GeoIPMode != nil {
				mode = *loc.GeoIPMode
			} else if site.GeoIPMode != nil {
				mode = *site.GeoIPMode
			} else if tmpl != nil && tmpl.GeoIPMode != nil {
				mode = *tmpl.GeoIPMode
			}
			var countries []string
			if loc.GeoIPCountries != nil {
				countries = loc.GeoIPCountries
			} else if site.GeoIPCountries != nil {
				countries = site.GeoIPCountries
			} else if tmpl != nil {
				countries = tmpl.GeoIPCountries
			}
			blocked = geoCountryBlocked(mode, countries, cc)
		}
		if !blocked && !botGeoExempted {
			blocked = geoip.EvaluateRules(s.DB, s.GeoIP, entry.ClientIP, site.TenantID.String(), site.ID.String())
		}
		if shouldBlockGeoIP(blocked, botGeoExempted) {
			entry.Blocked = true
			entry.BlockReason = "geoip"
			if entry.Country != "" {
				entry.BlockReason = "geoip (" + entry.Country + ")"
			}
			silentBlock(sw)
			return
		}
	}

	// Rate limiting (effective from site/template)
	if !allowed && !botExempted && s.RateLimiter != nil {
		rps := 0
		if loc.RateLimitRPS != nil {
			rps = *loc.RateLimitRPS
		} else if site.RateLimitRPS != nil {
			rps = *site.RateLimitRPS
		} else if tmpl != nil && tmpl.RateLimitRPS != nil {
			rps = *tmpl.RateLimitRPS
		}
		burst := 0
		if loc.RateLimitBurst != nil {
			burst = *loc.RateLimitBurst
		} else if site.RateLimitBurst != nil {
			burst = *site.RateLimitBurst
		} else if tmpl != nil && tmpl.RateLimitBurst != nil {
			burst = *tmpl.RateLimitBurst
		}
		if rps > 0 && !s.RateLimiter.Allow(site.ID.String()+"|"+entry.ClientIP, rps, burst) {
			entry.Blocked = true
			entry.BlockReason = "ratelimit"
			sw.Header().Set("Retry-After", "1")
			sw.WriteHeader(http.StatusTooManyRequests)
			return
		}
	}

	// Response cache (anonymous GET only, per-site settings with template inheritance)
	cacheEnabled := false
	cacheTTL := 0
	cacheMaxObj := 0
	globalTTL := 0
	if s.Cache != nil {
		cfg := s.Cache.Config()
		cacheEnabled = cfg.Enabled
		cacheTTL = cfg.TTLSeconds
		cacheMaxObj = cfg.MaxObjectKB
		globalTTL = cfg.TTLSeconds
	}
	if loc.CacheEnabled != nil {
		cacheEnabled = *loc.CacheEnabled
	} else if site.CacheEnabled != nil {
		cacheEnabled = *site.CacheEnabled
	} else if tmpl != nil && tmpl.CacheEnabled != nil {
		cacheEnabled = *tmpl.CacheEnabled
	}
	if loc.CacheTTL != nil {
		cacheTTL = *loc.CacheTTL
	} else if site.CacheTTL != nil {
		cacheTTL = *site.CacheTTL
	} else if tmpl != nil && tmpl.CacheTTL != nil {
		cacheTTL = *tmpl.CacheTTL
	}
	if loc.CacheMaxObjectKB != nil {
		cacheMaxObj = *loc.CacheMaxObjectKB
	} else if site.CacheMaxObjectKB != nil {
		cacheMaxObj = *site.CacheMaxObjectKB
	} else if tmpl != nil && tmpl.CacheMaxObjectKB != nil {
		cacheMaxObj = *tmpl.CacheMaxObjectKB
	}
	if cacheTTL <= 0 {
		cacheTTL = globalTTL
	}
	var tplCacheForce, tplCacheAllowCookie *bool
	if tmpl != nil {
		tplCacheForce = tmpl.CacheForce
		tplCacheAllowCookie = tmpl.CacheAllowCookie
	}
	cacheForce := effBool(site.CacheForce, tplCacheForce, false)
	cacheAllowCookie := effBool(site.CacheAllowCookie, tplCacheAllowCookie, false)

	cacheKey := ""
	reqNoCache := strings.Contains(strings.ToLower(r.Header.Get("Cache-Control")), "no-cache") || strings.EqualFold(r.Header.Get("Pragma"), "no-cache")
	requestHasCookie := r.Header.Get("Cookie") != ""
	if s.Cache != nil && cacheEnabled && r.Method == http.MethodGet && r.Header.Get("Authorization") == "" &&
		!reqNoCache && (cacheAllowCookie || !requestHasCookie) {
		scheme := "https"
		if r.TLS == nil {
			scheme = "http"
		}
		cacheKey = scheme + " " + site.TenantID.String() + " " + r.Host + " " + r.URL.RequestURI() + " " + r.Header.Get("Accept-Encoding")
		if e, ok := s.Cache.Get(cacheKey); ok {
			age := int(time.Since(e.Created).Seconds())
			if age < 0 {
				age = 0
			}
			// Answer conditional GETs from the cache. The client already has
			// a matching representation, so a body-less 304 is enough.
			notModified := etagMatches(r.Header.Get("If-None-Match"), e.Header.Get("ETag")) ||
				notModifiedSince(r.Header.Get("If-Modified-Since"), e.Header.Get("Last-Modified"))
			if notModified && (e.Header.Get("ETag") != "" || e.Header.Get("Last-Modified") != "") {
				clearInjected()
				for k, vals := range e.Header {
					for _, v := range vals {
						sw.Header().Add(k, v)
					}
				}
				sw.Header().Set("X-Cache", "HIT")
				sw.Header().Set("Age", strconv.Itoa(age))
				sw.Header().Del("Content-Length")
				if hstsHeader != "" && r.TLS != nil {
					sw.Header().Set("Strict-Transport-Security", hstsHeader)
				}
				httpheaders.Apply(sw.Header(), customHeaders)
				sw.WriteHeader(http.StatusNotModified)
				return
			}
			clearInjected()
			for k, vals := range e.Header {
				for _, v := range vals {
					sw.Header().Add(k, v)
				}
			}
			sw.Header().Set("X-Cache", "HIT")
			sw.Header().Set("Age", strconv.Itoa(age))
			sw.Header().Set("Content-Length", strconv.Itoa(len(e.Body)))
			if hstsHeader != "" && r.TLS != nil {
				sw.Header().Set("Strict-Transport-Security", hstsHeader)
			}
			httpheaders.Apply(sw.Header(), customHeaders)
			sw.WriteHeader(e.Status)
			_, _ = sw.Write(e.Body)
			return
		}
		sw.Header().Set("X-Cache", "MISS")
	}

	// Advertise HTTP/3 for this site (Alt-Svc); clients upgrade on next request.
	// Hosts without a certificate cannot use HTTP/3 (see h3TLSConfigForClient).
	if s.HTTP3Enabled && r.TLS != nil && s.hasCertificateForHost(r.Host) {
		h3 := false
		if loc.HTTP3Enabled != nil {
			h3 = *loc.HTTP3Enabled
		} else if site.HTTP3Enabled != nil {
			h3 = *site.HTTP3Enabled
		} else if tmpl != nil && tmpl.HTTP3Enabled != nil {
			h3 = *tmpl.HTTP3Enabled
		}
		if h3 {
			sw.Header().Set("Alt-Svc", `h3=":443"; ma=86400`)
		}
	}

	if upstreamAutoScheme {
		withScheme, err := applyRequestScheme(upstreamURL, r.TLS != nil)
		if err != nil {
			entry.BlockReason = "bad_upstream"
			sw.WriteHeader(http.StatusBadGateway)
			return
		}
		upstreamURL = withScheme
	}
	upstream, err := url.Parse(upstreamURL)
	if err != nil {
		entry.BlockReason = "bad_upstream"
		sw.WriteHeader(http.StatusBadGateway)
		return
	}

	// Upstream policy: global allow_private plus the tenant allowlist, which is
	// the primary place to maintain private upstream permissions.
	allowPrivate := s.AllowPrivateUpstream
	allowedHosts := s.AllowedUpstreamHosts
	if th := s.tenantAllowedHosts(site.TenantID); len(th) > 0 {
		allowedHosts = append(append([]string{}, allowedHosts...), th...)
	}
	if err := netguard.CheckLive(upstreamURL, allowPrivate, allowedHosts); err != nil {
		entry.Blocked = true
		entry.BlockReason = "ssrf"
		log.Printf("upstream blocked for %s: %v", host, err)
		sw.WriteHeader(http.StatusBadGateway)
		return
	}

	insecureUpstream := false
	if loc.UpstreamInsecureSkipVerify != nil {
		insecureUpstream = *loc.UpstreamInsecureSkipVerify
	} else if site.UpstreamInsecureSkipVerify != nil {
		insecureUpstream = *site.UpstreamInsecureSkipVerify
	} else if tmpl != nil && tmpl.UpstreamInsecureSkipVerify != nil {
		insecureUpstream = *tmpl.UpstreamInsecureSkipVerify
	}

	origHost := r.Host
	rp := httputil.NewSingleHostReverseProxy(upstream)
	upstreamSNI := ""
	if upstreamSNIFromHost && upstream.Scheme == "https" {
		// The backend sees the effective Host header, so the SNI must match
		// that value. Fall back to the requested host and then the site domain.
		upstreamSNI = requestHostname(upstreamHost)
		if upstreamSNI == "" {
			upstreamSNI = requestHostname(origHost)
		}
		if upstreamSNI == "" {
			upstreamSNI = requestHostname(site.Domain)
		}
	}
	baseTransport, _ := http.DefaultTransport.(*http.Transport)
	if baseTransport == nil {
		baseTransport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	if insecureUpstream && s.InsecureTransport != nil {
		baseTransport = s.InsecureTransport
	}
	if upstreamSNI != "" {
		if tr := s.transportForSNI(baseTransport, upstreamSNI, insecureUpstream); tr != nil {
			rp.Transport = tr
		}
	} else if insecureUpstream && s.InsecureTransport != nil {
		rp.Transport = s.InsecureTransport
	}
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origDirector(req)
		// Tell the upstream which scheme the client used.
		proto := "https"
		if r.TLS == nil {
			proto = "http"
		}
		req.Header.Set("X-Forwarded-Proto", proto)
		req.Header.Set("X-Forwarded-Host", origHost)
		if upstreamHost != "" {
			req.Host = upstreamHost
		}
	}
	rp.ModifyResponse = func(res *http.Response) error {
		clearInjected()
		if hstsHeader != "" && r.TLS != nil {
			res.Header.Set("Strict-Transport-Security", hstsHeader)
		}
		httpheaders.Apply(res.Header, customHeaders)
		if compressionEnabled && compressibleContentType(res.Header.Get("Content-Type")) {
			addVary(res.Header, "Accept-Encoding")
		}
		return nil
	}
	rp.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, e error) {
		var maxErr *http.MaxBytesError
		if errors.As(e, &maxErr) {
			entry.Blocked = true
			entry.BlockReason = "body_too_large"
			rw.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		log.Printf("proxy error for %s: %v", host, e)
		rw.WriteHeader(http.StatusBadGateway)
	}

	// Compression wraps the cache tee so a cached body matches the
	// Accept-Encoding cache key. gzip is finished before the body is stored.
	var tw *teeWriter
	var out http.ResponseWriter = sw
	if cacheKey != "" && s.Cache != nil {
		tw = &teeWriter{ResponseWriter: sw, status: http.StatusOK, max: max(cacheMaxObj*1024, 4096)}
		out = tw
	}
	var gz *gzipResponseWriter
	if compressionEnabled && acceptsGzip(r) && r.Method != http.MethodHead && r.Header.Get("Range") == "" && !isWebSocketUpgrade(r) {
		gz = newGzipResponseWriter(out)
		out = gz
	}
	rp.ServeHTTP(out, r)
	if gz != nil {
		_ = gz.Close()
	}
	if tw != nil && !tw.overflow {
		cacheableStatus := (tw.status >= 200 && tw.status < 300 && tw.status != 206) ||
			(tw.status >= 300 && tw.status <= 308 && tw.status != 304) || tw.status == 404 || tw.status == 410
		if cacheableStatus && tw.Header().Get("Set-Cookie") == "" && cache.VaryAllowsCaching(tw.Header()) {
			if ttl, ok := cacheTTLDecision(cacheForce, tw.Header(), cacheTTL); ok {
				s.Cache.Set(cacheKey, site.ID.String(), tw.status, tw.Header(), tw.buf.Bytes(), ttl, cacheMaxObj)
			}
		}
	}
}

// etagMatches performs the weak comparison used for If-None-Match on GET.
func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == want {
			return true
		}
	}
	return false
}

// notModifiedSince reports whether the stored Last-Modified is not newer than
// the client's If-Modified-Since value.
func notModifiedSince(header, lastModified string) bool {
	if header == "" || lastModified == "" {
		return false
	}
	ims, err := http.ParseTime(header)
	if err != nil {
		return false
	}
	lm, err := http.ParseTime(lastModified)
	if err != nil {
		return false
	}
	return !lm.After(ims)
}

func geoCountryBlocked(mode string, countries []string, cc string) bool {
	if cc == "" {
		return false
	}
	inList := false
	for _, c := range countries {
		if strings.EqualFold(c, cc) {
			inList = true
			break
		}
	}
	if mode == "block" {
		return inList
	}
	return mode == "allow" && len(countries) > 0 && !inList
}

func shouldBlockGeoIP(blocked, botGeoExempted bool) bool {
	return blocked && !botGeoExempted
}

// applyRequestScheme replaces the http/https scheme of an upstream URL with
// the scheme of the incoming request (http for plain connections, https for
// TLS connections). Host, port and path are preserved.
func applyRequestScheme(rawURL string, tlsRequest bool) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported upstream scheme %q", u.Scheme)
	}
	if tlsRequest {
		u.Scheme = "https"
	} else {
		u.Scheme = "http"
	}
	return u.String(), nil
}

func effBool(siteVal, tmplVal *bool, def bool) bool {
	if siteVal != nil {
		return *siteVal
	}
	if tmplVal != nil {
		return *tmplVal
	}
	return def
}

func effInt(siteVal, tmplVal *int, def int) int {
	if siteVal != nil {
		return *siteVal
	}
	if tmplVal != nil {
		return *tmplVal
	}
	return def
}

// cacheTTLDecision returns the TTL for a response. In force mode the upstream
// Cache-Control/Expires/Pragma headers are ignored and the site/template TTL
// is used. Set-Cookie, Vary and other safety guards are handled by the caller.
func cacheTTLDecision(force bool, h http.Header, defaultTTL int) (int, bool) {
	if force {
		if defaultTTL <= 0 {
			return 0, false
		}
		return defaultTTL, true
	}
	return cache.TTLFromHeaders(h, defaultTTL)
}

func isWebSocketUpgrade(r *http.Request) bool {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	for _, v := range strings.Split(r.Header.Get("Connection"), ",") {
		if strings.EqualFold(strings.TrimSpace(v), "upgrade") {
			return true
		}
	}
	return false
}

// http2EnabledForHost resolves the effective HTTP/2 setting for a TLS SNI.
// The result is cached briefly because it is needed during the handshake,
// before the request path can resolve the site.
func (s *Server) http2EnabledForHost(host string) bool {
	h := strings.ToLower(strings.SplitN(host, ":", 2)[0])
	if h == "" {
		return true
	}
	s.h2Mu.Lock()
	if e, ok := s.h2Cache[h]; ok && time.Since(e.at) < 10*time.Second {
		s.h2Mu.Unlock()
		return e.enabled
	}
	s.h2Mu.Unlock()

	enabled := true
	if site, err := s.findSite(h); err == nil {
		var tmpl *db.SiteTemplate
		if site.TemplateID != nil {
			var t db.SiteTemplate
			if err := s.DB.First(&t, "id = ?", *site.TemplateID).Error; err == nil {
				tmpl = &t
			}
		}
		var tmplH2 *bool
		if tmpl != nil {
			tmplH2 = tmpl.HTTP2Enabled
		}
		enabled = effBool(site.HTTP2Enabled, tmplH2, true)
	}
	s.h2Mu.Lock()
	if s.h2Cache == nil {
		s.h2Cache = map[string]h2CacheEntry{}
	}
	s.h2Cache[h] = h2CacheEntry{enabled: enabled, at: time.Now()}
	s.h2Mu.Unlock()
	return enabled
}

// checkTLSClient rejects connections from blacklisted or CrowdSec-banned IPs
// during the TLS handshake. Admin hosts are exempt to avoid locking out the UI.
func (s *Server) checkTLSClient(hello *tls.ClientHelloInfo) error {
	if hello.ServerName == "" || s.isAdminHost(hello.ServerName) {
		return nil
	}
	ip := ""
	if hello.Conn != nil {
		if host, _, err := net.SplitHostPort(hello.Conn.RemoteAddr().String()); err == nil {
			ip = host
		}
	}
	blocked := false
	allowed := false
	reason := ""
	if ip != "" && s.IPList != nil {
		if s.IPList.IsDenied(ip) {
			blocked = true
			if s.IPList.IsAutoBanned(ip) {
				reason = "auto_ban"
			} else {
				reason = "blacklist"
			}
		} else if s.IPList.IsAllowed(ip) {
			allowed = true
		}
	}
	if !blocked && !allowed && ip != "" && s.External != nil {
		if slug, ok := s.External.Match(ip); ok {
			blocked, reason = true, "external:"+slug
		}
	}
	if !blocked && !allowed && ip != "" && s.CrowdSec != nil && s.CrowdSec.IsBanned(ip) {
		blocked, reason = true, "crowdsec"
	}
	if blocked {
		if s.Log != nil {
			s.Log.Record(accesslog.Entry{
				Time:        time.Now(),
				ClientIP:    ip,
				Host:        hello.ServerName,
				Method:      "-",
				Path:        "-",
				Status:      statusSilentBlock,
				Blocked:     true,
				BlockReason: reason,
			})
		}
		return fmt.Errorf("connection rejected")
	}
	return nil
}

func (s *Server) forceHTTPS(site *db.Site, tmpl *db.SiteTemplate) bool {
	if site.ForceHTTPS != nil {
		return *site.ForceHTTPS
	}
	if tmpl != nil && tmpl.ForceHTTPS != nil {
		return *tmpl.ForceHTTPS
	}
	// Safe default: upgrade to HTTPS unless a site explicitly disables it.
	return true
}

func (s *Server) hasCertificateForHost(host string) bool {
	if s.Certs == nil {
		return false
	}
	return s.Certs.HasCertificate(requestHostname(host))
}

// redirectToHTTPS reports whether an HTTP request for host should be upgraded.
// Force HTTPS only applies when a certificate is actually available for the
// host; domains without a certificate (e.g. a per-domain group set to "none")
// stay reachable over HTTP.
func (s *Server) redirectToHTTPS(site *db.Site, tmpl *db.SiteTemplate, host string) bool {
	return s.forceHTTPS(site, tmpl) && s.hasCertificateForHost(host)
}

// tlsConfigForClient enforces the per-site HTTP/2 setting and disables
// HTTP/2 (ALPN) when no certificate exists for the SNI host.
func (s *Server) tlsConfigForClient(hello *tls.ClientHelloInfo, base *tls.Config) (*tls.Config, error) {
	if err := s.checkTLSClient(hello); err != nil {
		return nil, err
	}
	if !s.hasCertificateForHost(hello.ServerName) ||
		(hello.ServerName != "" && !s.isAdminHost(hello.ServerName) && !s.http2EnabledForHost(hello.ServerName)) {
		cfg := base.Clone()
		cfg.GetConfigForClient = nil
		cfg.NextProtos = []string{"http/1.1"}
		return cfg, nil
	}
	return nil, nil
}

// h3TLSConfigForClient rejects HTTP/3 (QUIC) handshakes for hosts without a
// certificate; clients then use TCP (HTTP/1.1 or HTTP/2).
func (s *Server) h3TLSConfigForClient(hello *tls.ClientHelloInfo) error {
	if err := s.checkTLSClient(hello); err != nil {
		return err
	}
	if !s.hasCertificateForHost(hello.ServerName) {
		return fmt.Errorf("no certificate for %q", hello.ServerName)
	}
	return nil
}

func (s *Server) Start() error {
	httpHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		// Admin hosts and IP literals are always redirected to HTTPS.
		if !s.isAdminHost(host) {
			if site, err := s.findSite(host); err == nil {
				var tmpl *db.SiteTemplate
				if site.TemplateID != nil {
					var t db.SiteTemplate
					if err := s.DB.First(&t, "id = ?", *site.TemplateID).Error; err == nil {
						tmpl = &t
					}
				}
				if !s.redirectToHTTPS(site, tmpl, host) {
					s.proxyHandler(w, r)
					return
				}
			}
		}
		target := "https://" + host + r.URL.RequestURI()
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})
	httpSrv := &http.Server{
		Addr:              s.HTTPAddr,
		Handler:           s.Certs.HTTPChallengeHandler(httpHandler),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("HTTP listener on %s", s.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("http listen: %v", err)
		}
	}()

	tlsCfg := &tls.Config{
		GetCertificate: s.Certs.GetCertificate,
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"h2", "http/1.1"},
	}
	tlsCfg.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		return s.tlsConfigForClient(hello, tlsCfg)
	}
	httpsSrv := &http.Server{
		Addr:              s.HTTPSAddr,
		Handler:           http.HandlerFunc(s.proxyHandler),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("HTTPS listener on %s", s.HTTPSAddr)

	if s.HTTP3Enabled {
		h3TLS := tlsCfg.Clone()
		h3TLS.NextProtos = []string{"h3"}
		h3TLS.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			return nil, s.h3TLSConfigForClient(hello)
		}
		h3Srv := &http3.Server{
			Addr:      s.HTTPSAddr,
			TLSConfig: h3TLS,
			Handler:   http.HandlerFunc(s.proxyHandler),
		}
		go func() {
			log.Printf("HTTP/3 (QUIC) listener on udp %s", s.HTTPSAddr)
			if err := h3Srv.ListenAndServe(); err != nil {
				log.Printf("http3 listen: %v", err)
			}
		}()
	}

	return httpsSrv.ListenAndServeTLS("", "")
}
