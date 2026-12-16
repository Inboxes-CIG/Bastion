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
	CategoryFeed       = "feed"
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
	{ID: "applebot", Name: "Applebot", Category: CategorySearch, re: regexp.MustCompile(`(?i)Applebot(?:/|\s|;|$)`), VerifyDomains: []string{"applebot.apple.com", "apple.com"}},
	{ID: "qwantify", Name: "Qwantify", Category: CategorySearch, re: regexp.MustCompile(`(?i)Qwantify`)},
	{ID: "seznambot", Name: "SeznamBot", Category: CategorySearch, re: regexp.MustCompile(`(?i)SeznamBot`)},
	{ID: "naverbot", Name: "NaverBot", Category: CategorySearch, re: regexp.MustCompile(`(?i)NaverBot|Yeti/`)},
	{ID: "sogou", Name: "Sogou Spider", Category: CategorySearch, re: regexp.MustCompile(`(?i)Sogou`)},
	{ID: "mojeekbot", Name: "MojeekBot", Category: CategorySearch, re: regexp.MustCompile(`(?i)MojeekBot`)},
	{ID: "exabot", Name: "Exabot", Category: CategorySearch, re: regexp.MustCompile(`(?i)Exabot`)},
	{ID: "bravebot", Name: "Bravebot", Category: CategorySearch, re: regexp.MustCompile(`(?i)Bravebot`)},

	// AI / LLM crawlers
	{ID: "gptbot", Name: "GPTBot (OpenAI)", Category: CategoryAI, re: regexp.MustCompile(`(?i)GPTBot`)},
	{ID: "chatgpt-user", Name: "ChatGPT-User", Category: CategoryAI, re: regexp.MustCompile(`(?i)ChatGPT-User`)},
	{ID: "oai-searchbot", Name: "OAI-SearchBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)OAI-SearchBot`)},
	{ID: "claudebot", Name: "ClaudeBot (Anthropic)", Category: CategoryAI, re: regexp.MustCompile(`(?i)ClaudeBot|Claude-Web|Claude-SearchBot|Claude-User|anthropic-ai`)},
	{ID: "perplexitybot", Name: "PerplexityBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)PerplexityBot|Perplexity-User`)},
	{ID: "mistralai-user", Name: "Mistral AI User", Category: CategoryAI, re: regexp.MustCompile(`(?i)MistralAI-User`)},
	{ID: "ccbot", Name: "CCBot (Common Crawl)", Category: CategoryAI, re: regexp.MustCompile(`(?i)CCBot`)},
	{ID: "google-extended", Name: "Google-Extended", Category: CategoryAI, re: regexp.MustCompile(`(?i)Google-Extended`)},
	{ID: "google-cloudvertexbot", Name: "Google Cloud VertexBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Google-CloudVertexBot`)},
	{ID: "bytespider", Name: "Bytespider", Category: CategoryAI, re: regexp.MustCompile(`(?i)Bytespider`)},
	{ID: "amazonbot", Name: "Amazonbot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Amazonbot`), VerifyDomains: []string{"amazonbot.amazon.com", "amazon.com"}},
	{ID: "meta-externalagent", Name: "Meta External Agent", Category: CategoryAI, re: regexp.MustCompile(`(?i)meta-externalagent|meta-externalfetcher|meta-webindexer`)},
	{ID: "elevenlabs-crawler", Name: "ElevenLabs Crawler", Category: CategoryAI, re: regexp.MustCompile(`(?i)ElevenlabsCrawler`)},
	{ID: "cohere-ai", Name: "Cohere AI", Category: CategoryAI, re: regexp.MustCompile(`(?i)cohere-ai`)},
	{ID: "youbot", Name: "YouBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)YouBot`)},
	{ID: "timpibot", Name: "Timpibot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Timpibot`)},
	{ID: "applebot-extended", Name: "Applebot-Extended", Category: CategoryAI, re: regexp.MustCompile(`(?i)Applebot-Extended`)},
	{ID: "diffbot", Name: "Diffbot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Diffbot`)},
	{ID: "imagesiftbot", Name: "ImagesiftBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)ImagesiftBot`)},
	{ID: "omgilibot", Name: "Omgilibot", Category: CategoryAI, re: regexp.MustCompile(`(?i)Omgilibot|Omgili`)},
	{ID: "facebookbot", Name: "FacebookBot", Category: CategoryAI, re: regexp.MustCompile(`(?i)FacebookBot`)},

	// SEO tools
	{ID: "ahrefsbot", Name: "AhrefsBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)AhrefsBot`)},
	{ID: "semrushbot", Name: "SemrushBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)SemrushBot`)},
	{ID: "mj12bot", Name: "MJ12bot", Category: CategorySEO, re: regexp.MustCompile(`(?i)MJ12bot`)},
	{ID: "petalbot", Name: "PetalBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)PetalBot`)},
	{ID: "dotbot", Name: "DotBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)DotBot`)},
	{ID: "majestic", Name: "Majestic", Category: CategorySEO, re: regexp.MustCompile(`(?i)MJ12bot|majestic`)},
	{ID: "dataforseo", Name: "DataForSEO", Category: CategorySEO, re: regexp.MustCompile(`(?i)DataForSeo`)},
	{ID: "screamingfrog", Name: "Screaming Frog", Category: CategorySEO, re: regexp.MustCompile(`(?i)Screaming Frog`)},
	{ID: "sitebulb", Name: "Sitebulb", Category: CategorySEO, re: regexp.MustCompile(`(?i)Sitebulb`)},
	{ID: "blexbot", Name: "BLEXBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)BLEXBot`)},
	{ID: "serpstat", Name: "SerpstatBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)serpstatbot`)},
	{ID: "seranking", Name: "SE Ranking BacklinksBot", Category: CategorySEO, re: regexp.MustCompile(`(?i)SERankingBacklinksBot`)},

	// Social / link previews
	{ID: "facebookexternalhit", Name: "Facebook / Meta", Category: CategorySocial, re: regexp.MustCompile(`(?i)facebookexternalhit|facebookcatalog`)},
	{ID: "twitterbot", Name: "Twitterbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Twitterbot`)},
	{ID: "linkedinbot", Name: "LinkedInBot", Category: CategorySocial, re: regexp.MustCompile(`(?i)LinkedInBot`)},
	{ID: "whatsapp", Name: "WhatsApp", Category: CategorySocial, re: regexp.MustCompile(`(?i)WhatsApp`)},
	{ID: "telegrambot", Name: "TelegramBot", Category: CategorySocial, re: regexp.MustCompile(`(?i)TelegramBot`)},
	{ID: "discordbot", Name: "Discordbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Discordbot`)},
	{ID: "slackbot", Name: "Slackbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Slackbot`)},
	{ID: "pinterestbot", Name: "Pinterestbot", Category: CategorySocial, re: regexp.MustCompile(`(?i)Pinterestbot`)},
	{ID: "redditbot", Name: "RedditBot", Category: CategorySocial, re: regexp.MustCompile(`(?i)RedditBot`)},
	{ID: "tumblr", Name: "Tumblr", Category: CategorySocial, re: regexp.MustCompile(`(?i)Tumblr`)},
	{ID: "vkshare", Name: "VK Share", Category: CategorySocial, re: regexp.MustCompile(`(?i)vkShare`)},
	{ID: "mastodon", Name: "Mastodon", Category: CategorySocial, re: regexp.MustCompile(`(?i)Mastodon`)},
	{ID: "embedly", Name: "Embedly", Category: CategorySocial, re: regexp.MustCompile(`(?i)Embedly`)},
	{ID: "nextcloud-server-crawler", Name: "Nextcloud Server Crawler", Category: CategorySocial, re: regexp.MustCompile(`(?i)Nextcloud-Server-Crawler`)},

	// Feed readers
	{ID: "feedly", Name: "Feedly", Category: CategoryFeed, re: regexp.MustCompile(`(?i)Feedly`)},
	{ID: "inoreader", Name: "Inoreader", Category: CategoryFeed, re: regexp.MustCompile(`(?i)Inoreader`)},
	{ID: "newsblur", Name: "NewsBlur", Category: CategoryFeed, re: regexp.MustCompile(`(?i)NewsBlur`)},
	{ID: "tiny-tiny-rss", Name: "Tiny Tiny RSS", Category: CategoryFeed, re: regexp.MustCompile(`(?i)Tiny Tiny RSS`)},
	{ID: "fresh-rss", Name: "FreshRSS", Category: CategoryFeed, re: regexp.MustCompile(`(?i)FreshRSS`)},
	{ID: "feedbin", Name: "Feedbin", Category: CategoryFeed, re: regexp.MustCompile(`(?i)Feedbin`)},
	{ID: "the-old-reader", Name: "The Old Reader", Category: CategoryFeed, re: regexp.MustCompile(`(?i)The Old Reader`)},

	// Monitoring
	{ID: "uptimerobot", Name: "UptimeRobot", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)UptimeRobot`)},
	{ID: "pingdom", Name: "Pingdom", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Pingdom`)},
	{ID: "statuscake", Name: "StatusCake", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)StatusCake`)},
	{ID: "betteruptime", Name: "Better Uptime", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Better Uptime Bot`)},
	{ID: "datadog-synthetics", Name: "Datadog Synthetics", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Datadog/Synthetics`)},
	{ID: "site24x7", Name: "Site24x7", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Site24x7`)},
	{ID: "newrelic", Name: "New Relic Synthetics", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)NewRelicPinger|New Relic`)},
	{ID: "freshping", Name: "Freshping", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Freshping`)},
	{ID: "hetrixtools", Name: "HetrixTools", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)HetrixTools`)},
	{ID: "uptrends", Name: "Uptrends", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Uptrends`)},
	{ID: "checkly", Name: "Checkly", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Checkly`)},
	{ID: "montastic", Name: "Montastic", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)Montastic`)},
	{ID: "gtmetrix", Name: "GTmetrix", Category: CategoryMonitoring, re: regexp.MustCompile(`(?i)GTmetrix`)},

	// Security scanners
	{ID: "censys", Name: "Censys", Category: CategorySecurity, re: regexp.MustCompile(`(?i)CensysInspect`)},
	{ID: "shodan", Name: "Shodan", Category: CategorySecurity, re: regexp.MustCompile(`(?i)Shodan`)},
	{ID: "zoomeye", Name: "ZoomEye", Category: CategorySecurity, re: regexp.MustCompile(`(?i)ZoomEye`)},
	{ID: "netcraft", Name: "Netcraft", Category: CategorySecurity, re: regexp.MustCompile(`(?i)NetcraftSurveyAgent|Netcraft Web Server Survey|Netcraft`)},
	{ID: "binaryedge", Name: "BinaryEdge", Category: CategorySecurity, re: regexp.MustCompile(`(?i)BinaryEdge`)},
	{ID: "criminalip", Name: "Criminal IP", Category: CategorySecurity, re: regexp.MustCompile(`(?i)CriminalIP`)},
	{ID: "greynoise", Name: "GreyNoise", Category: CategorySecurity, re: regexp.MustCompile(`(?i)GreyNoise`)},
	{ID: "securitytrails", Name: "SecurityTrails", Category: CategorySecurity, re: regexp.MustCompile(`(?i)SecurityTrails`)},
	{ID: "resecurity", Name: "Resecurity", Category: CategorySecurity, re: regexp.MustCompile(`(?i)Resecurity`)},
	{ID: "internetmeasurement", Name: "Internet Measurement", Category: CategorySecurity, re: regexp.MustCompile(`(?i)InternetMeasurement`)},
	{ID: "zgrab", Name: "Zgrab", Category: CategorySecurity, re: regexp.MustCompile(`(?i)zgrab/`)},
	{ID: "leakix", Name: "LeakIX", Category: CategorySecurity, re: regexp.MustCompile(`(?i)l9scan|LeakIX`)},
	{ID: "recordedfuture", Name: "Recorded Future", Category: CategorySecurity, re: regexp.MustCompile(`(?i)RecordedFuture`)},
	{ID: "paloalto", Name: "Palo Alto Networks", Category: CategorySecurity, re: regexp.MustCompile(`(?i)Palo Alto Networks`)},
}

var categoryOrder = map[string]int{
	CategorySearch: 0, CategoryAI: 1, CategorySEO: 2,
	CategorySocial: 3, CategoryFeed: 4, CategoryMonitoring: 5, CategorySecurity: 6,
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
