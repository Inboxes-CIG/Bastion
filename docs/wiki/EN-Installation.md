# Installation & upgrade

![The first login after installation.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/01-login.png)

*The first login after installation.*


## Requirements

- Linux amd64 or arm64 (tested on Debian/Ubuntu)
- Root access
- Publicly reachable ports **80** and **443**
- DNS A/AAAA records for the domains you want to proxy
- PostgreSQL is installed by the installer if missing
- For Let's Encrypt: public domain, port 80 reachable (HTTP-01)

## Quick install

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

`get.sh` detects the architecture, downloads the latest release tarball and runs `install.sh`.

### Installer options

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash -s -- \
  --hostname bastion.example.com \
  --admin-email admin@example.com
```

| Option | Meaning |
|---|---|
| `--hostname <fqdn>` | Admin hostname (GUI + self-signed certificate). Asked interactively if omitted; without a terminal `hostname -f` is used. |
| `--admin-email <email>` | Email of the first superadmin. Asked interactively if omitted; defaults to `admin@<hostname>` or `admin@bastion.local`. |
| `--admin-password <pass>` | Optional password. If omitted, a password is generated and printed to the journal. A password supplied this way/manually is **never** logged. |
| `--worker` | Install this instance as a worker: no local PostgreSQL, shared master database. |
| `--db-url <url>` | PostgreSQL URL of the master (worker mode), e.g. `postgres://waf:PASSWORD@10.0.0.10:5432/waf?sslmode=disable`. |
| `--master <host>` | Master host for access-log forwarding (rsyslog, TCP 5140). Derived from `--db-url` when omitted. |
| `--jwt-secret <secret>` | Shared master `JWT_SECRET` (worker mode). |
| `--session-secret <secret>` | Shared master `SESSION_SECRET` (worker mode). |
| `--secrets-file <path>` | Read `JWT_SECRET`/`SESSION_SECRET` from this file (e.g. a copied `/etc/bastion/.secrets.env`). |

The options can also be set via `BASTION_HOSTNAME`, `BASTION_ADMIN_EMAIL` and `BASTION_ADMIN_PASSWORD`.

### Worker installation (multiple instances, one database)

A worker uses the master's PostgreSQL database and secrets. **No** local PostgreSQL is installed on the worker. Requirements:

- The master accepts PostgreSQL connections from the worker network (`listen_addresses`, `pg_hba.conf`, firewall **5432/tcp**).
- The master accepts access logs on **5140/tcp** (restrict to the worker network).
- Optional for aggregated logs in the worker GUI: the master exposes the internal API on **8080/tcp** (`server.api_internal_addr`, worker network only).
- `JWT_SECRET` and `SESSION_SECRET` must match the master, otherwise logins only work on one instance. Copy `/etc/bastion/.secrets.env` from the master and pass it with `--secrets-file`.

```sh
sudo ./install.sh --worker \
  --hostname worker1.example.com \
  --db-url 'postgres://waf:PASSWORD@10.0.0.10:5432/waf?sslmode=disable' \
  --master 10.0.0.10 \
  --secrets-file /root/.secrets.env
```

Without `--db-url`/`--master` the installer asks interactively. The GUI is available on every worker at its own address; all workers read and write the same database. Every worker can issue and renew Let's Encrypt certificates; the ACME account and challenge tokens live in the shared database.

To show the logs collected on the master in the worker GUI, set `server.api_internal_addr` on the master (e.g. `"10.0.0.10:8080"`), allow port 8080 from the worker IPs only, and set `server.master_api: "http://10.0.0.10:8080"` on the worker.

### Converting an existing instance to a worker

If a `config.yaml` already exists, the installer keeps it. To convert a former master:

1. Back up the local database, configuration, secrets and certificates.
2. In `/etc/bastion/config.yaml`, point `database.url` to the master database (bracket IPv6 literals, e.g. `postgres://waf:PASSWORD@[2001:db8::1]:5432/waf?sslmode=require`) and copy `auth.jwt_secret`/`auth.session_secret` from the master.
3. Add `server.master: false` and `server.worker_name`.
4. Move the old aggregate directory (`/var/lib/bastion/logs/aggregated`) and old local access logs out of the `imfile` path so history is not forwarded again.
5. Run the installer with `--worker`, `--db-url`, `--master` and `--secrets-file`.
6. Disable local PostgreSQL (`systemctl disable --now postgresql`) and remove the `postgresql.service` dependency from the systemd unit (the current installer does this in worker mode).
7. On the master, allow **5432/tcp** and **5140/tcp** only from the worker IP. For aggregated logs also allow **8080/tcp** (`server.api_internal_addr`) from the worker IP only.


## Manual install

1. Download the release tarball for your architecture (`bastion_linux_amd64.tar.gz` or `bastion_linux_arm64.tar.gz`).
2. Extract and install:

```sh
tar -xzf bastion_linux_amd64.tar.gz -C /tmp/bastion-install
cd /tmp/bastion-install
sudo ./install.sh
```

## What the installer does

- Installs PostgreSQL (apt) and creates role/database `waf` (internal name, kept for compatibility)
- Creates the `bastion` system user and `/opt/bastion`, `/etc/bastion`, `/var/lib/bastion`
- Generates `/etc/bastion/config.yaml` and `/etc/bastion/.secrets.env` (first run only)
- Installs and enables `bastion.service`
- Installs the console helpers `/usr/local/bin/bastion_add_site` and `/usr/local/bin/bastion_update` (when present in the release package) and `/opt/bastion/VERSION`
- Moves the CrowdSec LAPI to `127.0.0.1:8081`, restarts CrowdSec and verifies that port **8080** is free for Bastion
- Creates the `bastion-bouncer`
- Installs `cron`, `/usr/local/bin/bastion-geoip-update.sh` and a monthly cron job (`0 3 1 * *`); the job is also created on systems without an existing crontab
- Asks for **all inputs up front** (hostname, admin email, password – before any packages are installed) and creates the superadmin on first start
- Removes `/etc/bastion/initial-admin` after the first start so no plaintext password is left behind
- Makes `/etc/crowdsec/config.yaml` and `local_api_credentials.yaml` readable by the `bastion` service user (`640 root:bastion`) so alerts and ban management work
- Configures rsyslog: the master receives access logs on **5140/tcp** and writes them to `/var/lib/bastion/logs/aggregated/`; workers forward their local logs there (an AppArmor rule for rsyslog is added)
- Creates `/var/lib/bastion/backups` and `/etc/cron.d/bastion-backup` on the master (every 10 minutes `bastion backup tick`; time and retention come from the GUI)
- Worker mode: no local PostgreSQL and no backup cron; database URL and secrets are requested
- Stops a running Bastion service briefly before replacing the binary and starts it again afterwards
- Prints a **summary** at the end (admin, URLs, service status, paths)
- On an existing installation (`/etc/bastion/config.yaml` present) it asks **no questions**; configuration and admin stay unchanged

## First login

The initial password is written **once** to the journal:

```sh
journalctl -u bastion | grep -A4 'INITIAL SUPERADMIN'
```

- Email: the address provided to the installer (default: `admin@<hostname>` or `admin@bastion.local`)
- GUI: `https://<hostname>/` or `https://<server-ip>/` (accept the self-signed certificate)
- The password is generated on first start and printed to the journal if none was supplied
- The first login shows a **mandatory dialog** that forces a password change (`must_change_password`)
- If the password is entered **manually** (prompt or `--admin-password`), it is asked **twice** and is **never written to the journal**. Only auto-generated passwords are logged once (`journalctl -u bastion | grep -A4 INITIAL`)
- The installer asks for hostname, admin email and password up front, **before** packages are installed, and prints a summary at the end; without a terminal (or with `--hostname`/`--admin-*`) defaults are used. `curl … | sudo bash` works interactively (no nested sudo, no hanging prompts)
- Private/internal upstreams: the upstream allowlist is empty by default – add entries per tenant under **Tenants → upstream allowlist** (e.g. `10.0.0.0/8`)

## Upgrade

The installer is idempotent: it replaces the binary and keeps configuration, data and the database. A running service is stopped briefly during the replacement and started again automatically.

> From 1.3.1 on, run the installer once so rsyslog aggregation and the daily backup cron job are set up. Existing configurations are kept; the new fields (`server.master`, `server.worker_name`, `logging.aggregate_dir`) use their defaults.

```sh
sudo bastion_update
```

`bastion_update` downloads the latest GitHub release for the host architecture (`amd64`/`arm64`), backs up the current binary as `/opt/bastion/bin/bastion.<old-version>`, replaces the binary and CLI helpers, restarts `bastion` and checks `/healthz`. If the health check fails, the previous binary is restored automatically.

```sh
sudo bastion_update --check          # check only
sudo bastion_update --version 1.4.16 # install a specific version
sudo bastion_update --force          # reinstall even if the binary is identical
```

Alternatively, the installer still works:

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

Or manually:

```sh
sudo cp bastion /opt/bastion/bin/bastion
sudo chown bastion:bastion /opt/bastion/bin/bastion
sudo systemctl restart bastion
```

> The version is injected at release build time via `-ldflags`. A binary built without `-X .../version.Version=...` reports `dev`. `/opt/bastion/bin/bastion --version` prints the version.

## Uninstall

```sh
sudo systemctl disable --now bastion
sudo rm -f /etc/systemd/system/bastion.service
sudo systemctl daemon-reload
sudo rm -rf /opt/bastion /etc/bastion /var/lib/bastion
sudo userdel bastion 2>/dev/null || true
```

The database remains. To remove everything:

```sh
sudo -u postgres dropdb waf
sudo -u postgres dropuser waf
```

Remove CrowdSec whitelist units and the GeoIP cron job as needed:

```sh
sudo systemctl disable --now crowdsec-bastion-whitelist.path
sudo rm -f /etc/systemd/system/crowdsec-bastion-whitelist.* /usr/local/bin/bastion-geoip-update.sh
sudo rm -f /etc/crowdsec/parsers/s02-enrich/bastion-good-actors.yaml
```

## Firewall

| Port | Access |
|---|---|
| 80/tcp | public (ACME + redirect) |
| 443/tcp, 443/udp | public (HTTPS + HTTP/3) |
| 8080/tcp | **internal only** (API, HTTP) |
| 8080/tcp (internal) | optional internal API listener for workers (`server.api_internal_addr`); worker network only |
| 8081/tcp | localhost only (CrowdSec LAPI) |
| 5140/tcp | worker network only (rsyslog aggregation on the master) |
| 5432/tcp | worker network only (PostgreSQL on the master when workers are used) |

Example with ufw:

```sh
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp
sudo ufw deny 8080/tcp
```

Next: [First steps](https://github.com/Inboxes-CIG/Bastion/wiki/EN-First-Steps)
