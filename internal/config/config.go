package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server struct {
		HTTPAddr        string   `yaml:"http_addr"`
		HTTPSAddr       string   `yaml:"https_addr"`
		APIAddr         string   `yaml:"api_addr"`
		APIInternalAddr string   `yaml:"api_internal_addr"`
		MasterAPI       string   `yaml:"master_api"`
		AdminHosts      []string `yaml:"admin_hosts"`
		CORSOrigins     []string `yaml:"cors_origins"`
		HTTP3           *bool    `yaml:"http3"`
		TrustedProxies  []string `yaml:"trusted_proxies"`
		WorkerName      string   `yaml:"worker_name"`
		Master          *bool    `yaml:"master"`
	} `yaml:"server"`
	Database struct {
		URL string `yaml:"url"`
	} `yaml:"database"`
	Auth struct {
		JWTSecret     string `yaml:"jwt_secret"`
		SessionSecret string `yaml:"session_secret"`
	} `yaml:"auth"`
	Certs struct {
		StorageDir string `yaml:"storage_dir"`
	} `yaml:"certs"`
	GeoIP struct {
		DBPath string `yaml:"db_path"`
	} `yaml:"geoip"`
	CrowdSec struct {
		Enabled        bool   `yaml:"enabled"`
		LAPIURL        string `yaml:"lapi_url"`
		APIKey         string `yaml:"api_key"`
		RefreshSeconds int    `yaml:"refresh_seconds"`
	} `yaml:"crowdsec"`
	Logging struct {
		Dir           string `yaml:"dir"`
		AggregateDir  string `yaml:"aggregate_dir"`
		MaxMemory     int    `yaml:"max_memory"`
		RetentionDays int    `yaml:"retention_days"`
	} `yaml:"logging"`
	Cache struct {
		Enabled     *bool `yaml:"enabled"`
		TTLSeconds  int   `yaml:"ttl_seconds"`
		MaxEntries  int   `yaml:"max_entries"`
		MaxObjectKB int   `yaml:"max_object_kb"`
		MaxTotalMB  int   `yaml:"max_total_mb"`
	} `yaml:"cache"`
	Security struct {
		AutoBan404 struct {
			Enabled       *bool  `yaml:"enabled"`
			Threshold     int    `yaml:"threshold"`
			WindowSeconds int    `yaml:"window_seconds"`
			FirstBan      string `yaml:"first_ban"`
			SecondBan     string `yaml:"second_ban"`
		} `yaml:"auto_ban_404"`
		Upstream struct {
			AllowPrivate bool     `yaml:"allow_private"`
			AllowedHosts []string `yaml:"allowed_hosts"`
		} `yaml:"upstream"`
		WAF struct {
			ScanBodyKB int `yaml:"scan_body_kb"`
		} `yaml:"waf"`
	} `yaml:"security"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	// defaults
	if c.Server.HTTPAddr == "" {
		c.Server.HTTPAddr = ":80"
	}
	if c.Server.HTTPSAddr == "" {
		c.Server.HTTPSAddr = ":443"
	}
	if c.Server.APIAddr == "" {
		c.Server.APIAddr = "127.0.0.1:8080"
	}
	if c.Logging.Dir == "" {
		c.Logging.Dir = "/var/lib/bastion/logs"
	}
	// The master installer creates this directory and configures rsyslog to
	// aggregate every worker's access log here. It is only used when present,
	// so workers without the shared directory keep reading their local logs.
	if c.Logging.AggregateDir == "" {
		c.Logging.AggregateDir = "/var/lib/bastion/logs/aggregated"
	}
	if c.Logging.MaxMemory == 0 {
		c.Logging.MaxMemory = 10000
	}
	if c.Logging.RetentionDays == 0 {
		c.Logging.RetentionDays = 30
	}
	if c.Security.AutoBan404.Threshold == 0 {
		c.Security.AutoBan404.Threshold = 50
	}
	if c.Security.AutoBan404.WindowSeconds == 0 {
		c.Security.AutoBan404.WindowSeconds = 600
	}
	if c.Security.AutoBan404.FirstBan == "" {
		c.Security.AutoBan404.FirstBan = "10m"
	}
	if c.Security.AutoBan404.SecondBan == "" {
		c.Security.AutoBan404.SecondBan = "24h"
	}
	if c.Security.WAF.ScanBodyKB == 0 {
		c.Security.WAF.ScanBodyKB = 64
	}
	return &c, nil
}

// IsMaster reports whether this instance owns the backup cron job and offers
// the manual backup action. Let's Encrypt issuance/renewal runs on every
// worker; the shared ACME storage coordinates it. Defaults to true so existing
// single-instance deployments keep working without a config change.
func (c *Config) IsMaster() bool {
	return c.Server.Master == nil || *c.Server.Master
}

func (c *Config) Validate() error {
	if c.Database.URL == "" {
		return fmt.Errorf("database.url required")
	}
	if c.Auth.JWTSecret == "" {
		return fmt.Errorf("auth.jwt_secret required")
	}
	return nil
}
