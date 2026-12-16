package bot

import "testing"

func TestDetect(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                      "googlebot",
		"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)":                       "bingbot",
		"Mozilla/5.0 AppleWebKit/605.1.15 (compatible; Applebot/0.1)":                                   "applebot",
		"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)":                              "gptbot",
		"Mozilla/5.0 (compatible; ClaudeBot/1.0)":                                                       "claudebot",
		"Mozilla/5.0 (compatible; Claude-SearchBot/1.0)":                                                "claudebot",
		"Mozilla/5.0 (compatible; Perplexity-User/1.0)":                                                 "perplexitybot",
		"Mozilla/5.0 (compatible; MistralAI-User/1.0)":                                                  "mistralai-user",
		"Mozilla/5.0 (compatible; ElevenlabsCrawler/1.0; +https://elevenlabs.io/docs/bots)":             "elevenlabs-crawler",
		"Mozilla/5.0 (compatible; meta-webindexer/1.1)":                                                 "meta-externalagent",
		"Mozilla/5.0 (compatible; Google-CloudVertexBot/1.0)":                                           "google-cloudvertexbot",
		"Mozilla/5.0 (compatible; AhrefsBot/7.0; +http://ahrefs.com/robot/)":                            "ahrefsbot",
		"Nextcloud-Server-Crawler/35.0.3":                                                               "nextcloud-server-crawler",
		"Mozilla/5.0 zgrab/0.x":                                                                         "zgrab",
		"Mozilla/5.0 (compatible; l9scan/2.0.134; +https://leakix.net)":                                 "leakix",
		"Mozilla/4.0 (compatible; Netcraft Web Server Survey)":                                          "netcraft",
		"serpstatbot/2.1 (advanced backlink tracking bot)":                                              "serpstat",
		"Mozilla/5.0 (compatible; SERankingBacklinksBot/1.0; +https://seranking.com/backlinks-crawler)": "seranking",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/157.0.0.0 Safari/537.36":                      "",
	}
	for ua, want := range cases {
		got := ""
		if b := Detect(ua); b != nil {
			got = b.ID
		}
		if got != want {
			t.Fatalf("%q: got %q, want %q", ua, got, want)
		}
	}
}

func TestDetectOrUnknown(t *testing.T) {
	if b := DetectOrUnknown("Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"); b == nil || b.ID != "googlebot" {
		t.Fatalf("known bot not detected: %+v", b)
	}
	if b := DetectOrUnknown("Mozilla/5.0 (compatible; OusanBot/1.0; +https://ousan.io/bot)"); b == nil || b.ID != "" || b.Name != "OusanBot" || b.Category != "unknown" {
		t.Fatalf("unknown bot not detected cleanly: %+v", b)
	}
	if b := DetectOrUnknown("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"); b != nil {
		t.Fatalf("normal browser detected as bot: %+v", b)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		ua    string
		label string
		bot   bool
	}{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36", "Chrome 157 · Windows", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0", "Edge 140 · Windows", false},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Gecko/20100101 Firefox/142.0", "Firefox 142 · macOS", false},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/120.0.6099.119 Mobile/15E148 Safari/604.1", "Chrome 120 · iOS", false},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/125.0 Mobile/15E148 Safari/605.1.15", "Firefox 125 · iOS", false},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) EdgiOS/120.0 Mobile/15E148 Safari/605.1.15", "Edge 120 · iOS", false},
		{"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/24.0 Chrome/117.0.0.0 Mobile Safari/537.36", "Samsung Internet 24 · Android", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 YaBrowser/24.1.0 Safari/537.36", "Yandex Browser 24 · Windows", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 OPR/106.0.0.0", "Opera 106 · Windows", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Vivaldi/6.5.3206.48", "Vivaldi 6 · Windows", false},
		{"Mozilla/4.0 (compatible; MSIE 6.0; Windows NT 5.1; SV1)", "Internet Explorer 6 · Windows", false},
		{"Mozilla/5.0 (Linux; Android 10; CUBOT X30) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36", "Chrome 120 · Android", false},
		{"curl/8.5.0", "curl 8", false},
		{"Debian APT-HTTP/1.3 (1.0.1ubuntu2.24~esm2)", "APT 1", false},
		{"Mozilla/5.0 (Android) Nextcloud-android/35.1.0", "Nextcloud Android 35", false},
		{"immich-android/3.4.2", "Immich Android 3", false},
		{"Jetpack by WordPress.com", "Jetpack (WordPress.com)", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36", "Browser (unbekannt) · Windows", false},
		{"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)", "GPTBot (OpenAI)", true},
		{"Mozilla/5.0 (compatible; OusanBot/1.0; +https://ousan.io/bot)", "OusanBot", true},
		{"ClonityBot/1.0 (+https://clonity.ai; Impressum-Abgleich fuer Firmenverzeichnis)", "ClonityBot", true},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36 (compatible; Reflectionbot/1.0; +https://reflection.ai/bot)", "Reflectionbot", true},
		{"Nextcloud-Server-Crawler/35.0.3", "Nextcloud Server Crawler", true},
		{"SomeUnknownBot/1.0", "SomeUnknownBot", true},
		{"", "(unbekannt)", false},
	}
	for _, c := range cases {
		got := Classify(c.ua)
		if got.Label != c.label || got.IsBot != c.bot {
			t.Fatalf("%q: got %+v, want label %q bot=%t", c.ua, got, c.label, c.bot)
		}
	}
	if got := Classify("Mozilla/5.0 (compatible; OusanBot/1.0; +https://ousan.io/bot)"); got.Category != "unknown" || got.BotID != "" {
		t.Fatalf("unknown bot metadata: %+v", got)
	}
	if got := Classify("Nextcloud-Server-Crawler/35.0.3"); got.BotID != "nextcloud-server-crawler" || got.Category != "social" {
		t.Fatalf("catalog bot metadata: %+v", got)
	}
}

func TestListAndIDs(t *testing.T) {
	list := List()
	if len(list) < 20 {
		t.Fatalf("catalog too small: %d", len(list))
	}
	seen := map[string]bool{}
	for _, info := range list {
		if seen[info.ID] {
			t.Fatalf("duplicate bot id %s", info.ID)
		}
		seen[info.ID] = true
		if info.Category == "" || info.Name == "" {
			t.Fatalf("incomplete info: %+v", info)
		}
	}
	ids, err := NormalizeIDs([]string{"gptbot", " GptBot ", "googlebot", "googlebot"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "googlebot" || ids[1] != "gptbot" {
		t.Fatalf("normalized ids = %v", ids)
	}
	if _, err := NormalizeIDs([]string{"nope"}); err == nil {
		t.Fatal("unknown bot accepted")
	}
}

func TestEffectivePolicy(t *testing.T) {
	yes, no := true, false
	eff := EffectivePolicy(
		"allowlist", []string{"gptbot"}, nil, &no, nil, &yes,
		"blocklist", nil, []string{"ahrefsbot"}, &yes, &yes, nil,
		"off", nil, nil, nil, nil, nil,
	)
	if eff.Mode != "allowlist" || len(eff.Allow) != 1 || eff.Verify || eff.Exempt != true || eff.GeoExempt != true {
		t.Fatalf("location policy: %+v", eff)
	}
	eff = EffectivePolicy("inherit", nil, nil, nil, nil, nil,
		"blocklist", nil, []string{"ahrefsbot"}, &yes, &no, &no,
		"allowlist", []string{"googlebot"}, nil, nil, nil, &yes)
	if eff.Mode != "blocklist" || eff.Block[0] != "ahrefsbot" || !eff.Verify || eff.Exempt || eff.GeoExempt {
		t.Fatalf("site policy: %+v", eff)
	}
	eff = EffectivePolicy("", nil, nil, nil, nil, nil, "", nil, nil, nil, nil, nil,
		"allowlist", []string{"googlebot"}, nil, nil, nil, &yes)
	if eff.Mode != "allowlist" || eff.Allow[0] != "googlebot" || !eff.Verify || !eff.Exempt || !eff.GeoExempt {
		t.Fatalf("template policy: %+v", eff)
	}
	eff = EffectivePolicy("", nil, nil, nil, nil, nil, "", nil, nil, nil, nil, nil,
		"off", nil, nil, nil, nil, nil)
	if eff.GeoExempt {
		t.Fatalf("default geo exemption must be off: %+v", eff)
	}
}
