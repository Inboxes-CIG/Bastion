package bot

import "testing"

func TestDetect(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)": "googlebot",
		"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)":  "bingbot",
		"Mozilla/5.0 AppleWebKit/605.1.15 (compatible; Applebot/0.1)":              "applebot",
		"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)":         "gptbot",
		"Mozilla/5.0 (compatible; ClaudeBot/1.0)":                                  "claudebot",
		"Mozilla/5.0 (compatible; AhrefsBot/7.0; +http://ahrefs.com/robot/)":       "ahrefsbot",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/157.0.0.0 Safari/537.36": "",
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

func TestClassify(t *testing.T) {
	cases := []struct {
		ua    string
		label string
		bot   bool
	}{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36", "Chrome 157 · Windows", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0", "Edge 140 · Windows", false},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Gecko/20100101 Firefox/142.0", "Firefox 142 · macOS", false},
		{"curl/8.5.0", "curl 8", false},
		{"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)", "GPTBot (OpenAI)", true},
		{"SomeUnknownBot/1.0", "SomeUnknownBot/1.0", true},
		{"", "(unbekannt)", false},
	}
	for _, c := range cases {
		got := Classify(c.ua)
		if got.Label != c.label || got.IsBot != c.bot {
			t.Fatalf("%q: got %+v, want label %q bot=%t", c.ua, got, c.label, c.bot)
		}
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
