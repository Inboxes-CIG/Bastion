package waf

import (
	"bytes"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Match describes the first WAF rule that matched a request.
type Match struct {
	Category string
	Rule     string
}

type rule struct {
	category string
	id       string
	re       *regexp.Regexp
}

var rules = []rule{
	{category: "xss", id: "xss-script-tag", re: regexp.MustCompile(`(?i)<\s*script(?:\s|>)`)},
	{category: "xss", id: "xss-event-handler", re: regexp.MustCompile(`(?i)\bon(?:error|load|click|mouseover|focus|submit|animationstart)\s*=`)},
	{category: "xss", id: "xss-javascript-uri", re: regexp.MustCompile(`(?i)\bjavascript\s*:`)},
	{category: "xss", id: "xss-dangerous-tag", re: regexp.MustCompile(`(?i)<\s*(?:iframe|object|embed|svg)\b`)},
	{category: "xss", id: "xss-dom-sink", re: regexp.MustCompile(`(?i)\b(?:document\.cookie|window\.location|eval\s*\(|alert\s*\()`)},

	{category: "sqli", id: "sqli-union-select", re: regexp.MustCompile(`(?i)\bunion\b[\s\S]{0,80}\bselect\b`)},
	{category: "sqli", id: "sqli-time-based", re: regexp.MustCompile(`(?i)\b(?:sleep|benchmark|pg_sleep)\s*\(`)},
	{category: "sqli", id: "sqli-information-schema", re: regexp.MustCompile(`(?i)\binformation_schema\b`)},
	{category: "sqli", id: "sqli-file-access", re: regexp.MustCompile(`(?i)\b(?:xp_cmdshell|load_file|into\s+outfile)\b`)},
	{category: "sqli", id: "sqli-tautology", re: regexp.MustCompile(`(?i)(?:'|")\s*(?:or|and)\s+['"]?\w+['"]?\s*=\s*['"]?\w+`)},
	{category: "sqli", id: "sqli-drop-table", re: regexp.MustCompile(`(?i)\b(?:drop|truncate)\s+table\b`)},

	{category: "lfi", id: "lfi-path-traversal", re: regexp.MustCompile(`(?:^|[\\/])\.\.(?:[\\/]|$)`)},
	{category: "lfi", id: "lfi-sensitive-file", re: regexp.MustCompile(`(?i)(?:^|[\\/])(?:etc[\\/](?:passwd|shadow|group|hosts)|proc[\\/]self[\\/](?:environ|cmdline)|windows[\\/](?:win\.ini|system32)|boot\.ini|win\.ini)`)},
	{category: "lfi", id: "lfi-wrapper", re: regexp.MustCompile(`(?i)\b(?:php|file|data|expect|zip|phar|glob|compress\.zlib)://`)},
	{category: "lfi", id: "lfi-null-byte", re: regexp.MustCompile("\x00")},
}

// InspectRequest scans the URL, a few common headers and (when safe) the
// request body. The body is restored so the upstream still receives it.
func InspectRequest(r *http.Request, maxBody int) Match {
	if r == nil {
		return Match{}
	}
	values := []string{
		r.URL.Path,
		r.URL.RawQuery,
		r.Header.Get("User-Agent"),
		r.Header.Get("Referer"),
		r.Header.Get("Cookie"),
	}
	if m := inspectValues(values); m.Rule != "" {
		return m
	}
	if body, ok := readBody(r, maxBody); ok && len(body) > 0 {
		return inspectValues([]string{string(body)})
	}
	return Match{}
}

func inspectValues(values []string) Match {
	for _, value := range values {
		for _, variant := range variants(value) {
			for _, r := range rules {
				if r.re.MatchString(variant) {
					return Match{Category: r.category, Rule: r.id}
				}
			}
		}
	}
	return Match{}
}

// variants decodes URL/HTML encoding a few times so simple evasion does not
// hide an otherwise obvious payload.
func variants(s string) []string {
	out := make([]string, 0, 5)
	seen := map[string]bool{}
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	add(s)
	cur := s
	for i := 0; i < 3; i++ {
		next, err := url.QueryUnescape(cur)
		if err != nil || next == cur {
			break
		}
		cur = next
		add(cur)
	}
	add(html.UnescapeString(cur))

	// PathUnescape keeps '+' literal, unlike QueryUnescape, and catches
	// encoded traversal in path segments.
	cur = s
	for i := 0; i < 3; i++ {
		next, err := url.PathUnescape(cur)
		if err != nil || next == cur {
			break
		}
		cur = next
		add(cur)
	}
	add(html.UnescapeString(cur))
	return out
}

func readBody(r *http.Request, max int) ([]byte, bool) {
	if max <= 0 || r.Body == nil {
		return nil, false
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return nil, false
	}
	if r.Header.Get("Content-Encoding") != "" || !scannableContentType(r.Header.Get("Content-Type")) {
		return nil, false
	}

	// Read one byte beyond the scan window, then put the complete stream back.
	limit := int64(max) + 1
	body, err := io.ReadAll(io.LimitReader(r.Body, limit))
	if err != nil && len(body) == 0 {
		return nil, false
	}
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
	if len(body) > max {
		body = body[:max]
	}
	return body, true
}

func scannableContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	if ct == "" {
		return true
	}
	if strings.HasPrefix(ct, "multipart/") ||
		strings.HasPrefix(ct, "image/") ||
		strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "video/") ||
		strings.HasPrefix(ct, "font/") ||
		ct == "application/octet-stream" ||
		ct == "application/pdf" ||
		ct == "application/zip" ||
		ct == "application/gzip" {
		return false
	}
	return strings.HasPrefix(ct, "text/") ||
		ct == "application/json" ||
		ct == "application/xml" ||
		ct == "application/xhtml+xml" ||
		ct == "application/x-www-form-urlencoded" ||
		ct == "application/graphql" ||
		ct == "application/javascript"
}
