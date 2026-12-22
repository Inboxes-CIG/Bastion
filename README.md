# Bastion

[![Release](https://img.shields.io/github/v/release/Inboxes-CIG/Bastion)](https://github.com/Inboxes-CIG/Bastion/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Bastion** is a self-hosted reverse proxy and security control panel. It combines TLS termination, automatic Let's Encrypt certificates, GeoIP filtering, CrowdSec integration, IP allow/deny lists, per-site Basic Auth, optional TOTP two-factor authentication for the GUI, rate limiting and HTTP response caching behind a modern web UI.
<img width="1154" height="687" alt="Bastion-Dashboard1" src="https://github.com/user-attachments/assets/f59cad31-fef0-4b29-9943-6731ec383537" />

## Documentation

Full documentation is available in German and English in the [Wiki](https://github.com/Inboxes-CIG/Bastion/wiki):

- [Deutsch](https://github.com/Inboxes-CIG/Bastion/wiki/DE-Start)
- [English](https://github.com/Inboxes-CIG/Bastion/wiki/EN-Home)

## Features

- Reverse proxy with TLS termination (SNI certificates)
- Let's Encrypt (HTTP-01) with automatic renewal + manual certificate upload
- Multi-domain sites with per-site templates and inherit/override settings
- GeoIP filtering (DB-IP Lite) per site/template, with country multi-select
- CrowdSec integration (bouncer, alerts, good actors / whitelist)
- IP allow/deny lists (global + per site)
- Per-site Basic Auth with user management and 3-failures/5-minutes lockout
- Path-based locations with their own upstream, auth users, IP rules, cache, rate limit and GeoIP settings
- Optional TOTP MFA for the GUI (Google Authenticator, Authy, 1Password, …)
- Automatic 404 flood ban (blocklist entry with note `404`)
- Bilingual GUI (German/English, selectable in Settings)
- HTTP/2 and HTTP/3 (QUIC)
- Rate limiting (token bucket, per site + client IP)
- HTTP response cache with per-site limits; honors backend Cache-Control (s-maxage/max-age), Expires, ETag/304, Vary and Age, with configurable TTL and size limits
- Optional TLS verification skip for self-signed HTTPS upstreams
- Multi-tenancy + RBAC (superadmin, tenant_admin, editor, viewer)
- Persistent access logs (JSONL) + audit log (logins and changes)
- Dashboard with live system metrics (CPU, RAM, disk), traffic (24h), top sites and blocked countries
- systemd service, single binary with embedded frontend
- Update check against GitHub releases

## Quick install

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh -o /tmp/get.sh
sudo bash /tmp/get.sh
```

### Installer options

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash -s -- \
  --hostname bastion.example.com \
  --admin-email admin@example.com
```

| Option | Meaning |
|---|---|
| `--hostname <fqdn>` | Admin hostname (GUI + self-signed certificate). Asked interactively if omitted; without a terminal `hostname -f` is used. |
| `--admin-email <email>` | Email of the first superadmin. Asked interactively if omitted. |
| `--admin-password <pass>` | Optional password. If omitted, a password is generated and printed to the journal. |

The installer moves the CrowdSec LAPI to `127.0.0.1:8081` and verifies that port `8080` is free for Bastion. The initial admin is written to a one-time `/etc/bastion/initial-admin` file and logged by Bastion on first start.

## Manual install

1. Download the latest release tarball for your architecture (`linux_amd64` or `linux_arm64`).
2. Extract it and run:

```sh
sudo ./install.sh
```

The installer sets up PostgreSQL, the `bastion` service user, `/etc/bastion/config.yaml`, the systemd unit, CrowdSec and the GeoIP update cron job.

## Create sites from the console

The `bastion_add_site` helper creates proxied sites from the server console (on installed systems at `/usr/local/bin/bastion_add_site`, in the source tree as `./bastion_add_site`). It reads `/etc/bastion/config.yaml` (override with `BASTION_CONFIG` or `--config`) and writes directly to the Bastion database.

```sh
bastion_add_site \
  --domain "example.com" \
  --alias-domains "www.example.com,foo.example.com" \
  --template "Default" \
  --tenant "Default"
```

For bulk imports, pass a semicolon-separated CSV file with a header row (`alias-domains` is optional and uses comma-separated FQDNs):

```csv
domain;alias-domains;template;tenant
example.com;www.example.com,foo.example.com;Default;Default
example.org;;Default;Default
```

```sh
bastion_add_site --csv sites.csv --dry-run   # validate only
bastion_add_site --csv sites.csv             # all-or-nothing transaction
```

Notes:

- Domains are normalized to lowercase; duplicates within the input and conflicts with existing site domains/aliases are rejected.
- New sites inherit their settings from the selected template. No TLS certificate is issued automatically; configure the certificate in the GUI afterwards.
- CSV imports roll back completely if any row fails. Creation is recorded in the audit log with `user_email=cli`.

## Upgrade

Re-run the installer. It replaces the binary and keeps `/etc/bastion`, `/var/lib/bastion` and the existing database:

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

## Access

- GUI: `https://<server-ip>/` (accept the self-signed certificate first)
- API: `http://<server-ip>:8080/api/v1`
- Initial admin: `admin@bastion.local` — password printed once in `journalctl -u bastion`

Change the admin password after the first login.

## Two-factor authentication (optional)

Every user can enable TOTP under **Settings → Zwei-Faktor-Authentifizierung (MFA)**. Scan the QR code with any standard authenticator app and confirm with the generated 6-digit code. The secret is stored encrypted (AES-256-GCM) and login then requires password **and** code.

There are no recovery codes yet. If the authenticator device is lost, an administrator must reset MFA directly in the database:

```sql
UPDATE users SET mfa_enabled = false, mfa_secret = '' WHERE email = '<user-email>';
```

## Response cache

Bastion caches anonymous `GET` responses in memory. Requests with an `Authorization` header or `Cache-Control: no-cache` bypass the cache entirely. Freshness is taken from the backend:

- `Cache-Control: s-maxage=N` (preferred) or `max-age=N`
- `Expires`
- `Age` is subtracted from the freshness lifetime
- `ETag` / `Last-Modified` answer conditional requests with `304`

Responses with `Cache-Control: no-store`, `no-cache` or `private`, a `Set-Cookie` header, or a `Vary` header other than `Accept-Encoding` are never stored. The per-site TTL is only a fallback when the backend sends no freshness information. Cache entries live in memory and are cleared on restart.

## Configuration

`/etc/bastion/config.yaml` — database, JWT secret, CrowdSec LAPI, GeoIP path, logging and cache defaults.

The GUI can issue a Let's Encrypt certificate for the admin domain itself (Settings → GUI certificate).

## Update check

The dashboard and footer show the installed version and whether a newer GitHub release is available. The check is cached for 24 hours and uses the public GitHub API.

## Build from source

Requirements: Go 1.26+, Node 22+, PostgreSQL.

```sh
cd web && npm ci && npm run build && cd ..
rm -rf internal/web/dist && cp -r web/dist internal/web/dist
go build -ldflags "-X github.com/inboxes-cig/bastion/internal/version.Version=$(cat VERSION)" -o bastion ./cmd/bastion
```

## Architecture

- Backend: Go 1.26 (Gin, GORM, PostgreSQL)
- Frontend: React + Vite + Tailwind (embedded in the binary)
- Proxy: net/http ReverseProxy with TLS SNI and HTTP/3 (quic-go)
- Certificates: certmagic (Let's Encrypt) + manual upload
- GeoIP: DB-IP Lite (MMDB)
- Security: CrowdSec bouncer, IP lists, per-site Basic Auth, TOTP MFA, rate limiting

## License

MIT — see [LICENSE](LICENSE).
