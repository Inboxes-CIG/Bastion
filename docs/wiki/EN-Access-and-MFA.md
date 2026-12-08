# Access & MFA

![Global allowlist and blocklist.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/12-ip-lists.png)

*Global allowlist and blocklist.*


Bastion checks several protection layers in a fixed order.

## Check order

1. **Admin host?** → GUI/API, security filters skipped (lockout protection).
2. **Global IP deny list** → block.
3. **CrowdSec ban** → block.
4. **Resolve site** (domain/extra domains) → otherwise `502`.
5. **Site disabled** → silent block (`444` in the log).
6. **Site IP rules** (deny → block, allow → auth bypass).
7. **Basic Auth** (site or location).
8. **GeoIP** (location/site/template + rules).
9. **Rate limit** (location/site/template).
10. **Cache** / reverse proxy to the upstream.

> **Admin hosts:** Any IP address used as a host plus all entries in `server.admin_hosts` are admin hosts. If the list is empty, `localhost` applies; every IP address is also an admin host automatically. Set `server.admin_hosts` for your GUI domain. Admin hosts are exempt from IP lists, CrowdSec, GeoIP and rate limiting.

## Global IP lists

**IP Lists** in the GUI, table `ip_list_entries`.

- `kind`: `allow` or `deny`
- `value`: IPv4, IPv6 or CIDR
- `note`: free text
- `expires_at`: optional expiry; expired entries are removed automatically

Behavior:

- **Deny** blocks immediately (also during the TLS handshake).
- **Allow** skips CrowdSec, GeoIP and rate limiting — **not** the per-site login.
- The list reloads every 60 seconds; GUI changes take effect immediately.

## External blocklists

In the **External blocklists** tab of the **IP lists** page you can enable predefined remote feeds. All presets are **disabled by default**. `!!` marks feeds with a license/commercial-use note; the explanation is shown next to the feed.

| Preset | License / note |
|---|---|
| IPsum | Unlicense/public domain – commercial use allowed |
| blocklist.de | free; very large download volumes may be limited |
| Tor Exit Nodes | CC BY 4.0 – attribution required; Tor users are not automatically malicious |
| FireHOL level1/2/3 | aggregates e.g. Spamhaus DROP; check commercial-use terms |
| ThreatHive | commercial internal use allowed; do not resell or bundle into a paid product |
| Bitwire Inbound | CC BY-NC-SA 4.0 – **non-commercial only**; contains Spamhaus data |

Behavior:

- global for all sites
- background download; the last valid snapshot stays active on errors
- snapshots under `/var/lib/bastion/blocklists/`
- matches are closed silently (`444`) and logged as `external:<slug>`
- manual allowlist entries override external feeds
- admin hosts stay exempt
- large feeds (Bitwire: ~4M entries) use noticeable RAM; enable presets individually

## Custom filters

You can create rules per **site**, **template** and **location**. A rule can match User-Agent and path:

- **User-Agent:** `contains` (case-insensitive) or `regex`
- **Path:** `contains`, `prefix` or `regex`
- **Method:** optional, e.g. `GET`
- **Action:** `block` (silent `444`) or `log` (access log only)

All configured conditions of a rule must match (**AND**). Rules are checked in order; the first match wins. The access log records `filter:<name>`.

- The **global allowlist takes precedence**: allowlisted IPs are not blocked by custom filters.
- **Site/location:** `custom_filters = null` inherits the template rules; an own list (including an empty one) replaces them.
- Regexes use Go/RE2 and are validated on save.
- GUI: **Site → Filters**, **Template → Security**, **Location → Custom filters**.

## Block responses (`444`)

Blocked requests are closed **without an HTTP response**. The access log records `status: 444` – an nginx-style marker for "connection closed without a response". No 444 status line is sent to the client.

This applies to:

- global IP deny list and external blocklists
- CrowdSec bans
- GeoIP blocks
- disabled sites
- active 404 auto-bans (including on the admin host)

HTTP/1.1 connections are closed; HTTP/2 streams are aborted. The log keeps `blocked: true` and `block_reason` (e.g. `blacklist`, `crowdsec`, `geoip`, `auto_ban`).

**GUI access control** via IP/GeoIP allow rules intentionally stays at `403` with a short explanation so operators can spot misconfiguration.

## GUI access control (IP + GeoIP)

The admin UI has its **own** access control, independent of the site rules (**Settings → GUI-Security**, superadmin only):

- **GUI allow/block list**: dedicated IP/CIDR rules (table `admin_ip_rules`). A block wins; once the allowlist is non-empty only its entries are permitted.
- **GeoIP policy**: block countries or allow only specific countries. An empty country list disables the GeoIP restriction.
- **Loopback (127.0.0.1)** is always allowed (health checks, server tooling).
- **Lockout guard**: changes that would block your own access are rejected with `400` and rolled back.
- Changes are recorded in the audit log as "GUI-Regel …" / "GUI-GeoIP …".

## Site IP rules

Per site under **Site → Access**:

- **Deny** blocks the IP for this site.
- **Allow** skips the site login (Basic Auth), but **not** GeoIP or rate limiting.

Locations have `ip_rules_mode`:

- `inherit` → site rules apply
- `own` → only the location's own rules apply (site rules are **replaced**, not additive)

Location rules are managed via **Site → Access → Access scope**. A location allow skips the location login; a location deny blocks it. The global whitelist does **not** bypass the site login.

## Basic Auth per site/location

- Users are managed per site (`SiteAuthUser`, bcrypt).
- `auth_enabled` can be set per site and per location.
- Locations have `auth_users_mode`:
  - `inherit` → site users
  - `own` → location-specific user list
- After **3 failed attempts**, the site+location+IP combination is locked for **5 minutes** → `429` with `Retry-After: 300`.
- A successful login resets the counter.
- Requests with an `Authorization` header bypass the response cache.

**Management:** **Site → Access → Access scope** (site or location). It shows and edits the users and IP rules of the selected scope. The `inherit`/`own` modes are set in the **Locations** tab.

## Automatic 404 ban

Bastion counts **404 responses per client IP** inside a time window. When the threshold is exceeded, the IP is added automatically as a **deny** entry with an expiry to the global blocklist – **escalating**:

1. **Stage 1:** short ban (default `10m`)
2. **Stage 2:** long ban (default `24h`)
3. **Stage 3+:** permanent

The per-IP stage counter is persisted in the `ban_strikes` table and decays after 30 days without incidents. A manual permanent deny for the same IP takes precedence and suppresses further auto entries.

Defaults:

```yaml
security:
  auto_ban_404:
    enabled: true
    threshold: 50
    window_seconds: 600
    first_ban: 10m
    second_ban: 24h
```

- 50 × 404 within 10 minutes → ban.
- After the ban expires, Bastion removes the entry automatically (reload every 60 s); only then can the same IP see traffic again.
- **Not counted:** authenticated API requests (`Authorization`), globally allowlisted IPs, static assets, status ≠ 404.
- **Admin/API 404s without Authorization are counted** (scanners/probes); unknown `/api/*` paths return `404` for this.
- An active auto-ban also denies the admin host. The **real peer IP** is used; incoming `X-Forwarded-For`/`X-Real-IP` intentionally do not feed the admin auto-ban (spoofing protection).
- The ban is recorded in the **audit log** as `auto_ban`.
- The blocked request appears in the **access log** with `status: 444` and `block_reason: "auto_ban"`; the client receives no response.
- The IP list reloads immediately; further requests are blocked.

**Tuning:** edit `/etc/bastion/config.yaml` and restart. Raise the threshold for busy APIs; lower it for static sites.

**Caution:** the ban is global across all sites. A single page with many missing assets could hit a legitimate IP, so do not set the threshold too low.

## TOTP MFA (optional)

Every GUI user can enable MFA under **Settings → Two-Factor Authentication (MFA)**.

- Standard TOTP (RFC 6238), 6 digits, 30 seconds
- QR code + manual key
- Secret stored encrypted with **AES-256-GCM** (key derived from `auth.session_secret`; older secrets encrypted with `jwt_secret` remain readable)
- Two-step login: password → `mfa_token` (5 min) → code → tokens
- **Disabling** requires the current TOTP code **and** the account password
- No recovery codes

**Reset MFA** (e.g. lost device):

```sql
UPDATE users SET mfa_enabled = false, mfa_secret = '' WHERE email = '<user-email>';
```

## Sessions

- Access token: 15 minutes
- Refresh token: 7 days, rotating; used tokens are blacklisted server-side (table `refresh_tokens`). Reuse revokes the whole family.
- MFA token: 5 minutes
- Logout and password changes revoke all refresh tokens of the account.
- GUI login lockout: 3 failed attempts / 10 minutes per IP **and** email → `429`.

Next: [GeoIP & CrowdSec](https://github.com/Inboxes-CIG/Bastion/wiki/EN-GeoIP-and-CrowdSec)
