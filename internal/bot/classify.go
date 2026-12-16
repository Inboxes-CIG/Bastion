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
	reCompatible     = regexp.MustCompile(`(?i)compatible;\s*([^;)]+)`)
	reCompatibleOnly = regexp.MustCompile(`(?i)\(compatible\)`)
	reIE             = regexp.MustCompile(`(?i)\bMSIE\s+[\d.]+|\bTrident/`)
	reIEVersion      = regexp.MustCompile(`(?i)(?:MSIE\s+|rv:)([\d.]+)`)
	reBrowserToken   = regexp.MustCompile(`(?i)Edg(?:A|iOS)?/|OPR/|OPiOS/|HeadlessChrome/|Chrome/|CriOS/|FxiOS/|Firefox/|Safari/|SamsungBrowser/|YaBrowser/|Vivaldi/|UCBrowser/|HuaweiBrowser/|MiuiBrowser/|DuckDuckGo/|Whale/|AlohaBrowser/|Electron/|MSIE\s+[\d.]+|Trident/|Konqueror/`)
	reBotKeyword     = regexp.MustCompile(`(?i)(?:bot|crawler|spider|slurp|scraper|fetcher|archiver|scanner|indexer|checker|snooper|watcher)(?:[/\s;)_-]|$)`)
	reBotName        = regexp.MustCompile(`(?i)([A-Za-z0-9_.-]*(?:bot|crawler|spider|slurp|scraper|fetcher|archiver|scanner|indexer|checker|snooper|watcher)[A-Za-z0-9_.-]*)`)
	reScannerToken   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:zgrab|l9scan|leakix|infrawatch|palo alto networks|recordedfuture|wpbot|cms-checker|wp-safe-scanner|nextjs-ct-watch)(?:[^a-z0-9]|$)`)

	reHeadless   = regexp.MustCompile(`(?i)HeadlessChrome/([\d.]+)`)
	reEdge       = regexp.MustCompile(`(?i)Edg(?:A|iOS)?/([\d.]+)`)
	reOpera      = regexp.MustCompile(`(?i)(?:OPR|OPiOS)/([\d.]+)`)
	reSamsung    = regexp.MustCompile(`(?i)SamsungBrowser/([\d.]+)`)
	reYandex     = regexp.MustCompile(`(?i)YaBrowser/([\d.]+)`)
	reVivaldi    = regexp.MustCompile(`(?i)Vivaldi/([\d.]+)`)
	reUC         = regexp.MustCompile(`(?i)UCBrowser/([\d.]+)`)
	reHuawei     = regexp.MustCompile(`(?i)HuaweiBrowser/([\d.]+)`)
	reMiui       = regexp.MustCompile(`(?i)MiuiBrowser/([\d.]+)`)
	reDuckDuckGo = regexp.MustCompile(`(?i)DuckDuckGo/([\d.]+)`)
	reWhale      = regexp.MustCompile(`(?i)Whale/([\d.]+)`)
	reAloha      = regexp.MustCompile(`(?i)AlohaBrowser/([\d.]+)`)
	reElectron   = regexp.MustCompile(`(?i)Electron/([\d.]+)`)
	reChrome     = regexp.MustCompile(`(?i)Chrome/([\d.]+)`)
	reCriOS      = regexp.MustCompile(`(?i)CriOS/([\d.]+)`)
	reFirefox    = regexp.MustCompile(`(?i)Firefox/([\d.]+)`)
	reFxiOS      = regexp.MustCompile(`(?i)FxiOS/([\d.]+)`)
	reSafari     = regexp.MustCompile(`(?i)Version/([\d.]+).*Safari/`)
	reAndroidWV  = regexp.MustCompile(`(?i); wv\)`)

	reCurl        = regexp.MustCompile(`(?i)^curl/([\d.]+)`)
	reWget        = regexp.MustCompile(`(?i)^Wget/([\d.]+)`)
	rePythonReq   = regexp.MustCompile(`(?i)^python-requests/([\d.]+)`)
	rePythonHTTPX = regexp.MustCompile(`(?i)^python-httpx/([\d.]+)`)
	rePythonAio   = regexp.MustCompile(`(?i)aiohttp/([\d.]+)`)
	reGoHTTP      = regexp.MustCompile(`(?i)^Go-http-client/([\d.]+)`)
	reOkHTTP      = regexp.MustCompile(`(?i)^okhttp/([\d.]+)`)
	rePostman     = regexp.MustCompile(`(?i)^PostmanRuntime/([\d.]+)`)
	reInsomnia    = regexp.MustCompile(`(?i)^insomnia/([\d.]+)`)
	reAxios       = regexp.MustCompile(`(?i)^axios/([\d.]+)`)
	reNodeFetch   = regexp.MustCompile(`(?i)^(node-fetch|undici)/([\d.]+)`)
	reApacheHTTP  = regexp.MustCompile(`(?i)^Apache-HttpClient/([\d.]+)`)
	reJava        = regexp.MustCompile(`(?i)^Java/([\d.]+)`)
	rePerl        = regexp.MustCompile(`(?i)^libwww-perl/([\d.]+)`)
	reRubyHTTP    = regexp.MustCompile(`(?i)^http\.rb/([\d.]+)`)
	reQuicGo      = regexp.MustCompile(`(?i)^quic-go-HTTP/([\d.]+)`)
	reAPT         = regexp.MustCompile(`(?i)^(?:Debian|Ubuntu) APT-(?:HTTP|CURL)/([\d.]+)`)
	reJetpack     = regexp.MustCompile(`(?i)^Jetpack by WordPress\.com`)
	reImmich      = regexp.MustCompile(`(?i)^immich-android/([\d.]+)`)
	reNextcloud   = regexp.MustCompile(`(?i)Nextcloud-android/([\d.]+)`)
	reFastHTTP    = regexp.MustCompile(`(?i)^fasthttp`)
)

// LooksLikeBot reports whether an otherwise unknown user agent has clear
// crawler/scanner markers. Standard browser tokens win over keyword matches so
// phone model names like "CUBOT" are not mistaken for bots, while explicit
// "(compatible; ...)" crawler tokens and non-browser bot-like products are
// detected.
func LooksLikeBot(ua string) bool {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return false
	}
	if reIE.MatchString(ua) {
		return false
	}
	if reCompatible.MatchString(ua) || reCompatibleOnly.MatchString(ua) {
		return true
	}
	if reBrowserToken.MatchString(ua) {
		return false
	}
	return reBotKeyword.MatchString(ua) || reScannerToken.MatchString(ua)
}

// DetectOrUnknown returns a known catalog bot first, otherwise a synthetic
// category "unknown" bot for a clearly bot-like user agent. The synthetic bot
// has no ID, so bot allowlists do not accidentally trust it.
func DetectOrUnknown(ua string) *Bot {
	if b := Detect(ua); b != nil {
		return b
	}
	if LooksLikeBot(ua) {
		return &Bot{Name: unknownBotName(ua), Category: "unknown"}
	}
	return nil
}

func unknownBotName(ua string) string {
	if m := reCompatible.FindStringSubmatch(ua); len(m) > 1 {
		if name := cleanProductName(m[1]); name != "" {
			return name
		}
	}
	if m := reBotName.FindString(ua); m != "" {
		if name := cleanProductName(m); name != "" {
			return name
		}
	}
	return shortUA(ua)
}

func cleanProductName(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	s = strings.Trim(fields[0], "();,")
	if i := strings.IndexByte(s, '/'); i > 0 {
		s = s[:i]
	}
	s = strings.Trim(s, "();,.-")
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return s
}

// Classify returns a readable label for the user agent and marks known or
// bot-like clients. Browser and tool labels are normalized for statistics;
// unknown bots get a cleaned product name and category "unknown".
func Classify(ua string) AgentInfo {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return AgentInfo{Label: "(unbekannt)"}
	}
	if b := DetectOrUnknown(ua); b != nil {
		return AgentInfo{Label: b.Name, BotID: b.ID, Category: b.Category, IsBot: true}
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
	if ver, ok := matchVersion(reSamsung, ua); ok {
		return withOS("Samsung Internet", ver, ua)
	}
	if ver, ok := matchVersion(reYandex, ua); ok {
		return withOS("Yandex Browser", ver, ua)
	}
	if ver, ok := matchVersion(reVivaldi, ua); ok {
		return withOS("Vivaldi", ver, ua)
	}
	if ver, ok := matchVersion(reUC, ua); ok {
		return withOS("UC Browser", ver, ua)
	}
	if ver, ok := matchVersion(reHuawei, ua); ok {
		return withOS("Huawei Browser", ver, ua)
	}
	if ver, ok := matchVersion(reMiui, ua); ok {
		return withOS("Mi Browser", ver, ua)
	}
	if ver, ok := matchVersion(reDuckDuckGo, ua); ok {
		return withOS("DuckDuckGo", ver, ua)
	}
	if ver, ok := matchVersion(reWhale, ua); ok {
		return withOS("Whale", ver, ua)
	}
	if ver, ok := matchVersion(reAloha, ua); ok {
		return withOS("Aloha Browser", ver, ua)
	}
	if ver, ok := matchVersion(reElectron, ua); ok {
		return withOS("Electron", ver, ua)
	}
	if ver, ok := matchVersion(reChrome, ua); ok {
		if reAndroidWV.MatchString(ua) {
			return withOS("Android WebView", ver, ua)
		}
		return withOS("Chrome", ver, ua)
	}
	if ver, ok := matchVersion(reCriOS, ua); ok {
		return withOS("Chrome", ver, ua)
	}
	if ver, ok := matchVersion(reFirefox, ua); ok {
		return withOS("Firefox", ver, ua)
	}
	if ver, ok := matchVersion(reFxiOS, ua); ok {
		return withOS("Firefox", ver, ua)
	}
	if ver, ok := matchVersion(reSafari, ua); ok {
		return withOS("Safari", ver, ua)
	}
	if ver, ok := matchVersion(reIEVersion, ua); ok {
		return withOS("Internet Explorer", ver, ua)
	}
	if ver, ok := matchVersion(reNextcloud, ua); ok {
		return "Nextcloud Android " + ver
	}
	if ver, ok := matchVersion(reImmich, ua); ok {
		return "Immich Android " + ver
	}
	if ver, ok := matchVersion(reAPT, ua); ok {
		return "APT " + ver
	}
	if reJetpack.MatchString(ua) {
		return "Jetpack (WordPress.com)"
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
	if ver, ok := matchVersion(rePythonHTTPX, ua); ok {
		return "Python httpx " + ver
	}
	if ver, ok := matchVersion(rePythonAio, ua); ok {
		return "Python aiohttp " + ver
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
	if ver, ok := matchVersion(reRubyHTTP, ua); ok {
		return "Ruby http.rb " + ver
	}
	if ver, ok := matchVersion(reQuicGo, ua); ok {
		return "quic-go HTTP " + ver
	}
	if reFastHTTP.MatchString(ua) {
		return "fasthttp"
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
