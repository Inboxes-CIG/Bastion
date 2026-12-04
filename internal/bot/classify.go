package bot

import (
	"fmt"
	"regexp"
	"strings"
)

type AgentInfo struct {
	Label    string
	BotID    string
	Category string
	IsBot    bool
}

var (
	reBotLike    = regexp.MustCompile(`(?i)(bot|crawler|spider|slurp|scraper|fetcher|archiver)`)
	reHeadless   = regexp.MustCompile(`(?i)HeadlessChrome/([\d.]+)`)
	reEdge       = regexp.MustCompile(`(?i)Edg(?:A|iOS)?/([\d.]+)`)
	reOpera      = regexp.MustCompile(`(?i)OPR/([\d.]+)`)
	reChrome     = regexp.MustCompile(`(?i)Chrome/([\d.]+)`)
	reFirefox    = regexp.MustCompile(`(?i)Firefox/([\d.]+)`)
	reSafari     = regexp.MustCompile(`(?i)Version/([\d.]+).*Safari/`)
	reCurl       = regexp.MustCompile(`(?i)^curl/([\d.]+)`)
	reWget       = regexp.MustCompile(`(?i)^Wget/([\d.]+)`)
	rePythonReq  = regexp.MustCompile(`(?i)^python-requests/([\d.]+)`)
	reGoHTTP     = regexp.MustCompile(`(?i)^Go-http-client/([\d.]+)`)
	reOkHTTP     = regexp.MustCompile(`(?i)^okhttp/([\d.]+)`)
	rePostman    = regexp.MustCompile(`(?i)^PostmanRuntime/([\d.]+)`)
	reInsomnia   = regexp.MustCompile(`(?i)^insomnia/([\d.]+)`)
	reAxios      = regexp.MustCompile(`(?i)^axios/([\d.]+)`)
	reNodeFetch  = regexp.MustCompile(`(?i)^(node-fetch|undici)/([\d.]+)`)
	reApacheHTTP = regexp.MustCompile(`(?i)^Apache-HttpClient/([\d.]+)`)
	reJava       = regexp.MustCompile(`(?i)^Java/([\d.]+)`)
	rePerl       = regexp.MustCompile(`(?i)^libwww-perl/([\d.]+)`)
)

// Classify returns a readable label for the user agent and marks known or
// bot-like clients. Browser and tool labels are normalized for statistics; an
// unknown bot-like UA keeps a truncated user agent so it can still be
// investigated.
func Classify(ua string) AgentInfo {
	if b := Detect(ua); b != nil {
		return AgentInfo{Label: b.Name, BotID: b.ID, Category: b.Category, IsBot: true}
	}
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return AgentInfo{Label: "(unbekannt)"}
	}
	if reBotLike.MatchString(ua) {
		return AgentInfo{Label: shortUA(ua), Category: "unknown", IsBot: true}
	}
	return AgentInfo{Label: browserLabel(ua)}
}

func shortUA(ua string) string {
	ua = strings.Join(strings.Fields(ua), " ")
	if len(ua) > 120 {
		return ua[:120] + "…"
	}
	return ua
}

func major(ver string) string {
	if i := strings.IndexByte(ver, '.'); i >= 0 {
		return ver[:i]
	}
	return ver
}

func matchVersion(re *regexp.Regexp, ua string) (string, bool) {
	m := re.FindStringSubmatch(ua)
	if len(m) < 2 {
		return "", false
	}
	if len(m) >= 3 && m[2] != "" {
		return major(m[2]), true
	}
	return major(m[1]), true
}

func browserLabel(ua string) string {
	if ver, ok := matchVersion(reHeadless, ua); ok {
		return withOS("Chrome Headless", ver, ua)
	}
	if ver, ok := matchVersion(reEdge, ua); ok {
		return withOS("Edge", ver, ua)
	}
	if ver, ok := matchVersion(reOpera, ua); ok {
		return withOS("Opera", ver, ua)
	}
	if ver, ok := matchVersion(reChrome, ua); ok {
		return withOS("Chrome", ver, ua)
	}
	if ver, ok := matchVersion(reFirefox, ua); ok {
		return withOS("Firefox", ver, ua)
	}
	if ver, ok := matchVersion(reSafari, ua); ok {
		return withOS("Safari", ver, ua)
	}
	if ver, ok := matchVersion(reCurl, ua); ok {
		return "curl " + ver
	}
	if ver, ok := matchVersion(reWget, ua); ok {
		return "Wget " + ver
	}
	if ver, ok := matchVersion(rePythonReq, ua); ok {
		return "Python requests " + ver
	}
	if ver, ok := matchVersion(reGoHTTP, ua); ok {
		return "Go HTTP client " + ver
	}
	if ver, ok := matchVersion(reOkHTTP, ua); ok {
		return "OkHttp " + ver
	}
	if ver, ok := matchVersion(rePostman, ua); ok {
		return "Postman " + ver
	}
	if ver, ok := matchVersion(reInsomnia, ua); ok {
		return "Insomnia " + ver
	}
	if ver, ok := matchVersion(reAxios, ua); ok {
		return "axios " + ver
	}
	if ver, ok := matchVersion(reNodeFetch, ua); ok {
		return "Node fetch " + ver
	}
	if ver, ok := matchVersion(reApacheHTTP, ua); ok {
		return "Apache HttpClient " + ver
	}
	if ver, ok := matchVersion(reJava, ua); ok {
		return "Java " + ver
	}
	if ver, ok := matchVersion(rePerl, ua); ok {
		return "Perl LWP " + ver
	}
	if strings.Contains(strings.ToLower(ua), "python-urllib") {
		return "Python urllib"
	}
	if strings.Contains(strings.ToLower(ua), "libwww-perl") {
		return "Perl LWP"
	}
	if strings.Contains(ua, "Mozilla/5.0") {
		return withOS("Browser (unbekannt)", "", ua)
	}
	return shortUA(ua)
}

func withOS(name, ver, ua string) string {
	label := name
	if ver != "" {
		label += " " + ver
	}
	if os := osName(ua); os != "" {
		label += " · " + os
	}
	return label
}

func osName(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "windows"):
		return "Windows"
	case strings.Contains(l, "android"):
		return "Android"
	case strings.Contains(l, "iphone"), strings.Contains(l, "ipad"), strings.Contains(l, "ipod"):
		return "iOS"
	case strings.Contains(l, "cros"):
		return "ChromeOS"
	case strings.Contains(l, "mac os x"), strings.Contains(l, "macintosh"):
		return "macOS"
	case strings.Contains(l, "linux"):
		return "Linux"
	}
	return ""
}

func (a AgentInfo) String() string {
	return fmt.Sprintf("%s (bot=%t)", a.Label, a.IsBot)
}
