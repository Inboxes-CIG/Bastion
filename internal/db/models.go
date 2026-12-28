package db

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Tenant struct {
	ID                   uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name                 string         `gorm:"not null" json:"name"`
	Slug                 string         `gorm:"uniqueIndex;not null" json:"slug"`
	AllowedUpstreamHosts StringArray    `gorm:"type:jsonb" json:"allowed_upstream_hosts"`
	NotifyEnabled        bool           `gorm:"not null;default:false" json:"notify_enabled"`
	NotifyRecipients     StringArray    `gorm:"type:jsonb" json:"notify_recipients"`
	NotifyDaysBefore     int            `gorm:"not null;default:30" json:"notify_days_before"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
	DeletedAt            gorm.DeletedAt `gorm:"index" json:"-"`
}

type Role struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name        string    `gorm:"not null" json:"name"`
	Scope       string    `gorm:"not null" json:"scope"`
	Permissions []byte    `gorm:"type:jsonb" json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
}

type User struct {
	ID                 uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID           *uuid.UUID     `gorm:"type:uuid;index" json:"tenant_id"`
	Email              string         `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash       string         `gorm:"not null" json:"-"`
	RoleID             uuid.UUID      `gorm:"type:uuid;not null" json:"role_id"`
	Active             bool           `gorm:"default:true" json:"active"`
	MustChangePassword bool           `gorm:"default:false" json:"must_change_password"`
	MFAEnabled         bool           `gorm:"default:false" json:"mfa_enabled"`
	MFASecret          string         `json:"-"`
	LastLogin          *time.Time     `json:"last_login"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

// CustomFilter is a deterministic site/template/location rule. Conditions are
// ANDed; the first matching rule wins. Action is block (silent 444) or log.
type CustomFilter struct {
	Name           string `json:"name"`
	Enabled        bool   `json:"enabled"`
	Action         string `json:"action"`
	UserAgentMatch string `json:"user_agent_match"`
	UserAgentValue string `json:"user_agent_value"`
	PathMatch      string `json:"path_match"`
	PathValue      string `json:"path_value"`
	Method         string `json:"method"`
}

// CustomBot is a user-defined bot rule. Match is a case-insensitive substring
// of the user agent; Action is "allow" or "block".
type CustomBot struct {
	Name    string `json:"name"`
	Match   string `json:"match"`
	Action  string `json:"action"`
	Enabled bool   `json:"enabled"`
}

// RedirectRule describes one HTTP redirect. From/To are paths or absolute
// http(s) URLs; Match is "prefix" or "exact".
type RedirectRule struct {
	Enabled      bool   `json:"enabled"`
	Match        string `json:"match"`
	From         string `json:"from"`
	To           string `json:"to"`
	Status       int    `json:"status"`
	PreservePath bool   `json:"preserve_path"`
	KeepQuery    bool   `json:"keep_query"`
}

// SiteTemplate defines reusable site configuration defaults.
type SiteTemplate struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID    uuid.UUID `gorm:"type:uuid;index;not null" json:"tenant_id"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `json:"description"`

	// Inheritable config fields
	UpstreamURL                *string           `json:"upstream_url"`
	UpstreamHost               *string           `json:"upstream_host"`
	UpstreamAutoScheme         *bool             `json:"upstream_auto_scheme"`
	UpstreamSNIFromHost        *bool             `json:"upstream_sni_from_host"`
	UpstreamInsecureSkipVerify *bool             `json:"upstream_insecure_skip_verify"`
	UpstreamAllowPrivate       bool              `json:"-"`
	GeoIPEnabled               *bool             `json:"geoip_enabled"`
	GeoIPMode                  *string           `json:"geoip_mode"`
	GeoIPCountries             StringArray       `gorm:"type:jsonb" json:"geoip_countries"`
	HTTP2Enabled               *bool             `json:"http2_enabled"`
	HTTP3Enabled               *bool             `json:"http3_enabled"`
	ForceHTTPS                 *bool             `json:"force_https"`
	HSTSEnabled                *bool             `json:"hsts_enabled"`
	HSTSMaxAge                 *int              `json:"hsts_max_age"`
	WebSocketEnabled           *bool             `json:"websocket_enabled"`
	CompressionEnabled         *bool             `json:"compression_enabled"`
	RateLimitRPS               *int              `json:"rate_limit_rps"`
	RateLimitBurst             *int              `json:"rate_limit_burst"`
	MaxBodySizeMB              *int              `json:"max_body_size_mb"`
	CacheEnabled               *bool             `json:"cache_enabled"`
	CacheTTL                   *int              `json:"cache_ttl"`
	CacheMaxObjectKB           *int              `json:"cache_max_object_kb"`
	CacheForce                 *bool             `json:"cache_force"`
	CacheAllowCookie           *bool             `json:"cache_allow_cookie"`
	AuthEnabled                *bool             `json:"auth_enabled"`
	WAFMode                    *string           `json:"waf_mode"`
	WAFEngine                  string            `gorm:"not null;default:'inherit'" json:"waf_engine"`
	MethodsMode                string            `gorm:"not null;default:'all'" json:"methods_mode"`
	AllowedMethods             StringArray       `gorm:"type:jsonb" json:"allowed_methods"`
	BotMode                    string            `gorm:"not null;default:'off'" json:"bot_mode"`
	BotAllow                   StringArray       `gorm:"type:jsonb" json:"bot_allow"`
	BotBlock                   StringArray       `gorm:"type:jsonb" json:"bot_block"`
	BotVerify                  *bool             `json:"bot_verify"`
	BotExempt                  *bool             `json:"bot_exempt"`
	BotGeoExempt               *bool             `json:"bot_geo_exempt"`
	CustomBotsMode             string            `gorm:"not null;default:'own'" json:"custom_bots_mode"`
	CustomBots                 []CustomBot       `gorm:"serializer:json;type:jsonb" json:"custom_bots"`
	CustomHeaders              map[string]string `gorm:"serializer:json;type:jsonb" json:"custom_headers"`
	CustomFilters              []CustomFilter    `gorm:"serializer:json;type:jsonb" json:"custom_filters"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Site represents a proxied site/domain.
type Site struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	TemplateID *uuid.UUID `gorm:"type:uuid;index" json:"template_id"`

	// Primary domain + extra domains (aliases)
	Domain       string      `gorm:"not null" json:"domain"`
	ExtraDomains StringArray `gorm:"type:jsonb" json:"extra_domains"`
	Notes        string      `gorm:"type:text" json:"notes"`

	// Override fields (nil = inherit from template)
	UpstreamURL                *string           `json:"upstream_url"`
	UpstreamHost               *string           `json:"upstream_host"`
	UpstreamAutoScheme         *bool             `json:"upstream_auto_scheme"`
	UpstreamSNIFromHost        *bool             `json:"upstream_sni_from_host"`
	UpstreamInsecureSkipVerify *bool             `json:"upstream_insecure_skip_verify"`
	UpstreamAllowPrivate       bool              `json:"-"`
	GeoIPEnabled               *bool             `json:"geoip_enabled"`
	GeoIPMode                  *string           `json:"geoip_mode"`
	GeoIPCountries             StringArray       `gorm:"type:jsonb" json:"geoip_countries"`
	HTTP2Enabled               *bool             `json:"http2_enabled"`
	HTTP3Enabled               *bool             `json:"http3_enabled"`
	ForceHTTPS                 *bool             `json:"force_https"`
	HSTSEnabled                *bool             `json:"hsts_enabled"`
	HSTSMaxAge                 *int              `json:"hsts_max_age"`
	WebSocketEnabled           *bool             `json:"websocket_enabled"`
	CompressionEnabled         *bool             `json:"compression_enabled"`
	RateLimitRPS               *int              `json:"rate_limit_rps"`
	RateLimitBurst             *int              `json:"rate_limit_burst"`
	MaxBodySizeMB              *int              `json:"max_body_size_mb"`
	CacheEnabled               *bool             `json:"cache_enabled"`
	CacheTTL                   *int              `json:"cache_ttl"`
	CacheMaxObjectKB           *int              `json:"cache_max_object_kb"`
	CacheForce                 *bool             `json:"cache_force"`
	CacheAllowCookie           *bool             `json:"cache_allow_cookie"`
	AuthEnabled                *bool             `json:"auth_enabled"`
	WAFMode                    *string           `json:"waf_mode"`
	WAFEngine                  string            `gorm:"not null;default:'inherit'" json:"waf_engine"`
	MethodsMode                string            `gorm:"not null;default:'inherit'" json:"methods_mode"`
	AllowedMethods             StringArray       `gorm:"type:jsonb" json:"allowed_methods"`
	BotMode                    string            `gorm:"not null;default:'inherit'" json:"bot_mode"`
	BotAllow                   StringArray       `gorm:"type:jsonb" json:"bot_allow"`
	BotBlock                   StringArray       `gorm:"type:jsonb" json:"bot_block"`
	BotVerify                  *bool             `json:"bot_verify"`
	BotExempt                  *bool             `json:"bot_exempt"`
	BotGeoExempt               *bool             `json:"bot_geo_exempt"`
	CustomBotsMode             string            `gorm:"not null;default:'inherit'" json:"custom_bots_mode"`
	CustomBots                 []CustomBot       `gorm:"serializer:json;type:jsonb" json:"custom_bots"`
	Redirects                  []RedirectRule    `gorm:"serializer:json;type:jsonb" json:"redirects"`
	MaintenanceEnabled         bool              `gorm:"not null;default:false" json:"maintenance_enabled"`
	MaintenancePage            string            `gorm:"type:text" json:"maintenance_page"`
	MaintenanceRetryAfter      int               `gorm:"not null;default:3600" json:"maintenance_retry_after"`
	CustomHeaders              map[string]string `gorm:"serializer:json;type:jsonb" json:"custom_headers"`
	CustomFilters              []CustomFilter    `gorm:"serializer:json;type:jsonb" json:"custom_filters"`

	// Cert reference and per-domain certificate mode
	CertID           *uuid.UUID        `gorm:"type:uuid" json:"cert_id"`
	CertMode         string            `gorm:"type:text;not null;default:'combined'" json:"cert_mode"`
	CertGroupConfigs map[string]string `gorm:"serializer:json;type:jsonb" json:"cert_group_configs,omitempty"`

	// Status
	Enabled bool `gorm:"not null" json:"enabled"`

	// Path-based overrides (loaded on demand)
	Locations []SiteLocation `gorm:"foreignKey:SiteID" json:"locations,omitempty"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// SiteLocation overrides a site's configuration for a path prefix. Nil
// pointers inherit the site/template value. The longest matching prefix wins.
type SiteLocation struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SiteID     uuid.UUID `gorm:"type:uuid;index;not null" json:"site_id"`
	PathPrefix string    `gorm:"not null" json:"path_prefix"`
	Enabled    bool      `gorm:"not null" json:"enabled"`

	UpstreamURL                *string        `json:"upstream_url"`
	UpstreamHost               *string        `json:"upstream_host"`
	UpstreamAutoScheme         *bool          `json:"upstream_auto_scheme"`
	UpstreamSNIFromHost        *bool          `json:"upstream_sni_from_host"`
	UpstreamInsecureSkipVerify *bool          `json:"upstream_insecure_skip_verify"`
	UpstreamAllowPrivate       bool           `json:"-"`
	GeoIPEnabled               *bool          `json:"geoip_enabled"`
	GeoIPMode                  *string        `json:"geoip_mode"`
	GeoIPCountries             StringArray    `gorm:"type:jsonb" json:"geoip_countries"`
	HTTP3Enabled               *bool          `json:"http3_enabled"`
	RateLimitRPS               *int           `json:"rate_limit_rps"`
	RateLimitBurst             *int           `json:"rate_limit_burst"`
	CacheEnabled               *bool          `json:"cache_enabled"`
	CacheTTL                   *int           `json:"cache_ttl"`
	CacheMaxObjectKB           *int           `json:"cache_max_object_kb"`
	AuthEnabled                *bool          `json:"auth_enabled"`
	WAFMode                    *string        `json:"waf_mode"`
	WAFEngine                  string         `gorm:"not null;default:'inherit'" json:"waf_engine"`
	MethodsMode                string         `gorm:"not null;default:'inherit'" json:"methods_mode"`
	AllowedMethods             StringArray    `gorm:"type:jsonb" json:"allowed_methods"`
	BotMode                    string         `gorm:"not null;default:'inherit'" json:"bot_mode"`
	BotAllow                   StringArray    `gorm:"type:jsonb" json:"bot_allow"`
	BotBlock                   StringArray    `gorm:"type:jsonb" json:"bot_block"`
	BotVerify                  *bool          `json:"bot_verify"`
	BotExempt                  *bool          `json:"bot_exempt"`
	BotGeoExempt               *bool          `json:"bot_geo_exempt"`
	CustomBotsMode             string         `gorm:"not null;default:'inherit'" json:"custom_bots_mode"`
	CustomBots                 []CustomBot    `gorm:"serializer:json;type:jsonb" json:"custom_bots"`
	Redirects                  []RedirectRule `gorm:"serializer:json;type:jsonb" json:"redirects"`
	CustomFilters              []CustomFilter `gorm:"serializer:json;type:jsonb" json:"custom_filters"`
	AuthUsersMode              string         `gorm:"not null;default:inherit" json:"auth_users_mode"`
	IPRulesMode                string         `gorm:"not null;default:inherit" json:"ip_rules_mode"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// ACMEProvider stores a custom ACME directory/account profile. EABHMACEnc is
// AES-GCM encrypted with the instance secret and never returned by the API.
type ACMEProvider struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name            string    `gorm:"not null" json:"name"`
	DirectoryURL    string    `gorm:"not null" json:"directory_url"`
	Profile         string    `gorm:"size:100" json:"profile"`
	ValidityDays    int       `gorm:"not null;default:0" json:"validity_days"`
	RenewBeforeDays int       `gorm:"not null;default:0" json:"renew_before_days"`
	EABEnabled      bool      `gorm:"not null;default:false" json:"eab_enabled"`
	EABKeyID        string    `json:"eab_key_id"`
	EABHMACEnc      string    `gorm:"type:text" json:"-"`
	Email           string    `json:"email"`
	Enabled         bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Certificate struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID       uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	SiteID         *uuid.UUID `gorm:"type:uuid;index" json:"site_id,omitempty"`
	ACMEProviderID *uuid.UUID `gorm:"type:uuid;index" json:"acme_provider_id,omitempty"`
	ACMEGroupKey   string     `gorm:"type:text" json:"acme_group_key,omitempty"`
	Domain         string     `gorm:"not null" json:"domain"`
	CertPEM        string     `gorm:"type:text" json:"-"`
	KeyPEM         string     `gorm:"type:text" json:"-"`
	CertPath       string     `gorm:"type:text" json:"-"`
	KeyPath        string     `gorm:"type:text" json:"-"`
	CSRPath        string     `gorm:"type:text" json:"-"`
	CSRPEM         string     `gorm:"column:csr_pem;type:text" json:"-"`
	HasCSR         bool       `gorm:"-" json:"has_csr"`
	Issuer         string     `json:"issuer"`
	NotBefore      *time.Time `json:"not_before"`
	NotAfter       *time.Time `json:"not_after"`
	AutoRenew      bool       `gorm:"default:false" json:"auto_renew"`
	Source         string     `gorm:"default:manual" json:"source"`
	Email          string     `json:"email"`
	Domains        []string   `gorm:"-" json:"domains,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// CertificateNotice records an expiry notification so each certificate is
// only reported once per expiry date and threshold.
type CertificateNotice struct {
	ID       uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CertID   uuid.UUID `gorm:"type:uuid;uniqueIndex:idx_cert_notice;not null" json:"cert_id"`
	NotAfter time.Time `gorm:"uniqueIndex:idx_cert_notice;not null" json:"not_after"`
	Days     int       `gorm:"uniqueIndex:idx_cert_notice;not null" json:"days"`
	SentAt   time.Time `json:"sent_at"`
}

type IPListEntry struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Kind      string     `gorm:"not null" json:"kind"`
	Value     string     `gorm:"not null" json:"value"`
	Note      string     `json:"note"`
	ExpiresAt *time.Time `gorm:"index" json:"expires_at"`
	Source    string     `gorm:"default:manual" json:"source"`
	CreatedAt time.Time  `json:"created_at"`
}

// ExternalBlocklist stores metadata for a remotely fetched IP/CIDR feed. The
// addresses themselves live in a compact snapshot on disk and in memory so the
// database and GUI stay small even for multi-million-entry feeds.
type ExternalBlocklist struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug            string     `gorm:"uniqueIndex;not null" json:"slug"`
	Name            string     `gorm:"not null" json:"name"`
	URL             string     `gorm:"not null" json:"url"`
	LicenseNote     string     `json:"license_note"`
	Warning         bool       `json:"warning"`
	Enabled         bool       `json:"enabled"`
	IntervalSeconds int        `json:"interval_seconds"`
	LastSyncAt      *time.Time `json:"last_sync_at"`
	LastSuccessAt   *time.Time `json:"last_success_at"`
	EntryCount      int        `json:"entry_count"`
	LastError       string     `json:"last_error"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// BanStrike counts how often the 404 auto-ban fired for an IP. It drives the
// escalation tiers (short ban -> long ban -> permanent) and survives restarts.
type BanStrike struct {
	ID      uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	IP      string    `gorm:"uniqueIndex;not null" json:"ip"`
	Strikes int       `json:"strikes"`
	LastAt  time.Time `json:"last_at"`
}

// AdminIPRule restricts access to the admin GUI itself (independent of the
// per-site IP lists). Loopback is always allowed by the enforcement layer.
type AdminIPRule struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Kind      string    `gorm:"not null" json:"kind"` // allow | deny
	Value     string    `gorm:"not null" json:"value"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// AdminGeoPolicy is the singleton GeoIP policy for the admin GUI.
type AdminGeoPolicy struct {
	ID        uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Enabled   bool        `json:"enabled"`
	Mode      string      `json:"mode"` // allow | block
	Countries StringArray `gorm:"type:jsonb" json:"countries"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// APIKey authenticates scripts against /api/v1. Only the SHA-256 hash of the
// key is stored; the plaintext is shown once at creation.
type APIKey struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID       uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	Name         string     `gorm:"not null" json:"name"`
	KeyHash      string     `gorm:"uniqueIndex;not null" json:"-"`
	Prefix       string     `json:"prefix"`
	RateLimitRPM *int       `json:"rate_limit_rpm"`
	ExpiresAt    *time.Time `json:"expires_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
}

// APIIPRule is an entry of the global API IP allowlist. An empty list means
// only loopback may use API keys.
type APIIPRule struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Value     string    `gorm:"not null" json:"value"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// APISettings is the singleton with API-wide defaults.
type APISettings struct {
	ID                  uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	DefaultRateLimitRPM int       `json:"default_rate_limit_rpm"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type GeoIPRule struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID    uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	SiteID      *uuid.UUID `gorm:"type:uuid;index" json:"site_id"`
	CountryCode string     `gorm:"not null" json:"country_code"`
	Action      string     `gorm:"not null" json:"action"`
	Priority    int        `gorm:"default:0" json:"priority"`
	CreatedAt   time.Time  `json:"created_at"`
}

type SiteAuthUser struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SiteID       uuid.UUID  `gorm:"type:uuid;index;not null" json:"site_id"`
	LocationID   *uuid.UUID `gorm:"type:uuid;index" json:"location_id"`
	Username     string     `gorm:"not null" json:"username"`
	PasswordHash string     `gorm:"not null" json:"-"`
	Active       bool       `gorm:"default:true" json:"active"`
	CreatedAt    time.Time  `json:"created_at"`
}

type SiteIPRule struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SiteID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"site_id"`
	LocationID *uuid.UUID `gorm:"type:uuid;index" json:"location_id"`
	Kind       string     `gorm:"not null" json:"kind"`
	Value      string     `gorm:"not null" json:"value"`
	Note       string     `json:"note"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AuditLog struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID   *uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	UserID     *uuid.UUID `gorm:"type:uuid;index" json:"user_id"`
	UserEmail  string     `json:"user_email"`
	Action     string     `gorm:"index" json:"action"`
	Resource   string     `json:"resource"`
	ResourceID string     `json:"resource_id"`
	Method     string     `json:"method"`
	Path       string     `json:"path"`
	Status     int        `json:"status"`
	IP         string     `json:"ip"`
	Worker     string     `gorm:"index" json:"worker"`
	Details    string     `json:"details"`
	CreatedAt  time.Time  `gorm:"index" json:"created_at"`
}

type GoodActor struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Value     string    `gorm:"not null" json:"value"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// RefreshToken tracks issued refresh tokens for rotation and revocation.
type RefreshToken struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	JTI        string     `gorm:"uniqueIndex;not null" json:"jti"`
	ExpiresAt  time.Time  `gorm:"index;not null" json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	ReplacedBy string     `json:"replaced_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

// SystemSetting stores cluster-wide runtime settings as JSON (notifications,
// security, backup) so every worker sees the same configuration.
type SystemSetting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"-"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ACMEObject stores certmagic's ACME state (account keys, certificate
// resources and HTTP-01 challenge tokens) so every worker shares it.
type ACMEObject struct {
	Key       string    `gorm:"primaryKey;size:512" json:"key"`
	Value     []byte    `gorm:"type:bytea;not null" json:"-"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ACMELock coordinates certmagic operations (account setup, issuance) across
// workers. Expired locks are taken over by the next worker.
type ACMELock struct {
	Name      string    `gorm:"primaryKey;size:128" json:"name"`
	Owner     string    `gorm:"size:64;not null" json:"owner"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expires_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Worker is one Bastion instance sharing the database.
type Worker struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name          string    `gorm:"uniqueIndex;not null" json:"name"`
	Hostname      string    `json:"hostname"`
	IP            string    `json:"ip"`
	LastHeartbeat time.Time `gorm:"index" json:"last_heartbeat"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// WorkerLock coordinates background jobs between workers. Expired locks can be
// taken over by another worker.
type WorkerLock struct {
	Name      string    `gorm:"primaryKey;size:128" json:"name"`
	WorkerID  uuid.UUID `gorm:"type:uuid;index;not null" json:"worker_id"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expires_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WAFLog stores one Coraza/CRS rule match for the dedicated audit log.
type WAFLog struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Time          time.Time  `gorm:"index" json:"time"`
	SiteID        *uuid.UUID `gorm:"type:uuid;index" json:"site_id"`
	Domain        string     `gorm:"index" json:"domain"`
	ClientIP      string     `gorm:"index" json:"client_ip"`
	Country       string     `json:"country"`
	Method        string     `json:"method"`
	Path          string     `gorm:"type:text" json:"path"`
	UserAgent     string     `gorm:"type:text" json:"user_agent"`
	TransactionID string     `json:"transaction_id"`
	RuleID        string     `gorm:"index" json:"rule_id"`
	Message       string     `gorm:"type:text" json:"message"`
	Data          string     `gorm:"type:text" json:"data"`
	Severity      string     `json:"severity"`
	Tags          string     `json:"tags"`
	Phase         string     `json:"phase"`
	Action        string     `gorm:"index" json:"action"` // audit | block
	Status        int        `json:"status"`
	Worker        string     `json:"worker"`
	CreatedAt     time.Time  `json:"created_at"`
}

func AutoMigrate(d *gorm.DB) error {
	hadCertMode := d.Migrator().HasTable(&Site{}) && d.Migrator().HasColumn(&Site{}, "cert_mode")
	// Early 1.3.1 test builds created "csrpem" (GORM's default for CSRPEM).
	// Rename it before AutoMigrate so databases upgraded from such a build keep
	// using the documented "csr_pem" column.
	if d.Migrator().HasTable(&Certificate{}) && d.Migrator().HasColumn(&Certificate{}, "csrpem") &&
		!d.Migrator().HasColumn(&Certificate{}, "csr_pem") {
		if err := d.Exec("ALTER TABLE certificates RENAME COLUMN csrpem TO csr_pem").Error; err != nil {
			return err
		}
	}
	if err := d.AutoMigrate(&Tenant{}, &Role{}, &User{}, &SiteTemplate{}, &Site{}, &SiteLocation{}, &ACMEProvider{}, &Certificate{}, &CertificateNotice{}, &GeoIPRule{}, &IPListEntry{}, &ExternalBlocklist{}, &AuditLog{}, &GoodActor{}, &SiteAuthUser{}, &SiteIPRule{}, &RefreshToken{}, &BanStrike{}, &AdminIPRule{}, &AdminGeoPolicy{}, &APIKey{}, &APIIPRule{}, &APISettings{}, &SystemSetting{}, &Worker{}, &WorkerLock{}, &ACMEObject{}, &ACMELock{}, &WAFLog{}); err != nil {
		return err
	}
	// Existing per-domain sites created before cert_mode existed already have
	// group ACME certificates; remember that mode on first upgrade only.
	if !hadCertMode && d.Migrator().HasColumn(&Site{}, "cert_mode") {
		if err := d.Exec(`UPDATE sites SET cert_mode = 'per_domain'
			WHERE deleted_at IS NULL AND id IN (
				SELECT DISTINCT site_id FROM certificates
				WHERE site_id IS NOT NULL AND acme_group_key IS NOT NULL
				  AND acme_group_key <> '' AND acme_group_key <> 'all'
				  AND source IN ('letsencrypt', 'acme')
			)`).Error; err != nil {
			return err
		}
	}
	return nil
}
