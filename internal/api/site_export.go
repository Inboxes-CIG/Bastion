package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/inboxes-cig/bastion/internal/db"
)

// exportField describes one setting shown in the Markdown export. Site/Loc
// control which table the field appears in; Global marks values whose default
// comes from the global configuration instead of a code default.
type exportField struct {
	Key    string
	Label  string
	Group  string
	Def    string
	Site   bool
	Loc    bool
	Global bool
}

var siteExportFields = []exportField{
	{Key: "upstream_url", Label: "Upstream-URL", Group: "upstream", Site: true, Loc: true},
	{Key: "upstream_host", Label: "Upstream-Host", Group: "upstream", Site: true, Loc: true},
	{Key: "upstream_auto_scheme", Label: "Upstream-Protokoll automatisch", Group: "upstream", Def: "aus", Site: true, Loc: true},
	{Key: "upstream_sni_from_host", Label: "SNI aus Host", Group: "upstream", Def: "aus", Site: true, Loc: true},
	{Key: "upstream_insecure_skip_verify", Label: "Upstream-TLS-Prüfung deaktiviert", Group: "upstream", Def: "aus", Site: true, Loc: true},

	{Key: "http2_enabled", Label: "HTTP/2", Group: "http", Def: "an", Site: true},
	{Key: "http3_enabled", Label: "HTTP/3", Group: "http", Def: "global (Server)", Site: true, Loc: true, Global: true},
	{Key: "force_https", Label: "HTTPS erzwingen", Group: "http", Def: "an", Site: true},
	{Key: "hsts_enabled", Label: "HSTS", Group: "http", Def: "aus", Site: true},
	{Key: "hsts_max_age", Label: "HSTS max-age (Sekunden)", Group: "http", Def: "31536000", Site: true},
	{Key: "websocket_enabled", Label: "WebSocket", Group: "http", Def: "an", Site: true},
	{Key: "compression_enabled", Label: "Komprimierung", Group: "http", Def: "aus", Site: true},
	{Key: "max_body_size_mb", Label: "Max. Body (MB, 0=unbegrenzt)", Group: "http", Def: "0 (unbegrenzt)", Site: true},

	{Key: "cache_enabled", Label: "Cache aktiv", Group: "cache", Site: true, Loc: true, Global: true},
	{Key: "cache_ttl", Label: "Cache TTL (Sekunden)", Group: "cache", Site: true, Loc: true, Global: true},
	{Key: "cache_max_object_kb", Label: "Cache max. Objekt (KB)", Group: "cache", Site: true, Loc: true, Global: true},
	{Key: "cache_force", Label: "Cache erzwingen", Group: "cache", Def: "aus", Site: true},
	{Key: "cache_allow_cookie", Label: "Cache mit Cookies", Group: "cache", Def: "aus", Site: true},
	{Key: "rate_limit_rps", Label: "Rate-Limit RPS", Group: "cache", Def: "0", Site: true, Loc: true},
	{Key: "rate_limit_burst", Label: "Rate-Limit Burst", Group: "cache", Def: "0", Site: true, Loc: true},

	{Key: "geoip_enabled", Label: "GeoIP aktiv", Group: "geoip", Def: "aus", Site: true, Loc: true},
	{Key: "geoip_mode", Label: "GeoIP-Modus (block/allow)", Group: "geoip", Def: "block", Site: true, Loc: true},
	{Key: "geoip_countries", Label: "GeoIP-Länder", Group: "geoip", Site: true, Loc: true},

	{Key: "waf_mode", Label: "WAF-Modus", Group: "waf", Def: "off", Site: true, Loc: true},
	{Key: "waf_engine", Label: "WAF-Engine", Group: "waf", Def: "global", Site: true, Loc: true, Global: true},
	{Key: "methods_mode", Label: "HTTP-Methoden-Modus", Group: "methods", Def: "all", Site: true, Loc: true},
	{Key: "allowed_methods", Label: "Erlaubte Methoden", Group: "methods", Site: true, Loc: true},

	{Key: "bot_mode", Label: "Bot-Modus", Group: "bots", Def: "off", Site: true, Loc: true},
	{Key: "bot_allow", Label: "Bot-Allow", Group: "bots", Site: true, Loc: true},
	{Key: "bot_block", Label: "Bot-Block", Group: "bots", Site: true, Loc: true},
	{Key: "bot_verify", Label: "Bot-Verify", Group: "bots", Def: "an", Site: true, Loc: true},
	{Key: "bot_exempt", Label: "Bot-Exempt", Group: "bots", Def: "an", Site: true, Loc: true},
	{Key: "bot_geo_exempt", Label: "Bots von GeoIP ausnehmen", Group: "bots", Def: "aus", Site: true, Loc: true},
	{Key: "custom_bots_mode", Label: "Custom-Bots-Modus", Group: "bots", Def: "own", Site: true, Loc: true},
	{Key: "custom_bots", Label: "Custom Bots", Group: "bots", Site: true, Loc: true},

	{Key: "auth_enabled", Label: "Basic Auth", Group: "access", Def: "aus", Site: true, Loc: true},
	{Key: "auth_users_mode", Label: "Auth-Benutzer-Modus", Group: "access", Def: "inherit", Loc: true},
	{Key: "ip_rules_mode", Label: "IP-Regeln-Modus", Group: "access", Def: "inherit", Loc: true},

	{Key: "redirects", Label: "Weiterleitungen", Group: "headers", Site: true, Loc: true},
	{Key: "custom_filters", Label: "Custom Filters", Group: "headers", Site: true, Loc: true},
	{Key: "custom_headers", Label: "Custom Headers", Group: "headers", Site: true},

	{Key: "maintenance_enabled", Label: "Wartungsmodus", Group: "maintenance", Def: "aus", Site: true},
	{Key: "maintenance_page", Label: "Wartungsseite", Group: "maintenance", Site: true},
	{Key: "maintenance_retry_after", Label: "Wartung Retry-After", Group: "maintenance", Def: "3600", Site: true},
}

var exportGroupTitles = []struct {
	Key   string
	Title string
}{
	{"upstream", "Upstream"},
	{"http", "HTTP & TLS"},
	{"cache", "Cache & Rate-Limit"},
	{"geoip", "GeoIP"},
	{"waf", "WAF"},
	{"methods", "HTTP-Methoden"},
	{"bots", "Bot-Schutz"},
	{"access", "Zugriff"},
	{"headers", "Header, Filter & Weiterleitungen"},
	{"maintenance", "Wartung"},
}

func jsonMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

func rawExportValue(m map[string]any, key string) any {
	if m == nil {
		return nil
	}
	return m[key]
}

func isExportSet(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		s := strings.TrimSpace(x)
		return s != "" && !strings.EqualFold(s, "inherit")
	default:
		return true
	}
}

func exportValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "—"
	case bool:
		if x {
			return "an"
		}
		return "aus"
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		if strings.TrimSpace(x) == "" {
			return "—"
		}
		return x
	case []any:
		if len(x) == 0 {
			return "[]"
		}
		parts := make([]string, 0, len(x))
		for _, e := range x {
			parts = append(parts, exportValue(e))
		}
		return strings.Join(parts, ", ")
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

func markdownCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return s
}

func (h *SiteHandler) exportDefaults() map[string]string {
	d := map[string]string{
		"http3_enabled":       "global (Server)",
		"cache_enabled":       "global",
		"cache_ttl":           "global",
		"cache_max_object_kb": "global",
	}
	if h.Cache != nil {
		cfg := h.Cache.Config()
		if cfg.Enabled {
			d["cache_enabled"] = "an"
		} else {
			d["cache_enabled"] = "aus"
		}
		d["cache_ttl"] = strconv.Itoa(cfg.TTLSeconds)
		d["cache_max_object_kb"] = strconv.Itoa(cfg.MaxObjectKB)
	}
	return d
}

func writeExportGroup(b *strings.Builder, title, group string, siteMap, tplMap, locMap map[string]any, tplName string, loc bool, defaults map[string]string) {
	fields := make([]exportField, 0)
	for _, f := range siteExportFields {
		if f.Group != group {
			continue
		}
		if loc && !f.Loc {
			continue
		}
		if !loc && !f.Site {
			continue
		}
		fields = append(fields, f)
	}
	if len(fields) == 0 {
		return
	}
	b.WriteString("## " + title + "\n\n")
	if loc {
		b.WriteString("| Einstellung | Location | Site | Template | Effektiv | Quelle |\n")
		b.WriteString("|---|---|---|---|---|---|\n")
	} else {
		b.WriteString("| Einstellung | Site | Template | Effektiv | Quelle |\n")
		b.WriteString("|---|---|---|---|---|\n")
	}
	for _, f := range fields {
		locVal := rawExportValue(locMap, f.Key)
		siteVal := rawExportValue(siteMap, f.Key)
		tplVal := rawExportValue(tplMap, f.Key)
		def := f.Def
		if f.Global {
			if v, ok := defaults[f.Key]; ok {
				def = v
			}
		}
		eff := any(nil)
		source := ""
		if loc && isExportSet(locVal) {
			eff, source = locVal, "Location"
		} else if isExportSet(siteVal) {
			eff, source = siteVal, "Site"
		} else if isExportSet(tplVal) {
			eff, source = tplVal, "Template"
			if tplName != "" {
				source = "Template: " + tplName
			}
		} else if def != "" {
			eff = def
			if f.Global {
				source = "Global"
			} else {
				source = "Default"
			}
		} else {
			source = "nicht gesetzt"
		}
		cells := []string{markdownCell(f.Label)}
		if loc {
			cells = append(cells, markdownCell(exportValue(locVal)))
		}
		cells = append(cells,
			markdownCell(exportValue(siteVal)),
			markdownCell(exportValue(tplVal)),
			markdownCell(exportValue(eff)),
			markdownCell(source),
		)
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	b.WriteString("\n")
	switch group {
	case "methods":
		b.WriteString("_Die Liste der erlaubten Methoden wird nur im Modus `custom` angewendet._\n\n")
	case "bots":
		b.WriteString("_Allow-/Block-Listen und Custom Bots werden nur im jeweiligen Bot-Modus angewendet._\n\n")
	}
}

func writeUsersTable(b *strings.Builder, title string, users []db.SiteAuthUser) {
	b.WriteString("### " + title + "\n\n")
	if len(users) == 0 {
		b.WriteString("_Keine Benutzer._\n\n")
		return
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Username < users[j].Username })
	b.WriteString("| Benutzername | Aktiv |\n|---|---|\n")
	for _, u := range users {
		active := "aus"
		if u.Active {
			active = "an"
		}
		b.WriteString("| " + markdownCell(u.Username) + " | " + active + " |\n")
	}
	b.WriteString("\n")
}

func writeRulesTable(b *strings.Builder, title string, rules []db.SiteIPRule) {
	b.WriteString("### " + title + "\n\n")
	if len(rules) == 0 {
		b.WriteString("_Keine IP-Regeln._\n\n")
		return
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Kind == rules[j].Kind {
			return rules[i].Value < rules[j].Value
		}
		return rules[i].Kind < rules[j].Kind
	})
	b.WriteString("| Typ | Wert | Notiz |\n|---|---|---|\n")
	for _, r := range rules {
		b.WriteString("| " + markdownCell(r.Kind) + " | " + markdownCell(r.Value) + " | " + markdownCell(r.Note) + " |\n")
	}
	b.WriteString("\n")
}

// Export writes a Markdown documentation file with the site configuration.
// Values inherited from the template are shown in the Site/Template/Effective
// columns, so the exported file shows both the overrides and the effective
// configuration. Password hashes and certificate keys are never included.
func (h *SiteHandler) Export(c *gin.Context) {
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
	var tpl *db.SiteTemplate
	if site.TemplateID != nil {
		var t db.SiteTemplate
		if err := h.DB.First(&t, "id = ?", *site.TemplateID).Error; err == nil {
			tpl = &t
		}
	}
	var tenant db.Tenant
	_ = h.DB.First(&tenant, "id = ?", site.TenantID).Error
	var cert *db.Certificate
	if site.CertID != nil {
		var cc db.Certificate
		if err := h.DB.First(&cc, "id = ?", *site.CertID).Error; err == nil {
			cert = &cc
		}
	}
	var users []db.SiteAuthUser
	_ = h.DB.Where("site_id = ?", site.ID).Find(&users).Error
	var rules []db.SiteIPRule
	_ = h.DB.Where("site_id = ?", site.ID).Find(&rules).Error
	usersByLoc := map[string][]db.SiteAuthUser{}
	for _, u := range users {
		k := ""
		if u.LocationID != nil {
			k = u.LocationID.String()
		}
		usersByLoc[k] = append(usersByLoc[k], u)
	}
	rulesByLoc := map[string][]db.SiteIPRule{}
	for _, r := range rules {
		k := ""
		if r.LocationID != nil {
			k = r.LocationID.String()
		}
		rulesByLoc[k] = append(rulesByLoc[k], r)
	}

	siteCopy := site
	siteCopy.Locations = nil
	siteMap := jsonMap(siteCopy)
	tplMap := jsonMap(tpl)
	tplName := ""
	if tpl != nil {
		tplName = tpl.Name
	}
	defaults := h.exportDefaults()

	sort.Slice(site.Locations, func(i, j int) bool { return site.Locations[i].PathPrefix < site.Locations[j].PathPrefix })

	var b strings.Builder
	b.WriteString("# Bastion Site-Export: " + site.Domain + "\n\n")
	b.WriteString("| Feld | Wert |\n|---|---|\n")
	row := func(label, value string) {
		b.WriteString("| " + markdownCell(label) + " | " + markdownCell(value) + " |\n")
	}
	row("Exportiert", time.Now().Format("2006-01-02 15:04:05 MST"))
	if h.Version != "" {
		row("Bastion-Version", h.Version)
	}
	row("Site-ID", site.ID.String())
	row("Tenant", tenant.Name+" ("+site.TenantID.String()+")")
	if tpl != nil {
		row("Template", tpl.Name+" ("+tpl.ID.String()+")")
		if strings.TrimSpace(tpl.Description) != "" {
			row("Template-Beschreibung", tpl.Description)
		}
	} else {
		row("Template", "kein Template")
	}
	status := "deaktiviert"
	if site.Enabled {
		status = "aktiv"
	}
	row("Status", status)
	row("Primäre Domain", site.Domain)
	row("Alias-Domains", strings.Join(site.ExtraDomains, ", "))
	if cert != nil {
		valid := ""
		if cert.NotBefore != nil && cert.NotAfter != nil {
			valid = cert.NotBefore.Local().Format("2006-01-02") + " – " + cert.NotAfter.Local().Format("2006-01-02")
		}
		row("Zertifikat", cert.Domain+" · "+cert.Source+" · "+cert.Issuer+" · "+valid)
	} else {
		row("Zertifikat", "nicht zugewiesen")
	}
	b.WriteString("\n")

	for _, g := range exportGroupTitles {
		writeExportGroup(&b, g.Title, g.Key, siteMap, tplMap, nil, tplName, false, defaults)
	}
	writeUsersTable(&b, "Benutzer (Site)", usersByLoc[""])
	writeRulesTable(&b, "IP-Regeln (Site)", rulesByLoc[""])

	for _, loc := range site.Locations {
		b.WriteString("## Location `" + loc.PathPrefix + "`\n\n")
		locStatus := "deaktiviert"
		if loc.Enabled {
			locStatus = "aktiv"
		}
		b.WriteString("- Status: " + locStatus + "\n")
		b.WriteString("- Auth-Benutzer-Modus: " + loc.AuthUsersMode + "\n")
		b.WriteString("- IP-Regeln-Modus: " + loc.IPRulesMode + "\n\n")
		locMap := jsonMap(loc)
		for _, g := range exportGroupTitles {
			writeExportGroup(&b, "Location: "+g.Title, g.Key, siteMap, tplMap, locMap, tplName, true, defaults)
		}
		effUsers := usersByLoc[""]
		if strings.EqualFold(loc.AuthUsersMode, "own") {
			effUsers = usersByLoc[loc.ID.String()]
		}
		effRules := rulesByLoc[""]
		if strings.EqualFold(loc.IPRulesMode, "own") {
			effRules = rulesByLoc[loc.ID.String()]
		}
		writeUsersTable(&b, "Benutzer (Location)", effUsers)
		writeRulesTable(&b, "IP-Regeln (Location)", effRules)
	}

	b.WriteString("---\n\n")
	b.WriteString("_Hinweis: Die Spalte **Effektiv** zeigt den aufgelösten Wert inklusive Template-Vererbung. ")
	b.WriteString("Benutzer-Passwort-Hashes und Zertifikatsschlüssel sind nicht enthalten._\n")

	filename := "site-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, site.Domain) + ".md"
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "text/markdown; charset=utf-8", []byte(b.String()))
}
