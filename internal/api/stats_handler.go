package api

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/inboxes-cig/bastion/internal/accesslog"
	"github.com/inboxes-cig/bastion/internal/auth"
	"github.com/inboxes-cig/bastion/internal/db"
	"github.com/inboxes-cig/bastion/internal/system"
	"gorm.io/gorm"
)

type StatsHandler struct {
	DB  *gorm.DB
	Log *accesslog.Logger
}

type certExpiry struct {
	ID       string     `json:"id"`
	Domain   string     `json:"domain"`
	NotAfter *time.Time `json:"not_after"`
	Source   string     `json:"source"`
}

func (h *StatsHandler) Get(c *gin.Context) {
	cl := auth.ClaimsFromContext(c)
	super := cl != nil && cl.RoleName == "superadmin"

	scope := func(q *gorm.DB) *gorm.DB {
		if super {
			return q
		}
		if cl != nil && cl.TenantID != nil {
			return q.Where("tenant_id = ?", *cl.TenantID)
		}
		return q.Where("1 = 0")
	}

	var sites, certs, users, tenants, rules, templates int64
	scope(h.DB.Model(&db.Site{})).Count(&sites)
	scope(h.DB.Model(&db.Certificate{})).Count(&certs)
	scope(h.DB.Model(&db.User{})).Count(&users)
	if super {
		h.DB.Model(&db.Tenant{}).Count(&tenants)
	}
	scope(h.DB.Model(&db.GeoIPRule{})).Count(&rules)
	scope(h.DB.Model(&db.SiteTemplate{})).Count(&templates)

	var expiring []db.Certificate
	q := scope(h.DB.Model(&db.Certificate{}))
	q.Where("not_after IS NOT NULL AND not_after < ?", time.Now().Add(30*24*time.Hour)).
		Order("not_after ASC").Limit(10).Find(&expiring)

	list := []certExpiry{}
	for _, e := range expiring {
		list = append(list, certExpiry{ID: e.ID.String(), Domain: e.Domain, NotAfter: e.NotAfter, Source: e.Source})
	}

	resp := gin.H{
		"sites":          sites,
		"certs":          certs,
		"users":          users,
		"tenants":        tenants,
		"rules":          rules,
		"templates":      templates,
		"expiring_certs": list,
	}

	if h.Log != nil {
		if super {
			resp["metrics"] = h.Log.Stats()
			resp["traffic_24h"] = h.Log.StatsFor(time.Now().Add(-24 * time.Hour))
		} else {
			domains, _ := tenantDomains(c, h.DB)
			empty := accesslog.Stats{ByStatus: map[string]int64{}, ByReason: map[string]int64{}}
			if len(domains) > 0 {
				resp["traffic_24h"] = h.Log.StatsForDomains(time.Now().Add(-24*time.Hour), domains)
			} else {
				resp["traffic_24h"] = empty
			}
			resp["metrics"] = empty
		}
	}
	if super {
		resp["system"] = system.Snapshot()
	}
	OK(c, resp)
}

func (h *StatsHandler) SiteStats(c *gin.Context) {
	rng := c.DefaultQuery("range", "24h")
	now := time.Now()
	var since time.Time
	switch rng {
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "30d":
		since = now.AddDate(0, 0, -30)
	case "all":
		// zero value = everything that is retained
	default:
		rng = "24h"
		since = now.Add(-24 * time.Hour)
	}

	page := 1
	if n, err := strconv.Atoi(c.DefaultQuery("page", "1")); err == nil && n > 0 {
		page = n
	}
	limit := 10
	if n, err := strconv.Atoi(c.DefaultQuery("limit", "10")); err == nil && n > 0 {
		limit = n
	}
	if limit > 50 {
		limit = 50
	}

	q := h.DB.Model(&db.Site{}).Select("id, domain, tenant_id, extra_domains")
	if !isSuperadmin(c) {
		cl := auth.ClaimsFromContext(c)
		if cl == nil || cl.TenantID == nil {
			OK(c, gin.H{"range": rng, "page": 1, "page_size": limit, "total": 0, "total_pages": 0, "sites": []interface{}{}})
			return
		}
		q = q.Where("tenant_id = ?", *cl.TenantID)
	}
	var sites []db.Site
	if err := q.Find(&sites).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	hostToDomain := map[string]string{}
	for _, s := range sites {
		hostToDomain[strings.ToLower(s.Domain)] = s.Domain
		for _, d := range s.ExtraDomains {
			hostToDomain[strings.ToLower(d)] = s.Domain
		}
	}
	stats := map[string]accesslog.SiteRangeStats{}
	if h.Log != nil && len(hostToDomain) > 0 {
		stats = h.Log.SiteStatsSince(since, hostToDomain)
	}

	needle := strings.ToLower(strings.TrimSpace(c.Query("q")))
	filtered := make([]db.Site, 0, len(sites))
	for _, s := range sites {
		if needle == "" {
			filtered = append(filtered, s)
			continue
		}
		if strings.Contains(strings.ToLower(s.Domain), needle) {
			filtered = append(filtered, s)
			continue
		}
		match := false
		for _, d := range s.ExtraDomains {
			if strings.Contains(strings.ToLower(d), needle) {
				match = true
				break
			}
		}
		if match {
			filtered = append(filtered, s)
		}
	}

	type siteResp struct {
		ID           string           `json:"id"`
		Domain       string           `json:"domain"`
		TenantID     string           `json:"tenant_id"`
		ExtraDomains []string         `json:"extra_domains"`
		Total        int64            `json:"total"`
		Blocked      int64            `json:"blocked"`
		Allowed      int64            `json:"allowed"`
		BlockRate    float64          `json:"block_rate"`
		ByStatus     map[string]int64 `json:"by_status"`
		ByReason     map[string]int64 `json:"by_reason"`
	}
	out := make([]siteResp, 0, len(filtered))
	for _, s := range filtered {
		st := stats[s.Domain]
		if st.ByStatus == nil {
			st.ByStatus = map[string]int64{}
		}
		if st.ByReason == nil {
			st.ByReason = map[string]int64{}
		}
		rate := 0.0
		if st.Total > 0 {
			rate = float64(st.Blocked) / float64(st.Total) * 100
		}
		out = append(out, siteResp{
			ID:           s.ID.String(),
			Domain:       s.Domain,
			TenantID:     s.TenantID.String(),
			ExtraDomains: []string(s.ExtraDomains),
			Total:        st.Total,
			Blocked:      st.Blocked,
			Allowed:      st.Allowed,
			BlockRate:    math.Round(rate*10) / 10,
			ByStatus:     st.ByStatus,
			ByReason:     st.ByReason,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total == out[j].Total {
			return out[i].Domain < out[j].Domain
		}
		return out[i].Total > out[j].Total
	})

	total := len(out)
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
		if page > totalPages {
			page = totalPages
		}
	} else {
		page = 1
	}
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	pageSites := out[start:end]

	resp := gin.H{
		"range": rng, "page": page, "page_size": limit,
		"total": total, "total_pages": totalPages, "sites": pageSites,
	}
	if since.IsZero() {
		resp["since"] = nil
	} else {
		resp["since"] = since
	}
	OK(c, resp)
}

// Top returns the most frequent blocked/allowed IPs and agents for a time
// range, optionally filtered by site, IP and agent.
func (h *StatsHandler) Top(c *gin.Context) {
	cl := auth.ClaimsFromContext(c)
	if cl == nil {
		Unauthorized(c, "unauthorized")
		return
	}
	rng := c.DefaultQuery("range", "24h")
	now := time.Now()
	var since time.Time
	switch rng {
	case "1h":
		since = now.Add(-time.Hour)
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "30d":
		since = now.AddDate(0, 0, -30)
	case "all":
		// zero = all retained logs
	default:
		rng = "24h"
		since = now.Add(-24 * time.Hour)
	}
	limit := 10
	if n, err := strconv.Atoi(c.DefaultQuery("limit", "10")); err == nil {
		limit = n
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}
	site := strings.TrimSpace(c.Query("site"))

	var sites []db.Site
	q := h.DB.Select("id, tenant_id, domain, extra_domains")
	if site != "" {
		q = q.Where("LOWER(domain) = ?", strings.ToLower(site))
	}
	if cl.RoleName != "superadmin" {
		if cl.TenantID == nil {
			OK(c, accesslog.TopStats{Since: since, BlockedIPs: []accesslog.IPStat{}, AllowedIPs: []accesslog.IPStat{}, Agents: []accesslog.AgentStat{}})
			return
		}
		q = q.Where("tenant_id = ?", *cl.TenantID)
	}
	if err := q.Find(&sites).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	if site != "" && len(sites) == 0 {
		NotFound(c, "site not found")
		return
	}
	var domains map[string]bool
	if !(cl.RoleName == "superadmin" && site == "") {
		domains = map[string]bool{}
		for _, s := range sites {
			domains[strings.ToLower(s.Domain)] = true
			for _, d := range s.ExtraDomains {
				domains[strings.ToLower(d)] = true
			}
		}
	}

	res := accesslog.TopStats{Since: since, BlockedIPs: []accesslog.IPStat{}, AllowedIPs: []accesslog.IPStat{}, Agents: []accesslog.AgentStat{}}
	if h.Log != nil {
		res = h.Log.TopStatsSince(accesslog.TopQuery{
			Since:       since,
			Domains:     domains,
			IPFilter:    c.Query("ip"),
			AgentFilter: c.Query("agent"),
			Limit:       limit,
		})
	}
	OK(c, res)
}

func (h *StatsHandler) LogFiles(c *gin.Context) {
	if h.Log == nil || !isSuperadmin(c) {
		OK(c, []accesslog.LogFile{})
		return
	}
	files, err := h.Log.Files()
	if err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, files)
}

// LogWorkers returns the worker names for the log filter.
func (h *StatsHandler) LogWorkers(c *gin.Context) {
	var names []string
	if err := h.DB.Model(&db.Worker{}).Order("name").Pluck("name", &names).Error; err != nil {
		InternalError(c, err.Error())
		return
	}
	OK(c, names)
}

func (h *StatsHandler) Logs(c *gin.Context) {
	if h.Log == nil {
		OK(c, []accesslog.Entry{})
		return
	}
	site := c.Query("site")
	q := accesslog.Query{
		Site:   site,
		Search: c.Query("q"),
		Reason: c.Query("reason"),
		Worker: c.Query("worker"),
	}
	// Admin/GUI entries are hidden by default. Selecting the "(admin)"
	// pseudo-site shows them; the site filter then limits the result to them.
	if site != "(admin)" {
		q.ExcludeAdmin = true
	}
	if !isSuperadmin(c) {
		domains, ok := tenantDomains(c, h.DB)
		if !ok || len(domains) == 0 {
			OK(c, []accesslog.Entry{})
			return
		}
		q.Domains = domains
	}
	if b := c.Query("blocked"); b == "true" || b == "false" {
		v := b == "true"
		q.Blocked = &v
	}
	if s := c.Query("status"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			q.Status = n
		}
	}
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			q.Limit = n
		}
	}
	if o := c.Query("offset"); o != "" {
		if n, err := strconv.Atoi(o); err == nil && n > 0 {
			q.Offset = n
		}
	}
	if file := c.Query("file"); file != "" {
		if !isSuperadmin(c) {
			Forbidden(c, "forbidden")
			return
		}
		entries, total := h.Log.QueryFile(file, q)
		accesslog.AnnotateEntries(entries)
		c.Header("X-Total-Count", strconv.Itoa(total))
		OK(c, entries)
		return
	}
	entries, total := h.Log.Query(q)
	accesslog.AnnotateEntries(entries)
	c.Header("X-Total-Count", strconv.Itoa(total))
	OK(c, entries)
}

type logStreamEvent struct {
	Line   string `json:"line"`
	Status int    `json:"status"`
}

// LogsStream is a superadmin-only live tail of the access log. It emits
// newline-delimited JSON objects: {"line":"...","status":200} for log lines
// and {"heartbeat":true} as keepalive. The status is sent separately so the
// client does not have to parse it out of the combined-log line.
func (h *StatsHandler) LogsStream(c *gin.Context) {
	if !isSuperadmin(c) {
		Forbidden(c, "forbidden")
		return
	}
	if h.Log == nil {
		c.Status(204)
		return
	}

	q := accesslog.Query{
		Site:         c.Query("site"),
		Search:       c.Query("q"),
		Reason:       c.Query("reason"),
		Worker:       c.Query("worker"),
		ExcludeAdmin: c.Query("hide_admin") == "true",
		Limit:        200,
	}
	if b := c.Query("blocked"); b == "true" || b == "false" {
		v := b == "true"
		q.Blocked = &v
	}
	if s := c.Query("status"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			q.Status = n
		}
	}

	_, ch, cancel := h.Log.Subscribe()
	defer cancel()

	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(200)
	flush := func() {
		if f, ok := c.Writer.(interface{ Flush() }); ok {
			f.Flush()
		}
	}
	writeEvent := func(v interface{}) bool {
		b, err := json.Marshal(v)
		if err != nil {
			return false
		}
		b = append(b, '\n')
		if _, err := c.Writer.Write(b); err != nil {
			return false
		}
		flush()
		return true
	}

	var maxSeq uint64
	recent, _ := h.Log.Query(q)
	for i := len(recent) - 1; i >= 0; i-- {
		if !writeEvent(logStreamEvent{Line: accesslog.FormatCombined(recent[i]), Status: recent[i].Status}) {
			return
		}
		if recent[i].Seq > maxSeq {
			maxSeq = recent[i].Seq
		}
	}

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case e, ok := <-ch:
			if !ok {
				return
			}
			if e.Seq != 0 && e.Seq <= maxSeq {
				continue
			}
			if !accesslog.Matches(e, q) {
				continue
			}
			maxSeq = e.Seq
			if !writeEvent(logStreamEvent{Line: accesslog.FormatCombined(e), Status: e.Status}) {
				return
			}
		case <-ticker.C:
			if !writeEvent(map[string]bool{"heartbeat": true}) {
				return
			}
		case <-c.Request.Context().Done():
			return
		}
	}
}
