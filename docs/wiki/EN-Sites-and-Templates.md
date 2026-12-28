# Sites & templates

![Site list with template, upstream and status.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/03-sites.png)

*Site list with template, upstream and status.*

![Templates for reusable site settings.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/09-templates.png)

*Templates for reusable site settings.*


A **site** connects one or more domains to an upstream. **Templates** hold reusable defaults; each site can override or inherit individual values. **Locations** override the site configuration for a path prefix.

## Site fields

| Field | Meaning |
|---|---|
| `domain` | Primary domain (host matching) |
| `extra_domains` | Additional domains/aliases, same upstream |
| `notes` | Free-form site remark/note (documentation only) |
| `upstream_url` | Target, e.g. `http://127.0.0.1:3000` |
| `upstream_host` | Optional `Host` header to the backend |
| `upstream_auto_scheme` | Optional: follow the incoming request scheme for the upstream (HTTP → `http://`, HTTPS → `https://`); host, port and path stay from `upstream_url`. `null`/inherit = template value |
| `upstream_sni_from_host` | For HTTPS upstreams, use the **requested domain** (or effective Host header) as TLS SNI; required by backends with strict SNI checks and sites with multiple domains |
| `upstream_insecure_skip_verify` | Ignore the HTTPS upstream's TLS certificate (self-signed backends only) |
| `tenant_id` | Tenant |
| `template_id` | Optional template |
| `cert_id` | Associated certificate |
| `enabled` | Site active/inactive (inactive → silent block, `444` in the access log) |
| `auth_enabled` | Per-site Basic Auth |
| `waf_mode` | Baseline WAF for XSS/SQLi/LFI: `off`, `audit` (log only) or `block` (silent block) |
| `custom_filters` | Custom User-Agent/path rules; `null` inherits template rules, an own list replaces them |
| `cache_enabled` / `cache_ttl` / `cache_max_object_kb` | Response cache |
| `rate_limit_rps` / `rate_limit_burst` | Token bucket |
| `geoip_enabled` / `geoip_mode` / `geoip_countries` | Country filter |
| `http3_enabled` | Advertise HTTP/3 via `Alt-Svc` |
| `http2_enabled` | HTTP/2 (always available server-side) |
| `force_https`, `hsts_enabled`, `hsts_max_age` | See limitations |
| `websocket_enabled` | WebSocket upgrades (passed through automatically) |
| `compression_enabled` | See limitations |
| `max_body_size_mb` | See limitations |
| `custom_headers` | See limitations |

## Locations (path overrides)

A location applies to a path prefix and can override almost everything a site configures:

| Field | Meaning |
|---|---|
| `path_prefix` | Path, e.g. `/api` or `/static` |
| `enabled` | Location active/inactive |
| `upstream_url` / `upstream_host` | Dedicated backend for this path |
| `upstream_auto_scheme` | Use the upstream scheme (http/https) automatically matching the incoming request for this path |
| `upstream_sni_from_host` | Build the TLS SNI for this path from the requested domain |
| `upstream_insecure_skip_verify` | Disable TLS verification for the HTTPS upstream |
| `auth_enabled` | Basic Auth for this path |
| `waf_mode` | WAF mode for this path (`off`, `audit`, `block`) |
| `custom_filters` | Custom filters for this path; `null` inherits site/template rules |
| `auth_users_mode` | `inherit` = site users, `own` = location-specific users |
| `ip_rules_mode` | `inherit` = site rules, `own` = location-specific allow/deny rules |
| `cache_enabled` / `cache_ttl` / `cache_max_object_kb` | Cache override |
| `rate_limit_rps` / `rate_limit_burst` | Rate-limit override |
| `geoip_enabled` / `geoip_mode` / `geoip_countries` | GeoIP override |
| `http3_enabled` | HTTP/3 override |

**Inheritance:** `Location → Site → Template → internal default`. Unset fields (`null` / “inherit”) fall back to the next level.

**Path matching:**

- The **longest** matching prefix wins.
- Prefixes match whole segments: `/api` matches `/api` and `/api/v1`, but **not** `/apix`.
- `/` is a catch-all for every path.
- There is **no** wildcard matching for paths.
- Disabled locations are skipped; the site configuration applies instead.

**Important:**

- **Own or inherited users:** `auth_users_mode=inherit` uses the site users, `own` uses a location-specific user list.
- **Own or inherited IP rules:** `ip_rules_mode=inherit` uses the site rules, `own` uses a location-specific allow/deny list. “Own” **replaces** the site rules; it is not additive.
- Own users/rules are managed under **Site → Access** with the **Access scope** selector (site or location).
- `auth_enabled` still controls whether a login is required for the location.
- If `own` is selected and the list is empty, there are no valid users/rules – auth denies everyone not allow-listed by the location.
- Creating/updating/deleting a location clears the site's cache.
- Locations are managed in the GUI under **Site → Locations**.

### Example

| Prefix | Upstream | Auth | Cache |
|---|---|---|---|
| `/` (site) | `http://127.0.0.1:3000` | off | off |
| `/api` | `http://127.0.0.1:8080` | off | off |
| `/static` | `http://127.0.0.1:9000` | off | on, 1 h |
| `/admin` | `http://127.0.0.1:3000` | **on** | off |

## Template inheritance

Each field is a pointer (`*bool`, `*int`, `*string`):

- **Value set** → site/location value applies.
- **`null` / “inherit”** → value from the next level.
- **Template empty** → internal default.

## Host matching

Bastion compares the `Host` header (without port), case-insensitively, with `domain` and all `extra_domains`. No match → `502 Bad Gateway` with `block_reason=unknown_site`.

## Domains in the GUI

- **Alias domains** can be entered comma-, space- or newline-separated (e.g. `www.example.com shop.example.com` or `www.example.com, shop.example.com`). Leaving the field and saving replaces spaces with commas; the API also normalizes `extra_domains` (comma, semicolon, whitespace, newline) and removes duplicates.
- Under **Site → Domains** there is a free-text field **Web server configuration (snippet)**: pasted Apache, nginx or LiteSpeed configurations are scanned for domains (`ServerName`/`ServerAlias`, `server_name`, `vhDomain`/`vhAliases`); the found domains (excluding the primary domain and existing entries) are added to the alias domains.
- **Copy templates:** in the template list, the copy icon creates a complete copy of all settings named `<Name> (Kopie)`.

## Creating sites from the command line (`bastion_add_site`)

On installed systems the console helper is available at `/usr/local/bin/bastion_add_site` (in the source tree `./bastion_add_site`). It creates sites directly through the database, without a GUI/API login, and requires `python3` and `psql`. Configuration and database access are read from `/etc/bastion/config.yaml` (override with `BASTION_CONFIG` or `--config`).

### Single site

```bash
bastion_add_site \
  --domain "example.com" \
  --alias-domains "www.example.com,foo.example.com" \
  --template "Default" \
  --tenant "Default"
```

| Option | Meaning |
|---|---|
| `--domain <FQDN>` | Primary domain (required); lowercased, trailing dot removed and validated |
| `--alias-domains <FQDN,FQDN,...>` | Optional alias domains, comma-separated; may be repeated; duplicates are removed |
| `--template <NAME>` | Template name within the tenant (case-insensitive, required) |
| `--tenant <NAME>` | Tenant name or slug (case-insensitive, required) |
| `--csv <FILE>` | Import from a semicolon-separated CSV file instead of single values |
| `--config <FILE>` | Alternative `config.yaml` (default: `$BASTION_CONFIG` or `/etc/bastion/config.yaml`) |
| `--dry-run` | Validate everything and print what would be created without writing to the database |

### CSV import

The CSV file is UTF-8 (BOM allowed), **semicolon-separated** and has a header row. `alias-domains` is optional and contains comma-separated FQDNs. Blank lines and lines starting with `#` are ignored.

```csv
domain;alias-domains;template;tenant
example.com;www.example.com,foo.example.com;Default;Default
example.org;;Default;Default
```

```bash
bastion_add_site --csv sites.csv --dry-run   # validate only
bastion_add_site --csv sites.csv             # create sites
```

- A CSV import runs in **one transaction** (all-or-nothing): if any row fails, nothing is created.
- Error messages include the file name and line number.
- `--csv` cannot be combined with `--domain`/`--alias-domains`/`--template`/`--tenant`.

### Behavior and checks

- Domains are normalized (lowercase, trailing dot removed) and validated as FQDNs; wildcards are rejected.
- `--tenant` resolves by ID, slug or name; `--template` resolves by ID or name within that tenant.
- Primary and alias domains are checked against existing sites (including their aliases) and against other rows in the same CSV; conflicts abort with the name of the existing site.
- The new site is enabled (`enabled=true`) and inherits all settings from the template (`template_id`); the remaining override fields stay empty.
- **No TLS certificate:** issue or assign the certificate afterwards in the GUI (Site → TLS & Certificate or ACME).
- Every created site writes an audit log entry (`action=create`, `resource=sites`, `user_email=cli`, `method=CLI`, `path=bastion_add_site`).
- Output per site: `created site_id=<uuid> domain=<domain> aliases=<...> template=<...> tenant=<...>`; exit code `0` on success, `1` on errors, `2` on invalid syntax.

## Upstream

- `upstream_url` must be a complete `http://` or `https://` target.
- With `upstream_auto_scheme: true` (site/template/location), the scheme of `upstream_url` is replaced per request with the incoming request scheme: HTTP → `http://`, HTTPS → `https://`. Host, port and path are preserved. The SSRF check runs on the effective URL; `X-Forwarded-Proto` stays the client protocol. `null`/inherit = template/site value, default `off`.
- Bastion sets `X-Forwarded-Proto: https`, `X-Forwarded-Host` and (if configured) the `Host` header.
- WebSocket upgrades are supported automatically.
- The upstream must be reachable from the Bastion host; `127.0.0.1` refers to the Bastion server.

### SSRF protection (v1.0.6)

Upstream targets are checked both on save and at request time to prevent server-side request forgery:

- Only `http`/`https` schemes; `file:`, `gopher:` and friends are rejected.
- Loopback, link-local (including `169.254.169.254` cloud metadata), CGNAT (`100.64/10`) and RFC1918 ranges are blocked by default.
- Hostnames are resolved on save; a name that resolves to a private address is rejected.
- **Exceptions:** the tenant list `allowed_upstream_hosts` (GUI → Tenants; primary place), optionally the global `security.upstream.allowed_hosts`, or `security.upstream.allow_private: true`.
- On create/update: `400` with `upstream: …`; at runtime every request re-checks the target (DNS re-resolution with a short cache) and answers `502` with `block_reason=ssrf` on violations.

> **Example:** a backend in the `10.0.0.0/8` network only works if that CIDR is in `security.upstream.allowed_hosts` (or the tenant allowlist).

> **HTTPS upstream with a self-signed certificate:** set `upstream_insecure_skip_verify` (site/location/template) to `true`. This disables certificate verification towards the backend. Only use it when the upstream is trusted and the certificate cannot be fixed otherwise.

> **WAF (XSS/SQLi/LFI):** `waf_mode` checks the query string, selected headers and the request body for common XSS/SQLi patterns. It also detects local file inclusion patterns (path traversal, sensitive files, stream wrappers, null bytes). `audit` only records `waf_xss`/`waf_sqli` in the access log; `block` closes the request silently. This is a **baseline check**, not a full mod_security/CRS replacement; use `audit` first if false positives are a concern. The body scan limit is global via `security.waf.scan_body_kb` (default 64).

> **Backend with strict SNI checks:** If the backend compares SNI and the HTTP `Host` (e.g. Apache `SSLPolicy secure`), set `upstream_sni_from_host: true`. Bastion still connects to `upstream_url`, but uses the requested domain as TLS SNI — including sites with multiple domains/aliases. Without this option, the host from the upstream URL remains the SNI.

## HTTP/2 and HTTP/3

- **HTTP/2** is configurable per site/template via `http2_enabled` (default: on). Negotiation happens during the TLS handshake via ALPN; changes apply to **new** connections (SNI cache max. 10 s). When off, HTTP/1.1 is negotiated.
- **Without a certificate for the host** (exact domain or matching wildcard in the SNI cache), **neither HTTP/2 nor HTTP/3** is offered: ALPN negotiates HTTP/1.1 only, HTTP/3 handshakes are rejected and `Alt-Svc` is not sent. This affects e.g. per-domain groups set to “No certificate”.
- **HTTP/3** is advertised when `http3_enabled` (location/site/template) or global `server.http3` is enabled:

```
Alt-Svc: h3=":443"; ma=86400
```

UDP/443 must be open in the firewall.

## Force HTTPS

If **Force HTTPS** is enabled for a site or template (default), HTTP requests are redirected to HTTPS with `301` – **but only for hosts that have a certificate in the SNI cache** (exact domain or matching wildcard). Domains without a certificate (e.g. a per-domain group set to "No certificate") remain reachable over HTTP and are proxied to the upstream (`X-Forwarded-Proto: http`). If the option is explicitly disabled for a site, all HTTP requests are proxied to the upstream.

Admin hosts and IP addresses are **always** redirected to HTTPS, regardless of the site setting.

## HTTP methods

Under **Site → HTTP**, **Template → HTTP** and in every location you can set an allowlist:

- **All methods** (default)
- **Selected methods only:** GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS
- **Inherit** (site/location): use the template or site value

Disallowed methods receive `405 Method Not Allowed` with an `Allow` header. `HEAD` is allowed automatically when `GET` is allowed. Location rules override the site, which overrides the template.

## Redirects

Under **Site → Redirects** and in a location:

- **Prefix** or **Exact** matching
- Target as a relative path (`/new`) or an absolute `http(s)` URL
- Status `301`, `302`, `307`, `308`
- **Preserve path** appends the remaining path to the target
- **Preserve query** keeps the original query string

The longest matching prefix wins. Location redirects replace the site redirects. Redirects are evaluated after security checks and before auth/cache/upstream. Self-loops are rejected when saving.

## Maintenance mode

Under **Site → Maintenance**:

- Maintenance on/off
- **Retry-After** in seconds (1–86400)
- Custom HTML page; empty = built-in default page
- Placeholders `{{site}}` and `{{retry_after}}`

The response is `503 Service Unavailable` with `Retry-After` and `Cache-Control: no-store`. The global allowlist and site IP allowlist still pass through. Maintenance takes precedence over redirects, auth, cache and upstream; blacklist/CrowdSec/WAF checks stay in front.

## Bot management

Under **Site → Bots**, **Template → Bots** and in every location:

- **Off** (default)
- **Allowlist:** only allow selected bots; all other detected bots are silently blocked with `444`
- **Blocklist:** block selected bots
- The catalog covers search engines, AI crawlers, SEO, social, monitoring and security scanners.
- **rDNS verification:** Googlebot, Bingbot, Applebot and Amazonbot are checked via forward-confirmed rDNS. Mismatch → `bot_spoof` (`444`); DNS failure → fail open.
- **Exempt allowlisted bots:** allowlisted bots are not counted by rate limiting or bad behavior.
- Blocked bots appear in the access log as `bot_block` or `bot_spoof` with status `444`.
- **Custom bots:** per template/site/location you can define rules with a name, user-agent substring and action `allow`/`block`. They are evaluated before the catalog.
- In the template editor, **Bots** and **Filters** have their own tabs.

## Statistics (Sites → Statistics)

The **Statistics** page (sidebar under *Sites*) has the tabs **Top IPs & agents** (first) and **Overview**. The overview renders one tile per site with:

- requests, blocks and block rate for the selected range
- status distribution (2xx/3xx/4xx/5xx)
- the most frequent block reasons (including `blacklist` and `crowdsec` – requests blocked before site resolution are attributed via their Host header)

Searching by site or **alias domain** filters the tiles; the primary domain is always shown. Status and block reasons are rendered as a table with alternating row colors.

Ranges: **last 24 hours**, **last 7 days**, **last 30 days** and **all time** (full log retention). Non-superadmins only see their tenant's sites. Data comes from the daily logs in `/var/lib/bastion/logs`, not just the RAM buffer. The overview shows at most **10 sites per page**; page changes load the next page server-side and the aggregation is cached for 30 seconds.

### Top IPs & agents

The **Top IPs & agents** tab on the statistics page shows:

- Top blocked IPs with count, block reasons and last seen time
- Top allowed IPs
- **Top agents:** browsers and tools with normalized labels (e.g. `Chrome 157 · Windows`, `curl 8`)
- **Top bots:** known bot catalog plus unknown bot user agents, separate from agents
- Filters: time range (1h/24h/7d/30d), site, IP search, agent search and limit (10/25/50)

The analysis reads the access logs and caches the result for 30 seconds. Tenant admins only see their tenant's domains; the API is `GET /api/v1/stats/top`.

## Delete, disable and cache

- **Delete site** removes it (soft delete). The cache is **not** cleared automatically.
- **Disable site** → all requests are closed silently (`444` in the access log).
- **Disable location** → fall back to the site configuration.
- Clear the site cache manually after site changes; location changes clear it automatically.

## Response options (effective)

These options are applied in the request path and inherited from **site → template** (site override wins; `null` = inherit):

| Option | Effect |
|---|---|
| `hsts_enabled` / `hsts_max_age` | `Strict-Transport-Security: max-age=…` on HTTPS responses (default: off; `max-age <= 0` → 1 year) |
| `compression_enabled` | gzip for eligible responses (text/JSON/XML/SVG/JS; not for images, ranges, SSE, 204/304/101, `no-transform` or already encoded bodies); adds `Vary: Accept-Encoding`, weakens ETags |
| `max_body_size_mb` | Request body limit; exceeding it → `413` (including chunked bodies) |
| `custom_headers` | Custom response headers as a JSON object, e.g. `{"X-Robots-Tag":"noindex"}`; site `null` inherits, `{}` = none; protected headers (including `Content-Length`, `Content-Encoding`, `Connection`, `Upgrade`) are rejected |
| `http2_enabled` | HTTP/2 via ALPN (default: on); `off` → HTTP/1.1 for new TLS connections |
| `websocket_enabled` | Allow `Upgrade: websocket` (default: on); `off` → `403`. WebSockets use HTTP/1.1 (no RFC 8441 extended CONNECT) |

- `http2_enabled` changes apply to **new** connections (SNI cache max. 10 s); established connections keep their protocol.
- HSTS is only emitted over HTTPS; HTTP redirects do not carry the header.
- Compression works with the response cache: the cache stores the variant matching `Accept-Encoding`.
- In the GUI: **Site → Advanced** or the template dialog. In the API these fields are part of the site/template payload (`custom_headers` as a JSON object).

**Also effective:** upstream, domains, locations, templates/inheritance, enabled, auth, cache, rate limit, GeoIP, HTTP/3 and Force HTTPS.

Next: [Certificates](https://github.com/Inboxes-CIG/Bastion/wiki/EN-Certificates)
