# Configuration & operations

![Settings: account, language and MFA.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/16-settings-general.png)

*Settings: account, language and MFA.*


## config.yaml

Path: `/etc/bastion/config.yaml` (root:`bastion`, 0640)

```yaml
server:
  http_addr: ":80"
  https_addr: ":443"
  api_addr: "127.0.0.1:8080"  # API bind; default is loopback-only (empty = 127.0.0.1:8080)
  api_internal_addr: ""      # master only: second API listener for workers, e.g. "10.0.0.10:8080"
  master_api: ""             # worker only: internal master API for aggregated logs
  admin_hosts: []            # e.g. ["bastion.example.com"]; empty = localhost (IPs are always admin hosts)
  cors_origins: []           # allow CORS only for these origins (default: none)
  http3: true
  trusted_proxies: []        # IPs/CIDRs of trusted L7 proxies; loopback is always trusted
  worker_name: ""           # empty = hostname; display name in the worker list and logs
  master: true               # false on workers: no backup cron (LE runs on every worker)

database:
  url: "postgres://waf:PASSWORD@localhost:5432/waf?sslmode=disable"

auth:
  jwt_secret: "…"            # signs access/refresh tokens
  session_secret: "…"        # encrypts MFA secrets (AES-256-GCM)

certs:
  storage_dir: "/var/lib/bastion/certs"

geoip:
  db_path: "/var/lib/bastion/geoip/dbip-country-lite.mmdb"

crowdsec:
  enabled: true
  lapi_url: "http://127.0.0.1:8081"
  api_key: "…"
  refresh_seconds: 30

logging:
  dir: "/var/lib/bastion/logs"
  aggregate_dir: "/var/lib/bastion/logs/aggregated"  # master only; when present it is used for writes/reads
  max_memory: 10000
  retention_days: 30

cache:
  enabled: true
  ttl_seconds: 60            # fallback when the backend sends no freshness
  max_entries: 500
  max_object_kb: 256
  max_total_mb: 64

security:
  upstream:
    allow_private: false      # allow private/loopback upstreams globally (unsafe)
    allowed_hosts: []         # optional/global; prefer per-tenant management (GUI → Tenants → upstream allowlist)
  auto_ban_404:
    enabled: true
    threshold: 50
    window_seconds: 600
    first_ban: 10m            # stage 1
    second_ban: 24h           # stage 2, permanent afterwards
```

### Notes

- **`server.api_addr`** binds the API to `127.0.0.1:8080` by default – unreachable from outside. The GUI uses `/api/` through the admin host on 443.
- **`server.api_internal_addr`** (master only) opens a second API listener for workers, e.g. `10.0.0.10:8080`. It uses the same token/API-key authentication and should be restricted to the worker IPs by the firewall.
- **`server.master_api`** (worker only) is the base URL of that internal listener, e.g. `http://10.0.0.10:8080`. The worker proxies `/logs`, `/logs/files`, `/logs/workers` and `/logs/stream` to the master and shows its aggregated logs.
- **`server.admin_hosts`**: if empty, `localhost` applies; **every IP address** is also an admin host automatically.
- **`server.cors_origins`**: an empty list allows no cross-origin requests; the GUI is same-origin.
- **`server.trusted_proxies`**: only when the direct peer is listed here (or is loopback) are `X-Forwarded-For`/`X-Real-IP` evaluated; the right-most untrusted hop wins. Leave empty for direct deployments, otherwise any client can spoof its IP.
- **`server.master`**: defaults to `true`. Set `false` on workers; the backup cron is skipped there. Let's Encrypt runs on every worker. The GUI and all other features remain available.
- **`server.worker_name`**: display name of the instance (default: hostname). Shown in the worker list and in the `worker` field of access/audit logs.
- **`logging.aggregate_dir`**: present on the master; rsyslog collects every worker's access logs there. When the directory is absent (worker), the instance reads its local logs.
- **Global settings** (SMTP, bad behavior, backup) live in the `system_settings` table; `/var/lib/bastion/settings.json` is imported once on first start and then removed.
- **Workers** register in `workers` and send a heartbeat every 30 s; after 2 minutes without a heartbeat they are offline. Recurring background jobs (certificate notifications, blocklist refresh, LE renewal on the master) are coordinated through `worker_locks`.
- **`cache.json`** (`/var/lib/bastion/cache.json`) overrides the cache values from `config.yaml` once you change them in the GUI.
- **`auth.jwt_secret`** signs all tokens; **`auth.session_secret`** encrypts MFA secrets. Changing `jwt_secret` logs everyone out; changing `session_secret` makes newly created MFA secrets unreadable (older secrets encrypted with `jwt_secret` remain readable).
- **Secrets** are also stored in `/etc/bastion/.secrets.env` (0600) by the installer.

## systemd

```ini
[Service]
User=bastion
Group=bastion
Environment=GIN_MODE=release
ExecStart=/opt/bastion/bin/bastion
Restart=on-failure
RestartSec=5
AmbientCapabilities=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/var/lib/bastion /etc/bastion
```

```sh
systemctl status bastion
systemctl restart bastion
systemctl stop bastion
journalctl -u bastion -f
journalctl -u bastion --since "1 hour ago"
```

## Health checks

```sh
curl -s http://127.0.0.1:8080/healthz
# {"status":"ok"}

curl -sk https://<admin-host>/healthz
```

## Backup & restore

The installer creates a cron job on the **master** that runs
`bastion backup tick` every 10 minutes. It reads the configured time and
retention from the database (GUI: **Settings → Backup & Worker**) and creates
one archive per day under `/var/lib/bastion/backups/`:

```
bastion-backup-YYYY-MM-DD-HHMM.tar.gz
```

Contents:

1. `db.sql` – full PostgreSQL dump (certificates, users, sites, settings, worker state)
2. `/etc/bastion` (config + secrets; copies of `postgresql.conf` and `pg_hba.conf` are kept under `postgresql/`)
3. `/var/lib/bastion/certs` (legacy ACME files; active ACME objects live in the DB)
4. `/var/lib/bastion/blocklists`
5. `good-actors.yaml` and `cache.json` when present

Not included: the GeoIP database (downloaded again) and access logs
(`/var/lib/bastion/logs`).

> PostgreSQL's own configuration lives in `/etc/postgresql/18/main/` and is not written back automatically. After a restore, copy the files from `/etc/bastion/postgresql/` to `/etc/postgresql/18/main/` and restart PostgreSQL.

```sh
sudo /opt/bastion/bin/bastion backup list
sudo /opt/bastion/bin/bastion backup now
sudo /opt/bastion/bin/bastion backup tick     # called by cron
sudo /opt/bastion/bin/bastion backup restore /var/lib/bastion/backups/bastion-backup-2026-12-07-0300.tar.gz --yes
```

`restore` stops the service, restores database and files, and starts it again.
It must run as **root**. No backups are created on workers; the GUI offers
"Back up now" on the master only. Archives older than `keep_days` (default 14,
GUI) are removed.

### Manual (fallback)

```sh
sudo -u postgres pg_dump -Fc waf > /root/bastion-db-$(date +%F).dump
sudo tar -czf /root/bastion-files-$(date +%F).tar.gz /etc/bastion /var/lib/bastion/certs
```

## Multiple workers

- A single instance is the normal case; additional workers are optional.
- Initially every instance may do everything. The database uses `worker_locks` to decide which instance runs recurring jobs.
- Certificates (manual and self-signed too) live entirely in PostgreSQL and every worker reloads them every 60 seconds. A certificate issued on any worker is available on all workers within a minute.
- Let's Encrypt: every worker can issue and renew. The ACME account, HTTP-01 challenge tokens and locks live in the DB (`acme_objects`, `acme_locks`); the distributed challenge can be answered by any worker. No shared filesystem is needed.
- Access logs: the master writes its own requests directly to `logs/aggregated`; workers forward their local JSONL lines via rsyslog to the master's **5140/tcp**. History, statistics, the log table and the live console on the master cover all workers (field `worker`, short delay from rsyslog/file tailing). A worker only sees its own local logs.
- Settings changes are reloaded from the database by every worker every 30 seconds.
- Worker list: **Settings → Backup & Worker** (online/offline, last heartbeat).
- `server.master: false` on workers; `server.worker_name` sets the display name.
- All workers need the same `auth.jwt_secret` and `auth.session_secret`.

## Upgrade

```sh
sudo bastion_update
```

Or use the installer:

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

Or copy the new binary to `/opt/bastion/bin/bastion` and `systemctl restart bastion`.

> From 1.3.1 on, run the installer once so rsyslog aggregation and the daily backup cron job are set up. The existing `config.yaml` is kept.

The database is migrated automatically on startup (`AutoMigrate`).

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `502` with `unknown_site` | `Host` matches no site/domain |
| No response / `444` in the log despite a valid URL | Site disabled, IP deny, CrowdSec, GeoIP or auto-ban (silent block) |
| `429` | Rate limit or Basic Auth lockout (check `Retry-After`) |
| `401` | Basic Auth enabled but missing/invalid credentials |
| GUI login returns `429` | Lockout after 3 failed attempts (IP **and** email, 10 minutes); wait or change client IP |
| GUI shows `password_change_required` | The account must change its password first (mandatory dialog after login) |
| Creating a site fails: `upstream: …private…` | Upstream target is private/loopback; add host/CIDR to `security.upstream.allowed_hosts` or the tenant `allowed_upstream_hosts` |
| `502` with `block_reason=ssrf` | Upstream resolves to a private IP later on or is no longer on the allowlist |
| Error card inside the page area only | Individual GUI pages have their own error boundary: "Try again" or switch pages – no full reload needed |
| Wrong certificate | Domain not in SAN; re-issue |
| GUI unreachable | Firewall 443, admin host/IP, service status |
| GeoIP has no effect | MMDB missing/not loaded; `journalctl -u bastion | grep -i geoip` |
| CrowdSec “disconnected” | Check LAPI/key: `cscli bouncers list`, `journalctl -u crowdsec` |
| Cache does not work | Backend sends `no-store`/`private`/`Set-Cookie`/`Vary`; check TTL/enabled |
| Auto-ban too aggressive | Raise `security.auto_ban_404.threshold` or set `enabled: false` |
| `Text file busy` on upgrade | Stop the service before copying |
| Locked out of the admin UI | Use an IP/localhost; admin hosts are exempt from filters |
| White page after reload | Hard-reload once; the server now serves missing hashed assets as 404 and index.html as no-cache |

## Security

- The API binds to `127.0.0.1:8080` by default – not public; the GUI runs on the admin host over 443
- Serve the GUI only over HTTPS and preferably a dedicated admin domain (`admin_hosts`); admin HTTP always answers `301`
- **Client IP:** forwarding headers are accepted only from loopback or `server.trusted_proxies`; direct clients are always evaluated with their peer IP. This also applies to API-key IP rules and the admin guard.
- Enable MFA for all GUI users; disabling it requires the password
- Login lockout (3 attempts/10 min per IP+email), refresh rotation with theft detection, re-auth for sensitive user changes
- GUI access control (dedicated IP lists + GeoIP) under Settings → GUI-Security; loopback is always allowed
- API access via keys under Settings → API; the IP allowlist starts empty = **loopback only**, add IPs/CIDRs as needed
- Upstreams are SSRF-validated: private targets only via the tenant allowlist (GUI → Tenants → upstream allowlist) or the optional global `security.upstream.allowed_hosts`; the check re-runs live on every request (cached DNS re-resolution) and re-reads the tenant list every 60 s, so tampered DB rows or DNS rebinding cannot slip through
- Unknown SNI names deliberately receive a self-signed default certificate (keeps the admin GUI reachable by IP)
- Back up DB, config and certificates regularly
- Keep `jwt_secret`, `session_secret` and the DB password secret
- Firewall: only 80/443 (TCP) and 443/UDP (HTTP/3)
- Behind a CDN/proxy: only trust `X-Forwarded-For` from trusted sources (Bastion trusts the header)

- **Bad behavior:** Under **Settings → Bad Behavior** you can configure the counted 4xx status codes, threshold, window and ban durations live. 429, 444 and 5xx never count; global and site IP allowlists are exempt. Basic auth 401 counts.

## Other limitations

- Access tokens (15 min) simply expire and cannot be individually revoked until then; refresh tokens are rotated and blacklisted server-side.
- Cache is not persistent across restarts.
- No automatic cache invalidation when deleting/changing a site (locations do clear the cache).
- MFA has no recovery codes.

Next: [API reference](https://github.com/Inboxes-CIG/Bastion/wiki/EN-API)
