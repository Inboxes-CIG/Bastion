# Konfiguration & Betrieb

![Einstellungen: Konto, Sprache und MFA.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/16-settings-general.png)

*Einstellungen: Konto, Sprache und MFA.*


## config.yaml

Pfad: `/etc/bastion/config.yaml` (root:`bastion`, 0640)

```yaml
server:
  http_addr: ":80"
  https_addr: ":443"
  api_addr: "127.0.0.1:8080"  # API-Bind; Standard ist Loopback-only (leer = 127.0.0.1:8080)
  api_internal_addr: ""      # nur Master: zweiter API-Listener für Worker, z. B. "10.0.0.10:8080"
  master_api: ""             # nur Worker: interne Master-API für aggregierte Logs
  admin_hosts: []            # z. B. ["bastion.example.com"]; leer = localhost (IPs sind immer Admin-Hosts)
  cors_origins: []           # CORS nur für diese Origins zulassen (Standard: keine)
  http3: true
  trusted_proxies: []        # IPs/CIDRs vertrauenswürdiger L7-Proxies; Loopback ist immer vertraut
  worker_name: ""           # leer = Hostname; Anzeigename in Worker-Liste und Logs
  master: true               # false auf Workern: kein Backup-Cron (LE läuft auf jedem Worker)

database:
  url: "postgres://waf:PASSWORT@localhost:5432/waf?sslmode=disable"

auth:
  jwt_secret: "…"            # signiert Access-/Refresh-Tokens
  session_secret: "…"        # verschlüsselt MFA-Secrets (AES-256-GCM)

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
  aggregate_dir: "/var/lib/bastion/logs/aggregated"  # nur Master; existiert der Ordner, wird er zum Schreiben/Lesen genutzt
  max_memory: 10000
  retention_days: 30

cache:
  enabled: true
  ttl_seconds: 60            # Fallback, wenn das Backend keine Frische sendet
  max_entries: 500
  max_object_kb: 256
  max_total_mb: 64

security:
  upstream:
    allow_private: false      # private/Loopback-Upstreams global erlauben (unsicher)
    allowed_hosts: []         # optional/global; bevorzugt pro Tenant pflegen (GUI → Tenants → Upstream-Allowliste)
  auto_ban_404:
    enabled: true
    threshold: 50
    window_seconds: 600
    first_ban: 10m            # Stufe 1
    second_ban: 24h           # Stufe 2, danach dauerhaft
```

### Hinweise

- **`server.api_addr`** bindet die API standardmäßig an `127.0.0.1:8080` – von außen nicht erreichbar. Die GUI nutzt `/api/` über den Admin-Host auf 443.
- **`server.api_internal_addr`** (nur Master) öffnet einen zweiten API-Listener für Worker, z. B. `10.0.0.10:8080`. Er nutzt dieselbe Token-/API-Key-Authentifizierung und sollte per Firewall auf die Worker-IPs beschränkt werden.
- **`server.master_api`** (nur Worker) ist die Basis-URL dieses internen Listeners, z. B. `http://10.0.0.10:8080`. Der Worker leitet `/logs`, `/logs/files`, `/logs/workers` und `/logs/stream` an den Master weiter und zeigt dessen aggregierte Logs.
- **`server.admin_hosts`**: Ist die Liste leer, gilt `localhost`; **jede IP-Adresse** gilt zusätzlich automatisch als Admin-Host.
- **`server.cors_origins`**: Leere Liste = keine Cross-Origin-Requests erlaubt; die GUI ist same-origin.
- **`server.trusted_proxies`**: Nur wenn der direkte Peer hier (oder Loopback) liegt, werden `X-Forwarded-For`/`X-Real-IP` ausgewertet. Dabei gewinnt der rechteste nicht vertrauenswürdige Hop. Bei Direktbetrieb leer lassen, sonst kann jeder Client seine IP fälschen.
- **`server.master`**: Standard `true`. Auf Workern `false`; dann wird der Backup-Cron nicht ausgeführt. Let's Encrypt läuft auf jedem Worker. GUI und alle übrigen Funktionen bleiben verfügbar.
- **`server.worker_name`**: Anzeigename der Instanz (Standard: Hostname). Erscheint in der Worker-Liste und im Feld `worker` der Access-/Audit-Logs.
- **`logging.aggregate_dir`**: Auf dem Master vorhanden; dort sammelt rsyslog die Access-Logs aller Worker. Fehlt der Ordner (Worker), liest die Instanz ihre lokalen Logs.
- **Globale Einstellungen** (SMTP, Bad Behavior, Backup) liegen in der Tabelle `system_settings`; `/var/lib/bastion/settings.json` wird beim ersten Start einmalig importiert und danach gelöscht.
- **Worker** registrieren sich in `workers` und senden alle 30 s einen Heartbeat; nach 2 Minuten ohne Heartbeat gelten sie als offline. Wiederkehrende Hintergrundjobs (Zertifikat-Benachrichtigungen, Blocklist-Refresh, LE-Erneuerung auf dem Master) werden über `worker_locks` koordiniert.
- **`cache.json`** (`/var/lib/bastion/cache.json`) überschreibt die Cache-Werte aus `config.yaml`, sobald du sie in der GUI änderst.
- **`auth.jwt_secret`** signiert alle Tokens; **`auth.session_secret`** verschlüsselt MFA-Secrets. Eine Änderung von `jwt_secret` meldet alle Benutzer ab; eine Änderung von `session_secret` macht neu angelegte MFA-Secrets unlesbar (ältere, mit `jwt_secret` verschlüsselte Secrets bleiben lesbar).
- **Secrets** werden vom Installer auch in `/etc/bastion/.secrets.env` abgelegt (0600).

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

## Health-Checks

```sh
curl -s http://127.0.0.1:8080/healthz
# {"status":"ok"}

curl -sk https://<admin-host>/healthz
```

## Backup & Restore

Der Installer richtet auf dem **Master** einen Cronjob ein, der alle 10 Minuten
`bastion backup tick` ausführt. Der Job liest Uhrzeit und Aufbewahrung aus der
Datenbank (GUI: **Settings → Backup & Worker**) und legt einmal pro Tag ein
Archiv unter `/var/lib/bastion/backups/` ab:

```
bastion-backup-YYYY-MM-DD-HHMM.tar.gz
```

Inhalt:

1. `db.sql` – vollständiger PostgreSQL-Dump (inkl. Zertifikaten, Benutzern, Sites, Einstellungen, Worker-Status)
2. `/etc/bastion` (Config + Secrets; dort liegen unter `postgresql/` auch Kopien von `postgresql.conf` und `pg_hba.conf`)
3. `/var/lib/bastion/certs` (Legacy-ACME-Dateien; aktive ACME-Objekte liegen in der DB)
4. `/var/lib/bastion/blocklists`
5. `good-actors.yaml` und `cache.json`, falls vorhanden

Nicht enthalten: GeoIP-Datenbank (wird neu geladen) und Access-Logs
(`/var/lib/bastion/logs`).

> Die PostgreSQL-Konfiguration selbst liegt unter `/etc/postgresql/18/main/` und wird nicht automatisch dorthin zurückgeschrieben. Nach einem Restore die Kopien aus `/etc/bastion/postgresql/` nach `/etc/postgresql/18/main/` übernehmen und PostgreSQL neu starten.

```sh
sudo /opt/bastion/bin/bastion backup list
sudo /opt/bastion/bin/bastion backup now
sudo /opt/bastion/bin/bastion backup tick     # wird vom Cronjob aufgerufen
sudo /opt/bastion/bin/bastion backup restore /var/lib/bastion/backups/bastion-backup-2026-12-07-0300.tar.gz --yes
```

`restore` stoppt den Dienst, spielt Datenbank und Dateien zurück und startet ihn
wieder. Es muss als **root** laufen. Auf Workern wird kein Backup erzeugt; die
GUI bietet „Jetzt sichern“ nur auf dem Master an. Ältere Archive werden nach
`keep_days` (Standard 14, GUI) gelöscht.

### Manuell (Fallback)

```sh
sudo -u postgres pg_dump -Fc waf > /root/bastion-db-$(date +%F).dump
sudo tar -czf /root/bastion-files-$(date +%F).tar.gz /etc/bastion /var/lib/bastion/certs
```

## Mehrere Worker

- Einzelinstanz ist der Normalfall; weitere Worker sind optional.
- Jede Instanz darf zunächst alles. Die Datenbank entscheidet über `worker_locks`, wer wiederkehrende Jobs ausführt.
- Zertifikate (auch manuelle und selbstsignierte) liegen vollständig in PostgreSQL und werden von jedem Worker alle 60 Sekunden neu geladen. Auf einem beliebigen Worker ausgestellte Zertifikate stehen damit nach spätestens einer Minute auf allen Workern bereit.
- Let's Encrypt: Jeder Worker kann ausstellen und erneuern. ACME-Konto, HTTP-01-Challenge-Tokens und Locks liegen in der DB (`acme_objects`, `acme_locks`); die verteilte Challenge kann von jedem Worker beantwortet werden. Ein gemeinsames Dateisystem ist nicht nötig.
- Access-Logs: Der Master schreibt seine eigenen Requests direkt nach `logs/aggregated`; Worker leiten ihre lokalen JSONL-Zeilen per rsyslog an **5140/tcp** des Masters. Historie, Statistik, Log-Tabelle und Live-Konsole auf dem Master enthalten alle Worker (Feld `worker`, kurze Verzögerung durch rsyslog/Datei-Tail). Ein Worker sieht lokal nur seine eigenen Logs.
- Einstellungsänderungen werden von allen Workern alle 30 Sekunden aus der Datenbank nachgeladen.
- Worker-Liste: **Settings → Backup & Worker** (online/offline, letzter Heartbeat).
- `server.master: false` auf Workern; `server.worker_name` setzt den Anzeigenamen.
- Alle Worker brauchen dieselben `auth.jwt_secret` und `auth.session_secret`.

## Upgrade

```sh
sudo bastion_update
```

oder weiterhin der Installer:

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

oder manuell das neue Binary nach `/opt/bastion/bin/bastion` kopieren und `systemctl restart bastion`.

> Für 1.3.1 den Installer einmal ausführen, damit rsyslog-Aggregation und der tägliche Backup-Cronjob eingerichtet werden. Die bestehende `config.yaml` bleibt erhalten.

Die Datenbank wird beim Start automatisch migriert (`AutoMigrate`).

## Troubleshooting

| Symptom | Ursache / Lösung |
|---|---|
| `502` mit `unknown_site` | `Host` passt zu keiner Site/Domain |
| Keine Antwort / `444` im Log trotz richtiger URL | Site deaktiviert, IP-Deny, CrowdSec, GeoIP oder Auto-Ban (stiller Block) |
| `429` | Rate Limit oder Basic-Auth-Lockout (`Retry-After` beachten) |
| `401` | Basic Auth aktiv, aber keine/ungültige Zugangsdaten |
| Login `429` in der GUI | Lockout nach 3 Fehlversuchen (IP **und** E-Mail, 10 Minuten); warten oder Client-IP wechseln |
| GUI meldet `password_change_required` | Konto muss zuerst sein Passwort ändern (Pflichtdialog nach dem Login) |
| Site-Anlegen schlägt fehl: `upstream: …private…` | Upstream-Ziel ist privat/Loopback; Host/CIDR in `security.upstream.allowed_hosts` oder Tenant-`allowed_upstream_hosts` eintragen |
| `502` mit `block_reason=ssrf` | Upstream löst nachträglich auf eine private IP auf oder steht nicht mehr auf der Allowlist |
| Fehlerkarte nur im Seitenbereich | Einzelne GUI-Seiten haben eine eigene Fehlergrenze: „Erneut versuchen" oder einfach andere Seite wählen – das Problem muss keinen Reload bedeuten |
| Zertifikat falsch | Domain nicht im SAN; neu ausstellen |
| GUI nicht erreichbar | Firewall 443, Admin-Host/IP, Dienststatus |
| GeoIP wirkt nicht | MMDB fehlt/nicht geladen; `journalctl -u bastion | grep -i geoip` |
| CrowdSec „disconnected" | LAPI/Key prüfen: `cscli bouncers list`, `journalctl -u crowdsec` |
| Cache greift nicht | Backend sendet `no-store`/`private`/`Set-Cookie`/`Vary`; TTL/Enabled prüfen |
| Auto-Ban zu aggressiv | `security.auto_ban_404.threshold` erhöhen oder `enabled: false` |
| `Text file busy` beim Upgrade | Dienst vor dem Kopieren stoppen |
| Admin ausgesperrt | GUI über IP/localhost; Admin-Hosts sind von Filtern ausgenommen |

## Sicherheit

- API bindet standardmäßig an `127.0.0.1:8080` – nicht öffentlich; GUI läuft über den Admin-Host auf 443
- GUI nur über HTTPS und idealerweise eine eigene Admin-Domain (`admin_hosts`); Admin-HTTP antwortet immer mit `301`
- **Client-IP:** Forwarding-Header werden nur von Loopback bzw. `server.trusted_proxies` akzeptiert; direkte Clients werden immer mit ihrer Peer-IP ausgewertet. Das gilt auch für API-Key-IP-Regeln und den Admin-Schutz.
- MFA für alle GUI-Benutzer aktivieren; Deaktivierung erfordert Passwort
- Login-Lockout (3 Versuche/10 min pro IP+E-Mail), Refresh-Rotation mit Diebstahl-Erkennung, Reauth für sensible Benutzeränderungen
- GUI-Zugriffsschutz (eigene IP-Listen + GeoIP) unter Settings → GUI-Security; Loopback bleibt immer erlaubt
- API-Zugriff per Keys unter Settings → API; die IP-Allowlist ist ab Werk leer = **nur Loopback**, weitere IPs/CIDRs bei Bedarf eintragen
- Upstreams SSRF-geprüft: private Ziele nur über die Tenant-Allowlist (GUI → Tenants → Upstream-Allowliste) bzw. optional `security.upstream.allowed_hosts`; die Prüfung läuft bei jedem Request live erneut (DNS-Recheck, gecacht) und liest die Tenant-Liste alle 60 s neu – auch ein manipulierter DB-Eintrag oder DNS-Rebinding kommt nicht durch
- Unbekannte SNI-Namen erhalten bewusst ein selbstsigniertes Default-Zertifikat (Admin-GUI auf IP/Eigabe bleibt so erreichbar)
- Regelmäßige Backups von DB, Config und Zertifikaten
- `jwt_secret`, `session_secret` und DB-Passwort geheim halten
- Firewall: nur 80/443 (TCP) und 443/UDP (HTTP/3)
- Bei Betrieb hinter einem CDN/Proxy: `X-Forwarded-For` nur von vertrauenswürdigen Quellen akzeptieren (Bastion vertraut dem Header)

- **Bad Behavior:** Unter **Settings → Bad Behavior** lassen sich zählende 4xx-Statuscodes, Schwelle, Zeitfenster und Sperrdauern live einstellen. 429, 444 und 5xx zählen nie; globale und Site-IP-Allowlists sind ausgenommen. Basic-Auth-401 zählt mit.

## Weitere Einschränkungen

- Access-Token (15 min) laufen aus, sind aber bis dahin nicht einzeln widerrufbar; Refresh-Token werden rotiert und serverseitig gesperrt.
- Cache ist nicht persistent über Neustarts.
- Keine automatische Cache-Invalidierung beim Löschen/Ändern einer Site (Locations leeren den Cache).
- MFA hat keine Recovery-Codes.

Weiter: [API-Referenz](https://github.com/Inboxes-CIG/Bastion/wiki/DE-API)
