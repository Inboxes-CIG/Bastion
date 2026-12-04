package traffic

import (
	"fmt"
	"html"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/inboxes-cig/bastion/internal/db"
)

const (
	ModeInherit = "inherit"
	ModeAll     = "all"
	ModeCustom  = "custom"
)

var methodOrder = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

var knownMethods = func() map[string]bool {
	m := map[string]bool{}
	for _, v := range methodOrder {
		m[v] = true
	}
	return m
}()

func NormalizeMode(mode, def string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "":
		return def
	case ModeInherit, ModeAll, ModeCustom:
		return strings.ToLower(strings.TrimSpace(mode))
	}
	return ""
}

// NormalizeMethods validates the method allowlist and returns a normalized
// mode and list. For non-custom modes the list is cleared.
func NormalizeMethods(mode string, methods []string, allowInherit bool) (string, []string, error) {
	def := ModeAll
	if allowInherit {
		def = ModeInherit
	}
	m := NormalizeMode(mode, def)
	if m == "" {
		return "", nil, fmt.Errorf("invalid methods_mode")
	}
	if m == ModeInherit && !allowInherit {
		m = ModeAll
	}
	if m != ModeCustom {
		return m, nil, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(methods))
	for _, raw := range methods {
		v := strings.ToUpper(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		if !knownMethods[v] {
			return "", nil, fmt.Errorf("unsupported method %q", raw)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return "", nil, fmt.Errorf("at least one method is required for custom mode")
	}
	sort.Slice(out, func(i, j int) bool {
		return methodRank(out[i]) < methodRank(out[j])
	})
	return m, out, nil
}

func methodRank(m string) int {
	for i, v := range methodOrder {
		if v == m {
			return i
		}
	}
	return len(methodOrder)
}

// EffectiveMethods resolves the method policy from location, site and template.
func EffectiveMethods(locMode string, locMethods []string, siteMode string, siteMethods []string, tmplMode string, tmplMethods []string) (string, []string) {
	if m := NormalizeMode(locMode, ""); m != "" && m != ModeInherit {
		return m, locMethods
	}
	if m := NormalizeMode(siteMode, ""); m != "" && m != ModeInherit {
		return m, siteMethods
	}
	if m := NormalizeMode(tmplMode, ModeAll); m == ModeCustom {
		return ModeCustom, tmplMethods
	}
	return ModeAll, nil
}

// Allowed reports whether method is allowed and, if not, returns the value
// for the Allow header. Custom mode with an empty list is fail-open.
func Allowed(method, mode string, methods []string) (bool, []string) {
	if mode != ModeCustom || len(methods) == 0 {
		return true, nil
	}
	set := map[string]bool{}
	for _, m := range methods {
		set[strings.ToUpper(strings.TrimSpace(m))] = true
	}
	if set["GET"] {
		set["HEAD"] = true
	}
	if set[strings.ToUpper(strings.TrimSpace(method))] {
		return true, nil
	}
	allow := make([]string, 0, len(set))
	for _, m := range methodOrder {
		if set[m] {
			allow = append(allow, m)
		}
	}
	return false, allow
}

// MatchRedirect returns the longest matching enabled rule, or nil.
func MatchRedirect(rules []db.RedirectRule, requestPath string) *db.RedirectRule {
	var best *db.RedirectRule
	for i := range rules {
		r := &rules[i]
		if !r.Enabled || r.From == "" {
			continue
		}
		match := strings.ToLower(strings.TrimSpace(r.Match))
		if match == "" {
			match = "prefix"
		}
		if match == "exact" {
			if requestPath != r.From {
				continue
			}
		} else if !prefixMatch(requestPath, r.From) {
			continue
		}
		if best == nil || len(r.From) > len(best.From) {
			best = r
		}
	}
	return best
}

func prefixMatch(requestPath, from string) bool {
	if from == "/" {
		return true
	}
	from = strings.TrimSuffix(from, "/")
	if requestPath == from {
		return true
	}
	return strings.HasPrefix(requestPath, from+"/")
}

// RedirectLocation builds the target URL, optionally preserving the path
// suffix and the original query string.
func RedirectLocation(r db.RedirectRule, requestPath, rawQuery string) string {
	to := strings.TrimSpace(r.To)
	if r.PreservePath && strings.ToLower(strings.TrimSpace(r.Match)) != "exact" {
		from := strings.TrimSuffix(r.From, "/")
		rem := requestPath
		if from != "" {
			rem = strings.TrimPrefix(requestPath, from)
		}
		rem = strings.TrimPrefix(rem, "/")
		if rem != "" {
			if strings.HasSuffix(to, "/") {
				to += rem
			} else {
				to += "/" + rem
			}
		}
	}
	if r.KeepQuery && rawQuery != "" {
		if strings.Contains(to, "?") {
			to += "&" + rawQuery
		} else {
			to += "?" + rawQuery
		}
	}
	return to
}

// ValidateRedirects normalizes and validates a redirect list.
func ValidateRedirects(in []db.RedirectRule) ([]db.RedirectRule, error) {
	if len(in) > 50 {
		return nil, fmt.Errorf("at most 50 redirect rules are allowed")
	}
	out := make([]db.RedirectRule, 0, len(in))
	for i, r := range in {
		r.From = strings.TrimSpace(r.From)
		r.To = strings.TrimSpace(r.To)
		r.Match = strings.ToLower(strings.TrimSpace(r.Match))
		if r.Match == "" {
			r.Match = "prefix"
		}
		if r.Match != "prefix" && r.Match != "exact" {
			return nil, fmt.Errorf("rule %d: match must be prefix or exact", i+1)
		}
		if r.From == "" || !strings.HasPrefix(r.From, "/") {
			return nil, fmt.Errorf("rule %d: from must start with /", i+1)
		}
		if strings.ContainsAny(r.From, "?#") || len(r.From) > 512 {
			return nil, fmt.Errorf("rule %d: invalid from path", i+1)
		}
		if r.To == "" || len(r.To) > 2048 || strings.ContainsAny(r.To, "\r\n") {
			return nil, fmt.Errorf("rule %d: invalid target", i+1)
		}
		if r.Status == 0 {
			r.Status = 301
		}
		switch r.Status {
		case 301, 302, 307, 308:
		default:
			return nil, fmt.Errorf("rule %d: status must be 301, 302, 307 or 308", i+1)
		}
		if strings.HasPrefix(r.To, "/") {
			// relative target
		} else {
			u, err := url.Parse(r.To)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, fmt.Errorf("rule %d: target must be an absolute http(s) URL or start with /", i+1)
			}
		}
		if r.To == r.From {
			return nil, fmt.Errorf("rule %d: redirect loop", i+1)
		}
		if r.PreservePath && strings.HasPrefix(r.To, strings.TrimSuffix(r.From, "/")+"/") {
			return nil, fmt.Errorf("rule %d: redirect loop with preserved path", i+1)
		}
		out = append(out, r)
	}
	return out, nil
}

func ValidateMaintenance(page string, retryAfter int) error {
	if len(page) > 256*1024 {
		return fmt.Errorf("maintenance page too large (max 256 KiB)")
	}
	if retryAfter != 0 && (retryAfter < 1 || retryAfter > 86400) {
		return fmt.Errorf("maintenance_retry_after must be between 1 and 86400")
	}
	return nil
}

// MaintenanceHTML renders the configured page or a small built-in fallback.
func MaintenanceHTML(domain, page string, retryAfter int) string {
	if strings.TrimSpace(page) != "" {
		return strings.NewReplacer(
			"{{site}}", html.EscapeString(domain),
			"{{retry_after}}", strconv.Itoa(retryAfter),
		).Replace(page)
	}
	return `<!doctype html><html lang="de"><meta charset="utf-8"><title>Wartungsarbeiten</title>` +
		`<body style="font-family:system-ui,sans-serif;background:#f8fafc;color:#1e293b;padding:3rem;text-align:center">` +
		`<h1 style="font-size:1.4rem">Wartungsarbeiten</h1>` +
		`<p style="color:#64748b">` + html.EscapeString(domain) + ` ist vorübergehend nicht erreichbar. Bitte versuche es in ` +
		strconv.Itoa(retryAfter) + ` Sekunden erneut.</p></body></html>`
}
