package bot

import (
	"regexp"
	"sort"
	"strings"
)

const (
	CategorySearch     = "search"
	CategoryAI         = "ai"
	CategorySEO        = "seo"
	CategorySocial     = "social"
	CategoryMonitoring = "monitoring"
	CategorySecurity   = "security"
)

type Bot struct {
	ID            string
	Name          string
	Category      string
	re            *regexp.Regexp
	VerifyDomains []string
}

type Info struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Verify   bool   `json:"verify"`
}

var catalog = []Bot{
	// Search engines
	{ID: "googlebot", Name: "Googlebot", Category: CategorySearch, re: regexp.MustCompile(`(?i)Googlebot|Google-InspectionTool|Storebot-Google|GoogleOther`), VerifyDomains: []string{"googlebot.com", "google.com"}},
	{ID: "bingbot", Name: "Bingbot", Category: CategorySearch, re: regexp.MustCompile(`(?i)bingbot|BingPreview|msnbot`), VerifyDomains: []string{"search.msn.com"}},
	{ID: "duckduckbot", Name: "DuckDuckBot", Category: CategorySearch, re: regexp.MustCompile(`(?i)DuckDuckBot`)},
	{ID: "yandexbot", Name: "YandexBot", Category: CategorySearch, re: regexp.MustCompile(`(?i)YandexBot|YandexImages|YandexMobileBot`)},
	{ID: "baiduspider", Name: "Baiduspider", Category: CategorySearch, re: regexp.MustCompile(`(?i)Baiduspider|BaiduImages`)},
	{ID: "applebot", Name: "Applebot", Category: CategorySearch, re: regexp.MustCompile(`(?i)Applebot`), VerifyDomains: []string{"applebot.apple.com", "apple.com"}},

	// AI / LLM crawlers
	{ID: "gptbot", Name: "GPTBot (OpenAI)", Category: CategoryAI, re: regexp.MustCompile(`(?i)GPTBot`)},
	{ID: "chatgpt-user", Name: "ChatGPT-User", Category: CategoryAI, re: regexp.MustCompile(`(?i)ChatGPT-User`)},
	{ID: "oai-searchbot", Name: "OAI-SearchBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)OAI-SearchBot`)},
	{ID: "claudebot", Name: "ClaudeBot (Anthropic)", Category: CategoryAI, re: regexp.MustCompile(`(?i)ClaudeBot|Claude-Web|anthropic-ai`)},
	{ID: "perplexitybot", Name: "PerplexityBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)PerplexityBot`)},
	{ID: "ccbot", Name: "CCBot (Common Crawl)", Category: CategoryAI, re: regexp.MustCompile(`(?i)CCBot`)},
	{ID: "google-extended", Name: "Google-Extended", Category: CategoryAI, re: regexp.MustCompile(`(?i)Google-Extended`)},
	{ID: "bytespider", Name: "Bytespider", Category: CategoryAI, re: regexp.MustCompile(`(?i)Bytespider`)},
	{ID: "amazonbot", Name: "Amazonbot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Amazonbot`), VerifyDomains: []string{"amazonbot.amazon.com", "amazon.com"}},
	{ID: "meta-externalagent", Name: "Meta External Agent", Category: CategoryAI, re: regexp.MustCompile(`(?i)meta-externalagent|meta-externalfetcher`)},
	{ID: "cohere-ai", Name: "Cohere AI", Category: CategoryAI, re: regexp.MustCompile(`(?i)cohere-ai`)},
	{ID: "youbot", Name: "YouBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)YouBot`)},
	{ID: "timpibot", Name: "Timpibot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Timpibot`)},

	// SEO tools
	{ID: "ahrefsbot", Name: "AhrefsBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)AhrefsBot`)},
	{ID: "semrushbot", Name: "SemrushBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)SemrushBot`)},
	{ID: "mj12bot", Name: "MJ12bot", Category: CategorySEO, re: regexp.MustCompile(`(?i)MJ12bot`)},
	{ID: "petalbot", Name: "PetalBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)PetalBot`)},
	{ID: "dotbot", Name: "DotBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)DotBot`)},

	// Social / link previews
	{ID: "facebookexternalhit", Name: "Facebook / Meta", Category: CategorySocial, re: regexp.MustCompile(`(?i)facebookexternalhit|facebookcatalog`)},
	{ID: "twitterbot", Name: "Twitterbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Twitterbot`)},
	{ID: "linkedinbot", Name: "LinkedInBot", Category: CategorySocial, re: regexp.MustCompile(`(?i)LinkedInBot`)},
	{ID: "whatsapp", Name: "WhatsApp", Category: CategorySocial, re: regexp.MustCompile(`(?i)WhatsApp`)},
	{ID: "telegrambot", Name: "TelegramBot", Category: CategorySocial, re: regexp.MustCompile(`(?i)TelegramBot`)},
	{ID: "discordbot", Name: "Discordbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Discordbot`)},
	{ID: "slackbot", Name: "Slackbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Slackbot`)},
	{ID: "pinterestbot", Name: "Pinterestbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Pinterestbot`)},

	// Monitoring
	{ID: "uptimerobot", Name: "UptimeRobot", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)UptimeRobot`)},
	{ID: "pingdom", Name: "Pingdom", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Pingdom`)},
	{ID: "statuscake", Name: "StatusCake", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)StatusCake`)},
	{ID: "betteruptime", Name: "Better Uptime", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Better Uptime Bot`)},
	{ID: "datadog-synthetics", Name: "Datadog Synthetics", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Datadog/Synthetics`)},

	// Security scanners
	{ID: "censys", Name: "Censys", Category: CategorySecurity, re: regexp.MustCompile(`(?i)CensysInspect`)},
	{ID: "shodan", Name: "Shodan", Category: CategorySecurity, re: regexp.MustCompile(`(?i)Shodan`)},
	{ID: "zoomeye", Name: "ZoomEye", Category: CategorySecurity, re: regexp.MustCompile(`(?i)ZoomEye`)},
	{ID: "netcraft", Name: "Netcraft", Category: CategorySecurity, re: regexp.MustCompile(`(?i)NetcraftSurveyAgent`)},
}

var categoryOrder = map[string]int{
	CategorySearch: 0, CategoryAI: 1, CategorySEO: 2,
	CategorySocial: 3, CategoryMonitoring: 4, CategorySecurity: 5,
}

func List() []Info {
	out := make([]Info, 0, len(catalog))
	for _, b := range catalog {
		out = append(out, Info{ID: b.ID, Name: b.Name, Category: b.Category, Verify: len(b.VerifyDomains) > 0})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if categoryOrder[out[i].Category] != categoryOrder[out[j].Category] {
			return categoryOrder[out[i].Category] < categoryOrder[out[j].Category]
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Detect returns the first known bot whose user-agent pattern matches.
func Detect(ua string) *Bot {
	if ua == "" {
		return nil
	}
	for i := range catalog {
		if catalog[i].re.MatchString(ua) {
			return &catalog[i]
		}
	}
	return nil
}

func ByID(id string) *Bot {
	id = strings.ToLower(strings.TrimSpace(id))
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

func ValidID(id string) bool {
	return ByID(id) != nil
}

func Contains(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
