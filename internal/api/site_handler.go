package api

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/audit"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/cache"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/httpheaders"
	"github.com/inboxes-cig/bastion/internal/traffic"
	"gorm.io/gorm"
)

type SiteHandler struct {
	DB                   *gorm.DB
	Cache                *cache.Cache
	Version              string
	AllowPrivateUpstream bool
	AllowedUpstreamHosts []string
}

func (h *SiteHandler) List(c *gin.Context) {
	var sites []db.Site
	q := tenantScoped(c, h.DB, "tenant_id")
	if err := q.Find(&sites).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, sites)
}

func normalizeWAFEngine(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "regex":
		return "regex"
	case "coraza":
		return "coraza"
	default:
		return "inherit"
	}
}

// normalizeDomainList splits entries on commas, semicolons and whitespace,
// trims them and removes case-insensitive duplicates. This accepts both the
// comma-separated UI input and pasted space/newline-separated lists.
func normalizeDomainList(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, entry := range in {
		for _, field := range strings.FieldsFunc(entry, func(r rune) bool {
			return r == ',' || r == ';' || unicode.IsSpace(r)
		}) {
			d := strings.TrimSpace(field)
			if d == "" {
				continue
			}
			key := strings.ToLower(d)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, d)
		}
	}
	return out
}

func normalizeDomainKey(raw string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
}

// findSiteDomainConflict checks whether any primary/alias domain of the
// requested site is already used by another site (case-insensitive). It
// returns the conflicting domain and the existing site's primary domain.
func findSiteDomainConflict(domain string, extras []string, sites []db.Site, excludeID uuid.UUID) (string, string) {
	requested := make([]string, 0, 1+len(extras))
	seenReq := make(map[string]bool)
	addReq := func(raw string) {
		key := normalizeDomainKey(raw)
		if key == "" || seenReq[key] {
			return
		}
		seenReq[key] = true
		requested = append(requested, key)
	}
	addReq(domain)
	for _, d := range extras {
		addReq(d)
	}
	for i := range sites {
		s := &sites[i]
		if excludeID != uuid.Nil && s.ID == excludeID {
			continue
		}
		existing := make(map[string]bool)
		if key := normalizeDomainKey(s.Domain); key != "" {
			existing[key] = true
		}
		for _, d := range s.ExtraDomains {
			if key := normalizeDomainKey(d); key != "" {
				existing[key] = true
			}
		}
		for _, dom := range requested {
			if existing[dom] {
				owner := strings.TrimSpace(s.Domain)
				if owner == "" {
					owner = s.ID.String()
				}
				return dom, owner
			}
		}
	}
	return "", ""
}

func (h *SiteHandler) checkSiteDomainConflict(domain string, extras []string, excludeID uuid.UUID) (string, string, error) {
	var sites []db.Site
	if err := h.DB.Select("id, domain, extra_domains").Find(&sites).Error; err != nil {
		return "", "", err
	}
	dom, owner := findSiteDomainConflict(domain, extras, sites, excludeID)
	return dom, owner, nil
}

type siteRequest struct {
	TenantID                   string   `json:"tenant_id"`
	TemplateID                 *string  `json:"template_id"`
	Domain                     string   `json:"domain" binding:"required"`
	ExtraDomains               []string `json:"extra_domains"`
	Notes                      *string  `json:"notes"`
	UpstreamURL                *string  `json:"upstream_url"`
	UpstreamHost               *string  `json:"upstream_host"`
	UpstreamAutoScheme         *bool    `json:"upstream_auto_scheme"`
	UpstreamSNIFromHost        *bool    `json:"upstream_sni_from_host"`
	UpstreamInsecureSkipVerify *bool    `json:"upstream_insecure_skip_verify"`
	CertID                     *string  `json:"cert_id"`
	CertMode                   *string  `json:"cert_mode"`
	Enabled                    *bool    `json:"enabled"`

	// Override fields (nil = inherit from template)
	GeoIPEnabled       *bool              `json:"geoip_enabled"`
	GeoIPMode          *string            `json:"geoip_mode"`
	GeoIPCountries     *[]string          `json:"geoip_countries"`
	HTTP2Enabled       *bool              `json:"http2_enabled"`
	HTTP3Enabled       *bool              `json:"http3_enabled"`
	ForceHTTPS         *bool              `json:"force_https"`
	HSTSEnabled        *bool              `json:"hsts_enabled"`
	HSTSMaxAge         *int               `json:"hsts_max_age"`
	WebSocketEnabled   *bool              `json:"websocket_enabled"`
	CompressionEnabled *bool              `json:"compression_enabled"`
	RateLimitRPS       *int               `json:"rate_limit_rps"`
	RateLimitBurst     *int               `json:"rate_limit_burst"`
	MaxBodySizeMB      *int               `json:"max_body_size_mb"`
	CacheEnabled       *bool              `json:"cache_enabled"`
	CacheTTL           *int               `json:"cache_ttl"`
	CacheMaxObjectKB   *int               `json:"cache_max_object_kb"`
	CacheForce         *bool              `json:"cache_force"`
	CacheAllowCookie   *bool              `json:"cache_allow_cookie"`
	AuthEnabled        *bool              `json:"auth_enabled"`
	WAFMode            *string            `json:"waf_mode"`
	WAFEngine          string             `json:"waf_engine"`
	MethodsMode        string             `json:"methods_mode"`
	AllowedMethods     []string           `json:"allowed_methods"`
	BotMode            string             `json:"bot_mode"`
	BotAllow           []string           `json:"bot_allow"`
	BotBlock           []string           `json:"bot_block"`
	BotVerify          *bool              `json:"bot_verify"`
	BotExempt          *bool              `json:"bot_exempt"`
	BotGeoExempt       *bool              `json:"bot_geo_exempt"`
	CustomBotsMode     string             `json:"custom_bots_mode"`
	CustomBots         []db.CustomBot     `json:"custom_bots"`
	Redirects          *[]db.RedirectRule `json:"redirects"`
	MaintenanceEnabled *bool              `json:"maintenance_enabled"`
	MaintenancePage    *string            `json:"maintenance_page"`
	MaintenanceRetry   *int               `json:"maintenance_retry_after"`
	CustomHeaders      map[string]string  `json:"custom_headers"`
	CustomFilters      *[]db.CustomFilter `json:"custom_filters"`
}

func (h *SiteHandler) Create(c *gin.Context) {
	var req siteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	domain := strings.TrimSpace(req.Domain)
	if domain == "" {
		BadRequest(c, "domain required")
		return
	}
	extraDomains := normalizeDomainList(req.ExtraDomains)
	if conflict, owner, err := h.checkSiteDomainConflict(domain, extraDomains, uuid.Nil); err != nil {
		InternalError(c, err.Error())
		return
	} else if conflict != "" {
		BadRequest(c, fmt.Sprintf("domain %q is already used by site %q", conflict, owner))
		return
	}
	if req.CustomFilters != nil {
		if err := validateCustomFilters(*req.CustomFilters); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	customHeaders, err := httpheaders.Sanitize(req.CustomHeaders)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	methodsMode, allowedMethods, err := traffic.NormalizeMethods(req.MethodsMode, req.AllowedMethods, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	botMode, botAllow, botBlock, err := normalizeBotPolicy(req.BotMode, req.BotAllow, req.BotBlock, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	customBotsMode, customBots, err := normalizeCustomBots(req.CustomBotsMode, req.CustomBots, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	var redirects []db.RedirectRule
	if req.Redirects != nil {
		redirects, err = traffic.ValidateRedirects(*req.Redirects)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	maintenancePage := ""
	if req.MaintenancePage != nil {
		maintenancePage = *req.MaintenancePage
	}
	maintenanceRetry := 3600
	if req.MaintenanceRetry != nil {
		maintenanceRetry = *req.MaintenanceRetry
	}
	if maintenanceRetry == 0 {
		maintenanceRetry = 3600
	}
	if err := traffic.ValidateMaintenance(maintenancePage, maintenanceRetry); err != nil {
		BadRequest(c, err.Error())
		return
	}
	maintenanceEnabled := false
	if req.MaintenanceEnabled != nil {
		maintenanceEnabled = *req.MaintenanceEnabled
	}
	certMode := "combined"
	if req.CertMode != nil {
		mode, err := normalizeCertMode(*req.CertMode)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		certMode = mode
	}
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return
	}
	tenantID := req.TenantID
	if cl.RoleName != "superadmin" {
		if cl.TenantID == nil {
			Forbidden(c, "forbidden")
			return
		}
		tenantID = cl.TenantID.String()
	}
	if tenantID == "" {
		BadRequest(c, "tenant_id required")
		return
	}
	tid, err := uuid.Parse(tenantID)
	if err != nil {
		BadRequest(c, "invalid tenant_id")
		return
	}
	notes := ""
	if req.Notes != nil {
		notes = *req.Notes
	}
	site := db.Site{
		TenantID:                   tid,
		Domain:                     domain,
		ExtraDomains:               db.StringArray(extraDomains),
		Notes:                      notes,
		UpstreamURL:                req.UpstreamURL,
		UpstreamHost:               req.UpstreamHost,
		UpstreamAutoScheme:         req.UpstreamAutoScheme,
		UpstreamSNIFromHost:        req.UpstreamSNIFromHost,
		UpstreamInsecureSkipVerify: req.UpstreamInsecureSkipVerify,
		GeoIPEnabled:               req.GeoIPEnabled,
		GeoIPMode:                  req.GeoIPMode,
		GeoIPCountries:             toStrArray(req.GeoIPCountries),
		HTTP2Enabled:               req.HTTP2Enabled,
		HTTP3Enabled:               req.HTTP3Enabled,
		ForceHTTPS:                 req.ForceHTTPS,
		HSTSEnabled:                req.HSTSEnabled,
		HSTSMaxAge:                 req.HSTSMaxAge,
		WebSocketEnabled:           req.WebSocketEnabled,
		CompressionEnabled:         req.CompressionEnabled,
		RateLimitRPS:               req.RateLimitRPS,
		RateLimitBurst:             req.RateLimitBurst,
		MaxBodySizeMB:              req.MaxBodySizeMB,
		CacheEnabled:               req.CacheEnabled,
		CacheTTL:                   req.CacheTTL,
		CacheMaxObjectKB:           req.CacheMaxObjectKB,
		CacheForce:                 req.CacheForce,
		CacheAllowCookie:           req.CacheAllowCookie,
		AuthEnabled:                req.AuthEnabled,
		WAFMode:                    normalizeWAFMode(req.WAFMode),
		WAFEngine:                  normalizeWAFEngine(req.WAFEngine),
		MethodsMode:                methodsMode,
		AllowedMethods:             db.StringArray(allowedMethods),
		BotMode:                    botMode,
		BotAllow:                   botAllow,
		BotBlock:                   botBlock,
		BotVerify:                  req.BotVerify,
		BotExempt:                  req.BotExempt,
		BotGeoExempt:               req.BotGeoExempt,
		CustomBotsMode:             customBotsMode,
		CustomBots:                 customBots,
		Redirects:                  redirects,
		MaintenanceEnabled:         maintenanceEnabled,
		MaintenancePage:            maintenancePage,
		MaintenanceRetryAfter:      maintenanceRetry,
		CustomHeaders:              customHeaders,
		CustomFilters:              filterList(req.CustomFilters),
		CertMode:                   certMode,
		Enabled:                    true,
	}
	if req.Enabled != nil {
		site.Enabled = *req.Enabled
	}
	if req.TemplateID != nil && *req.TemplateID != "" {
		if tid2, err := uuid.Parse(*req.TemplateID); err == nil {
			site.TemplateID = &tid2
		}
	}
	if req.CertID != nil && *req.CertID != "" {
		if cid, err := uuid.Parse(*req.CertID); err == nil {
			site.CertID = &cid
		}
	}
	if site.UpstreamURL != nil && *site.UpstreamURL != "" {
		privateAllowed, err := validateUpstream(h.DB, tid, *site.UpstreamURL, h.AllowPrivateUpstream, h.AllowedUpstreamHosts)
		if err != nil {
			BadRequest(c, "upstream: "+err.Error())
			return
		}
		site.UpstreamAllowPrivate = privateAllowed
	}
	if !templateBelongsToTenant(h.DB, site.TemplateID, tid) {
		BadRequest(c, "template does not belong to the tenant")
		return
	}
	if !certBelongsToTenant(h.DB, site.CertID, tid) {
		BadRequest(c, "certificate does not belong to the tenant")
		return
	}
	if err := h.DB.Create(&site).Error; err != nil {
		BadRequest(c, err.Error())
		return
	}
	Created(c, site)
}

func (h *SiteHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var site db.Site
	if err := h.DB.Preload("Locations").First(&site, "id = ?", id).Error; err != nil {
		NotFound(c, "site not found")
		return
	}
	if !canAccessTenant(c, &site.TenantID) {
		NotFound(c, "site not found")
		return
	}
	OK(c, site)
}

func (h *SiteHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var site db.Site
	if err := h.DB.First(&site, "id = ?", id).Error; err != nil {
		NotFound(c, "site not found")
		return
	}
	if !canAccessTenant(c, &site.TenantID) {
		NotFound(c, "site not found")
		return
	}
	var req siteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.CustomFilters != nil {
		if err := validateCustomFilters(*req.CustomFilters); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	customHeaders, err := httpheaders.Sanitize(req.CustomHeaders)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	newDomain := site.Domain
	if req.Domain != "" {
		newDomain = strings.TrimSpace(req.Domain)
		if newDomain == "" {
			BadRequest(c, "domain required")
			return
		}
	}
	newExtras := []string(site.ExtraDomains)
	if req.ExtraDomains != nil {
		newExtras = normalizeDomainList(req.ExtraDomains)
	}
	if conflict, owner, err := h.checkSiteDomainConflict(newDomain, newExtras, site.ID); err != nil {
		InternalError(c, err.Error())
		return
	} else if conflict != "" {
		BadRequest(c, fmt.Sprintf("domain %q is already used by site %q", conflict, owner))
		return
	}
	if req.Domain != "" {
		site.Domain = newDomain
	}
	if req.ExtraDomains != nil {
		site.ExtraDomains = db.StringArray(newExtras)
	}
	if req.Notes != nil {
		site.Notes = *req.Notes
	}
	if req.UpstreamURL != nil {
		if *req.UpstreamURL == "" {
			site.UpstreamURL = nil
			site.UpstreamAllowPrivate = false
		} else {
			privateAllowed, err := validateUpstream(h.DB, site.TenantID, *req.UpstreamURL, h.AllowPrivateUpstream, h.AllowedUpstreamHosts)
			if err != nil {
				BadRequest(c, "upstream: "+err.Error())
				return
			}
			site.UpstreamURL = req.UpstreamURL
			site.UpstreamAllowPrivate = privateAllowed
		}
	}
	if req.UpstreamHost != nil {
		site.UpstreamHost = req.UpstreamHost
	}
	site.UpstreamAutoScheme = req.UpstreamAutoScheme
	site.UpstreamSNIFromHost = req.UpstreamSNIFromHost
	site.UpstreamInsecureSkipVerify = req.UpstreamInsecureSkipVerify
	if req.TemplateID != nil {
		if *req.TemplateID == "" {
			site.TemplateID = nil
		} else if tid2, err := uuid.Parse(*req.TemplateID); err == nil {
			site.TemplateID = &tid2
		}
	}
	if req.CertID != nil {
		if *req.CertID == "" {
			site.CertID = nil
		} else if cid, err := uuid.Parse(*req.CertID); err == nil {
			site.CertID = &cid
		}
	}
	if req.CertMode != nil {
		mode, err := normalizeCertMode(*req.CertMode)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		site.CertMode = mode
	}
	if req.Enabled != nil {
		site.Enabled = *req.Enabled
	}
	// override fields: set pointer (nil clears override -> inherit)
	site.GeoIPEnabled = req.GeoIPEnabled
	site.GeoIPMode = req.GeoIPMode
	site.GeoIPCountries = toStrArray(req.GeoIPCountries)
	site.HTTP2Enabled = req.HTTP2Enabled
	site.HTTP3Enabled = req.HTTP3Enabled
	site.ForceHTTPS = req.ForceHTTPS
	site.HSTSEnabled = req.HSTSEnabled
	site.HSTSMaxAge = req.HSTSMaxAge
	site.WebSocketEnabled = req.WebSocketEnabled
	site.CompressionEnabled = req.CompressionEnabled
	site.RateLimitRPS = req.RateLimitRPS
	site.RateLimitBurst = req.RateLimitBurst
	site.MaxBodySizeMB = req.MaxBodySizeMB
	site.CacheEnabled = req.CacheEnabled
	site.CacheTTL = req.CacheTTL
	site.CacheMaxObjectKB = req.CacheMaxObjectKB
	site.CacheForce = req.CacheForce
	site.CacheAllowCookie = req.CacheAllowCookie
	site.AuthEnabled = req.AuthEnabled
	site.WAFMode = normalizeWAFMode(req.WAFMode)
	site.WAFEngine = normalizeWAFEngine(req.WAFEngine)
	if req.MethodsMode != "" || req.AllowedMethods != nil {
		mode, list, err := traffic.NormalizeMethods(req.MethodsMode, req.AllowedMethods, true)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		site.MethodsMode = mode
		site.AllowedMethods = db.StringArray(list)
	}
	if req.BotMode != "" || req.BotAllow != nil || req.BotBlock != nil {
		mode, allow, block, err := normalizeBotPolicy(req.BotMode, req.BotAllow, req.BotBlock, true)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		site.BotMode = mode
		site.BotAllow = allow
		site.BotBlock = block
	}
	if req.BotVerify != nil {
		site.BotVerify = req.BotVerify
	}
	if req.BotExempt != nil {
		site.BotExempt = req.BotExempt
	}
	if req.BotGeoExempt != nil {
		site.BotGeoExempt = req.BotGeoExempt
	}
	if req.CustomBotsMode != "" || req.CustomBots != nil {
		mode, rules, err := normalizeCustomBots(req.CustomBotsMode, req.CustomBots, true)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		site.CustomBotsMode = mode
		site.CustomBots = rules
	}
	if req.Redirects != nil {
		rules, err := traffic.ValidateRedirects(*req.Redirects)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
		site.Redirects = rules
	}
	if req.MaintenanceEnabled != nil {
		site.MaintenanceEnabled = *req.MaintenanceEnabled
	}
	if req.MaintenancePage != nil {
		site.MaintenancePage = *req.MaintenancePage
	}
	if req.MaintenanceRetry != nil {
		site.MaintenanceRetryAfter = *req.MaintenanceRetry
	}
	if req.MaintenancePage != nil || req.MaintenanceRetry != nil {
		if site.MaintenanceRetryAfter == 0 {
			site.MaintenanceRetryAfter = 3600
		}
		if err := traffic.ValidateMaintenance(site.MaintenancePage, site.MaintenanceRetryAfter); err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	site.CustomHeaders = customHeaders
	site.CustomFilters = filterList(req.CustomFilters)

	if !templateBelongsToTenant(h.DB, site.TemplateID, site.TenantID) {
		BadRequest(c, "template does not belong to the tenant")
		return
	}
	if !certBelongsToTenant(h.DB, site.CertID, site.TenantID) {
		BadRequest(c, "certificate does not belong to the tenant")
		return
	}

	if err := h.DB.Save(&site).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, site)
}

func (h *SiteHandler) Delete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var site db.Site
	if err := h.DB.First(&site, "id = ?", id).Error; err != nil {
		NotFound(c, "site not found")
		return
	}
	if !canAccessTenant(c, &site.TenantID) {
		NotFound(c, "site not found")
		return
	}
	audit.SetDetail(c, fmt.Sprintf("Site %q gelöscht", site.Domain))
	if err := h.DB.Delete(&db.Site{}, "id = ?", id).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

func toStrArray(p *[]string) db.StringArray {
	if p == nil {
		return nil
	}
	return db.StringArray(*p)
}

// EffectiveConfig resolves a site's effective configuration by merging template defaults.
func EffectiveSiteConfig(site db.Site, tmpl *db.SiteTemplate) map[string]interface{} {
	getStr := func(siteVal *string, tmplVal *string) *string {
		if siteVal != nil {
			return siteVal
		}
		if tmpl != nil {
			return tmplVal
		}
		return nil
	}
	getBool := func(siteVal *bool, tmplVal *bool) *bool {
		if siteVal != nil {
			return siteVal
		}
		if tmpl != nil {
			return tmplVal
		}
		return nil
	}
	getInt := func(siteVal *int, tmplVal *int) *int {
		if siteVal != nil {
			return siteVal
		}
		if tmpl != nil {
			return tmplVal
		}
		return nil
	}
	cfg := map[string]interface{}{}
	cfg["upstream_url"] = getStr(site.UpstreamURL, nil)
	if tmpl != nil {
		if site.UpstreamURL == nil {
			cfg["upstream_url"] = tmpl.UpstreamURL
		}
	}
	cfg["upstream_insecure_skip_verify"] = getBool(site.UpstreamInsecureSkipVerify, nil)
	cfg["upstream_sni_from_host"] = getBool(site.UpstreamSNIFromHost, nil)
	cfg["upstream_auto_scheme"] = getBool(site.UpstreamAutoScheme, nil)
	cfg["geoip_enabled"] = getBool(site.GeoIPEnabled, nil)
	cfg["geoip_mode"] = getStr(site.GeoIPMode, nil)
	cfg["http2_enabled"] = getBool(site.HTTP2Enabled, nil)
	cfg["http3_enabled"] = getBool(site.HTTP3Enabled, nil)
	cfg["force_https"] = getBool(site.ForceHTTPS, nil)
	cfg["hsts_enabled"] = getBool(site.HSTSEnabled, nil)
	cfg["hsts_max_age"] = getInt(site.HSTSMaxAge, nil)
	cfg["websocket_enabled"] = getBool(site.WebSocketEnabled, nil)
	cfg["compression_enabled"] = getBool(site.CompressionEnabled, nil)
	cfg["rate_limit_rps"] = getInt(site.RateLimitRPS, nil)
	cfg["rate_limit_burst"] = getInt(site.RateLimitBurst, nil)
	cfg["max_body_size_mb"] = getInt(site.MaxBodySizeMB, nil)
	cfg["custom_headers"] = site.CustomHeaders
	cfg["waf_mode"] = site.WAFMode
	cfg["custom_filters"] = site.CustomFilters
	if tmpl != nil {
		if site.GeoIPEnabled == nil {
			cfg["geoip_enabled"] = tmpl.GeoIPEnabled
		}
		if site.UpstreamInsecureSkipVerify == nil {
			cfg["upstream_insecure_skip_verify"] = tmpl.UpstreamInsecureSkipVerify
		}
		if site.UpstreamSNIFromHost == nil {
			cfg["upstream_sni_from_host"] = tmpl.UpstreamSNIFromHost
		}
		if site.UpstreamAutoScheme == nil {
			cfg["upstream_auto_scheme"] = tmpl.UpstreamAutoScheme
		}
		if site.GeoIPMode == nil {
			cfg["geoip_mode"] = tmpl.GeoIPMode
		}
		if site.HTTP2Enabled == nil {
			cfg["http2_enabled"] = tmpl.HTTP2Enabled
		}
		if site.HTTP3Enabled == nil {
			cfg["http3_enabled"] = tmpl.HTTP3Enabled
		}
		if site.ForceHTTPS == nil {
			cfg["force_https"] = tmpl.ForceHTTPS
		}
		if site.HSTSEnabled == nil {
			cfg["hsts_enabled"] = tmpl.HSTSEnabled
		}
		if site.HSTSMaxAge == nil {
			cfg["hsts_max_age"] = tmpl.HSTSMaxAge
		}
		if site.WebSocketEnabled == nil {
			cfg["websocket_enabled"] = tmpl.WebSocketEnabled
		}
		if site.CompressionEnabled == nil {
			cfg["compression_enabled"] = tmpl.CompressionEnabled
		}
		if site.RateLimitRPS == nil {
			cfg["rate_limit_rps"] = tmpl.RateLimitRPS
		}
		if site.RateLimitBurst == nil {
			cfg["rate_limit_burst"] = tmpl.RateLimitBurst
		}
		if site.MaxBodySizeMB == nil {
			cfg["max_body_size_mb"] = tmpl.MaxBodySizeMB
		}
		if site.CustomHeaders == nil {
			cfg["custom_headers"] = tmpl.CustomHeaders
		}
		if site.WAFMode == nil {
			cfg["waf_mode"] = tmpl.WAFMode
		}
		if site.CustomFilters == nil {
			cfg["custom_filters"] = tmpl.CustomFilters
		}
		if site.UpstreamURL == nil {
			cfg["upstream_url"] = tmpl.UpstreamURL
		}
	}
	_ = getStr
	_ = getBool
	_ = getInt
	return cfg
}
