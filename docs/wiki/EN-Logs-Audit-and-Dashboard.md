# Logs, audit & dashboard

![Per-site statistics.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/07-statistics.png)

*Per-site statistics.*

![Access logs with filters.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/08-logs.png)

*Access logs with filters.*

![Audit log.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/13-audit.png)

*Audit log.*


## Access logs

Bastion writes two formats:

| File | Format |
|---|---|
| `/var/lib/bastion/logs/access-YYYY-MM-DD.jsonl` | local file of each instance (one JSON object per request) |
| `/var/lib/bastion/logs/aggregated/access-YYYY-MM-DD.jsonl` | master: all workers merged (rsyslog) |
| `/var/lib/bastion/logs/access.log` | combined log format (nginx-style) |

JSONL fields:

```json
{
  "time": "2026-11-24T14:00:00+01:00",
  "client_ip": "203.0.113.10",
  "host": "app.example.com",
  "domain": "app.example.com",
  "site_id": "…",
  "method": "GET",
  "path": "/api/users",
  "status": 200,
  "bytes": 1234,
  "duration_ms": 12,
  "blocked": false,
  "block_reason": "",
  "country": "DE",
  "user_agent": "…",
  "referer": "…",
  "proto": "HTTP/2.0",
  "admin": false,
  "worker": "tft"
}
```

- Rotation: daily
- Retention: `logging.retention_days` (default 30), older files removed on startup
- An in-memory ring buffer (`logging.max_memory`, default 10000) for fast queries
- Admin requests are logged but excluded from site statistics
- Blocked requests are logged with `status: 444`; this is an nginx-style marker for "closed without a response" and is not sent to the client
- Auto-bans carry `block_reason: "auto_ban"`; manual blocks are logged as `blacklist`
- WAF matches are logged as `waf_xss` or `waf_sqli`; in `audit` mode `blocked` stays `false`
- External blocklist matches are logged as `external:<slug>` (e.g. `external:tor-exits`)
- Custom filter matches are logged as `filter:<name>`
- `path` contains the full path **including the query string** (`/search?q=…&page=2`); fragments (`#…`) are never sent to the server and therefore do not appear in the log
- The log view shows a short client label under the IP, derived from the User-Agent (Chrome, Firefox, Safari, Edge, Googlebot, Bingbot, Meta, SEO bots, curl, Python, etc.); unknown agents show the beginning of the User-Agent, with the full agent in the tooltip
- Bastion/GUI requests are hidden by default. Select the **(admin - GUI)** site filter to show them.
- Every instance sets `worker` (`server.worker_name`, default hostname). The log table has a **Worker** column.
- On the master, its own entries are written directly to `logs/aggregated`; workers send their JSONL lines via rsyslog to **5140/tcp**. File view, history and statistics on the master therefore include all workers. A worker without shared storage only sees its local logs.
- On the master a tailer feeds the aggregate file into the live buffer: the live console and the default log view also show requests from all workers (short delay from rsyslog/file tailing). On a worker the live console shows requests from all workers when `server.master_api` is set; without it, only the local requests.
- `logging.aggregate_dir` controls the aggregate path (master only).
- When `server.master_api` is set on a worker, the GUI reads the master's log API: table, file list, worker filter and live console show the aggregated logs. The master's internal listener (`server.api_internal_addr`) uses the same login and belongs behind the firewall (worker IPs only).
- The table is compact: time + worker, host/site, client IP + agent, method + path, status + block reason, and duration at the end.

### Logs

For aggregated per-site analysis (requests, blocks, block reasons, ranges 24h/7d/30d/all) see **Sites → Statistics** in the GUI.

**Logs** with filters and pagination:

- Site/domain
- `blocked=true/false`
- Status code (exact, e.g. 403, 429, 444)
- Block reason (substring, e.g. `crowdsec`, `geoip`, `ratelimit`)
- Search across path, client IP, host
- Daily file selector (for the full history; the live view is the RAM buffer)
- Worker filter (only entries from one worker)
- Site filter **(admin - GUI)** shows the admin/GUI entries that are hidden by default
- Page size 50/100/200/500; first/previous/next/last and total count

The live view auto-refreshes only on page 1; in file mode and on later pages refresh manually with **Refresh**.

API: `GET /api/v1/logs?site=…&blocked=true&status=444&reason=crowdsec&q=…&limit=100&offset=0&file=access-2026-11-24.jsonl&hide_admin=true` – the response stays an array; the total is in the `X-Total-Count` header. Order: newest first.

### Live console

The **Live console** tab is visible to **superadmins only**. It shows access-log lines in combined-log format, similar to `tail -f`:

- the last 200 entries from the in-memory buffer first
- then new requests live
- **Pause/Resume**, **Follow on/off**, **Reconnect**, **Clear**
- maximum 5,000 lines in the browser
- table filters do not apply here; the console shows all logs including GUI/admin

Lines are colored by HTTP status: **2xx green**, **3xx gray**, **4xx amber**, **5xx red**, **444 violet** (intentional silent block).

Pausing keeps the connection open and drops new lines locally. **Reconnect** clears the buffer and restarts the stream so lines are not replayed twice.

Technically: `GET /api/v1/logs/stream` as an NDJSON stream, superadmin token required.

## Audit log

The audit log lives in PostgreSQL (`audit_logs`) and is shown under **Audit** in the GUI. The `worker` column identifies the instance that performed the change.

Recorded:

- All mutating **authenticated** API requests (`POST`, `PUT`, `PATCH`, `DELETE`) on **matched API routes** with action `create`/`update`/`delete`
- Successful (`login`) and failed (`login_failed`) logins
- Automatic 404 bans (`auto_ban`)

Fields: time, user/email, action, resource, resource ID, method, path, status, IP, details.

The **Vorgang** column shows a readable description generated by the backend (currently in German), e.g.:

- `Tenant "Customer A" angelegt`
- `Site "app.example.com" geändert`
- `Location "/api" angelegt`
- `Zertifikat "example.com" ausgestellt`
- `IP-Eintrag "203.0.113.10" angelegt`
- `Cache geleert`
- `MFA aktiviert`
- `auto_ban` entries with details `blocked after repeated 404 responses`

Audit search also matches these details.

Unknown `/api` and `/api/*` paths now return `404 {"error":"not found"}` (no SPA fallback) and are not logged as `create`. Unauthenticated probes do not appear in the audit log.

Not recorded: read-only GET requests (except login), unauthenticated requests and unknown API paths.

## Dashboard

`GET /api/v1/stats` returns:

| Area | Content |
|---|---|
| Counters | Sites, certificates, users, tenants, GeoIP rules, templates |
| `expiring_certs` | Certificates expiring within 30 days |
| `metrics` | Total requests, blocked/allowed, status distribution, block reasons, top sites, blocked countries, uptime, RPS |
| `traffic_24h` | Same aggregates for the last 24 hours (from JSONL files) |
| `system` | CPU, RAM, disk, load, uptime |

- `traffic_24h` is cached for 30 seconds.
- `metrics` is based on the in-memory ring buffer since startup (or since loading recent logs).
- `system` reads `/proc/stat`, `/proc/meminfo` and `statfs`.

## Customizing the dashboard

With **Customize dashboard** you can drag widgets to reorder them, change their width (1/3, 2/3, 100%) and hide them. Hidden widgets can be shown again; **Reset** restores the default layout. The layout is stored in your browser.

## Useful commands

```sh
# Latest requests
tail -f /var/lib/bastion/logs/access-$(date +%F).jsonl | jq .

# Top status codes
jq -r '.status' /var/lib/bastion/logs/access-$(date +%F).jsonl | sort | uniq -c | sort -rn

# Blocked requests
jq -c 'select(.blocked==true)' /var/lib/bastion/logs/access-$(date +%F).jsonl | tail

# Audit (PostgreSQL)
sudo -u postgres psql -d waf -c "SELECT created_at, user_email, action, resource, status, ip FROM audit_logs ORDER BY created_at DESC LIMIT 20;"
```

Next: [Users, tenants & roles](https://github.com/Inboxes-CIG/Bastion/wiki/EN-Users-Tenants-and-Roles)
