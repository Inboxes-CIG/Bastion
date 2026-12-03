package extblocklist

// Preset describes a built-in feed. Presets are seeded disabled; operators
// enable them explicitly in IP Lists → External blocklists.
type Preset struct {
	Slug            string
	Name            string
	URL             string
	LicenseNote     string
	Warning         bool
	IntervalSeconds int
}

var Presets = []Preset{
	{
		Slug:            "ipsum",
		Name:            "IPsum (aggregiert)",
		URL:             "https://raw.githubusercontent.com/stamparm/ipsum/master/ipsum.txt",
		LicenseNote:     "Unlicense/Public Domain – kommerziell nutzbar.",
		IntervalSeconds: 3600,
	},
	{
		Slug:            "blocklist-de",
		Name:            "blocklist.de (alle)",
		URL:             "https://lists.blocklist.de/lists/all.txt",
		LicenseNote:     "Kostenlos; bei sehr hohem Downloadvolumen können Einschränkungen gelten.",
		IntervalSeconds: 900,
	},
	{
		Slug:            "tor-exits",
		Name:            "Tor Exit Nodes",
		URL:             "https://check.torproject.org/torbulkexitlist",
		LicenseNote:     "CC BY 4.0 – Attribution erforderlich. Tor-Nutzer sind nicht automatisch bösartig.",
		Warning:         true,
		IntervalSeconds: 900,
	},
	{
		Slug:            "firehol-level1",
		Name:            "FireHOL level1",
		URL:             "https://raw.githubusercontent.com/firehol/blocklist-ipsets/master/firehol_level1.netset",
		LicenseNote:     "Aggregiert u. a. Spamhaus DROP; kommerzielle Nutzung vorher prüfen.",
		Warning:         true,
		IntervalSeconds: 3600,
	},
	{
		Slug:            "firehol-level2",
		Name:            "FireHOL level2",
		URL:             "https://raw.githubusercontent.com/firehol/blocklist-ipsets/master/firehol_level2.netset",
		LicenseNote:     "Aggressiver als level1; Lizenz-/False-Positive-Risiko prüfen.",
		Warning:         true,
		IntervalSeconds: 3600,
	},
	{
		Slug:            "firehol-level3",
		Name:            "FireHOL level3",
		URL:             "https://raw.githubusercontent.com/firehol/blocklist-ipsets/master/firehol_level3.netset",
		LicenseNote:     "Noch aggressiver; Lizenz-/False-Positive-Risiko prüfen.",
		Warning:         true,
		IntervalSeconds: 3600,
	},
	{
		Slug:            "threathive",
		Name:            "ThreatHive",
		URL:             "https://threathive.net/hiveblocklist.txt",
		LicenseNote:     "Kommerzielle interne Nutzung erlaubt; nicht weiterverkaufen oder in ein bezahltes Produkt bündeln.",
		Warning:         true,
		IntervalSeconds: 900,
	},
	{
		Slug:            "bitwire-inbound",
		Name:            "Bitwire Inbound",
		URL:             "https://raw.githubusercontent.com/bitwire-it/ipblocklist/main/inbound.txt",
		LicenseNote:     "CC BY-NC-SA 4.0 – nur nicht-kommerziell; enthält Spamhaus-Daten.",
		Warning:         true,
		IntervalSeconds: 7200,
	},
}
