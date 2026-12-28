# Installation & Upgrade

![Der erste Login nach der Installation.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/01-login.png)

*Der erste Login nach der Installation.*


## Voraussetzungen

- Linux amd64 oder arm64 (getestet auf Debian/Ubuntu)
- Root-Rechte
- Öffentlich erreichbare Ports **80** und **443**
- DNS-Einträge (A/AAAA) für die Domains, die du proxen willst
- PostgreSQL wird vom Installer installiert, falls nicht vorhanden
- Für Let's Encrypt: öffentliche Domain, Port 80 erreichbar (HTTP-01)

## Schnellinstallation

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

`get.sh` erkennt die Architektur, lädt das neueste Release-Tarball und führt `install.sh` aus.

### Installer-Optionen

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash -s -- \
  --hostname bastion.example.com \
  --admin-email admin@example.com
```

| Option | Bedeutung |
|---|---|
| `--hostname <fqdn>` | Admin-Hostname (GUI + selbstsigniertes Zertifikat). Wird sonst interaktiv abgefragt; ohne Terminal wird `hostname -f` verwendet. |
| `--admin-email <email>` | E-Mail des ersten Superadmins. Wird sonst interaktiv abgefragt; Default ist `admin@<hostname>` bzw. `admin@bastion.local`. |
| `--admin-password <pass>` | Optionales Passwort. Leer/nicht gesetzt → das Passwort wird generiert und im Journal ausgegeben. Ein hier/manuell gesetztes Passwort wird **nicht** geloggt. |
| `--worker` | Installiert diese Instanz als Worker: kein lokales PostgreSQL, gemeinsame Master-Datenbank. |
| `--db-url <url>` | PostgreSQL-URL des Masters (Worker-Modus), z. B. `postgres://waf:PASSWORT@10.0.0.10:5432/waf?sslmode=disable`. |
| `--master <host>` | Master-Host für die Access-Log-Weiterleitung (rsyslog, TCP 5140). Ohne Angabe aus `--db-url` abgeleitet. |
| `--jwt-secret <secret>` | Gemeinsames `JWT_SECRET` des Masters (Worker-Modus). |
| `--session-secret <secret>` | Gemeinsames `SESSION_SECRET` des Masters (Worker-Modus). |
| `--secrets-file <pfad>` | Liest `JWT_SECRET`/`SESSION_SECRET` aus der Datei (z. B. kopiertes `/etc/bastion/.secrets.env`). |

Die Optionen können auch als `BASTION_HOSTNAME`, `BASTION_ADMIN_EMAIL` und `BASTION_ADMIN_PASSWORD` gesetzt werden.

### Worker-Installation (mehrere Instanzen, eine Datenbank)

Ein Worker nutzt die PostgreSQL-Datenbank und die Secrets des Masters. Auf dem Worker wird **kein** lokales PostgreSQL installiert. Voraussetzungen:

- Der Master nimmt PostgreSQL-Verbindungen aus dem Worker-Netz an (`listen_addresses`, `pg_hba.conf`, Firewall **5432/tcp**).
- Der Master nimmt Access-Logs auf **5140/tcp** an (nur Worker-Netz freigeben).
- Optional für aggregierte Logs in der Worker-GUI: Der Master bietet die interne API auf **8080/tcp** an (`server.api_internal_addr`, nur Worker-Netz freigeben).
- `JWT_SECRET` und `SESSION_SECRET` müssen mit dem Master übereinstimmen, sonst gelten Logins nur auf einer Instanz. Kopiere `/etc/bastion/.secrets.env` vom Master und übergib sie mit `--secrets-file`.

```sh
sudo ./install.sh --worker \
  --hostname worker1.example.com \
  --db-url 'postgres://waf:PASSWORT@10.0.0.10:5432/waf?sslmode=disable' \
  --master 10.0.0.10 \
  --secrets-file /root/.secrets.env
```

Ohne `--db-url`/`--master` fragt der Installer interaktiv. Die GUI ist auf jedem Worker unter der jeweiligen Adresse erreichbar; alle Worker lesen und schreiben dieselbe Datenbank. Jeder Worker kann Let's-Encrypt-Zertifikate ausstellen und erneuern; ACME-Konto und Challenge-Tokens liegen in der gemeinsamen Datenbank.

Damit die Worker-GUI die auf dem Master gesammelten Logs anzeigt, auf dem Master `server.api_internal_addr` setzen (z. B. `"10.0.0.10:8080"`), Port 8080 nur für die Worker-IPs freigeben und auf dem Worker `server.master_api: "http://10.0.0.10:8080"` eintragen.

### Bestehende Instanz zum Worker umstellen

Bei einer vorhandenen `config.yaml` behält der Installer die Konfiguration bei. Für die Umstellung eines bisherigen Masters:

1. Lokale DB, Konfiguration, Secrets und Zertifikate sichern.
2. In `/etc/bastion/config.yaml` die `database.url` auf die Master-DB setzen (bei IPv6 in eckigen Klammern, z. B. `postgres://waf:PASSWORT@[2001:db8::1]:5432/waf?sslmode=require`) und `auth.jwt_secret`/`auth.session_secret` vom Master übernehmen.
3. `server.master: false` und `server.worker_name` ergänzen.
4. Den bisherigen Aggregat-Ordner (`/var/lib/bastion/logs/aggregated`) und alte lokale Access-Logs aus dem `imfile`-Pfad verschieben, damit keine Historie erneut an den Master gesendet wird.
5. Den Installer mit `--worker`, `--db-url`, `--master` und `--secrets-file` ausführen.
6. Lokales PostgreSQL deaktivieren (`systemctl disable --now postgresql`) und die `postgresql.service`-Abhängigkeit aus der systemd-Unit entfernen (der aktuelle Installer erledigt das im Worker-Modus).
7. Auf dem Master Port **5432/tcp** und **5140/tcp** nur für die Worker-IP freigeben; für aggregierte Logs zusätzlich **8080/tcp** (`server.api_internal_addr`) nur für die Worker-IP.


## Manuelle Installation

1. Release-Tarball für deine Architektur herunterladen (`bastion_linux_amd64.tar.gz` oder `bastion_linux_arm64.tar.gz`).
2. Entpacken und installieren:

```sh
tar -xzf bastion_linux_amd64.tar.gz -C /tmp/bastion-install
cd /tmp/bastion-install
sudo ./install.sh
```

## Was der Installer macht

- Installiert PostgreSQL (apt) und legt Rolle/Datenbank `waf` an (interner Name, bleibt aus Kompatibilitätsgründen bestehen)
- Legt Systembenutzer `bastion` und Verzeichnisse `/opt/bastion`, `/etc/bastion`, `/var/lib/bastion` an
- Erzeugt `/etc/bastion/config.yaml` und `/etc/bastion/.secrets.env` mit Zufalls-Secrets (nur beim ersten Lauf)
- Installiert und aktiviert `bastion.service`
- Installiert die Console-Helfer `/usr/local/bin/bastion_add_site` und `/usr/local/bin/bastion_update` (sofern im Release-Paket enthalten) sowie `/opt/bastion/VERSION`
- Verschiebt die CrowdSec-LAPI auf `127.0.0.1:8081`, startet CrowdSec neu und prüft, dass Port **8080** für Bastion frei ist
- Legt den Bouncer `bastion-bouncer` an
- Installiert `cron` und `/usr/local/bin/bastion-geoip-update.sh` sowie einen monatlichen Cronjob (`0 3 1 * *`); der Job wird auch auf Systemen ohne bestehende Crontab angelegt
- Fragt **alle Eingaben am Anfang** ab (Hostname, Admin-E-Mail, Passwort – bevor Pakete installiert werden) und legt den Superadmin beim ersten Start an
- Entfernt `/etc/bastion/initial-admin` nach dem ersten Start, damit kein Klartext-Passwort liegen bleibt
- Macht `/etc/crowdsec/config.yaml` und `local_api_credentials.yaml` für den Dienstbenutzer `bastion` lesbar (`640 root:bastion`), damit Alerts und Ban-Verwaltung funktionieren
- Konfiguriert rsyslog: Der Master empfängt Access-Logs auf **5140/tcp** und schreibt sie nach `/var/lib/bastion/logs/aggregated/`; Worker leiten ihre lokalen Logs dorthin weiter (AppArmor-Regel für rsyslog wird gesetzt)
- Legt auf dem Master `/var/lib/bastion/backups` und den Cronjob `/etc/cron.d/bastion-backup` an (alle 10 Minuten `bastion backup tick`; Uhrzeit und Aufbewahrung kommen aus der GUI)
- Im Worker-Modus: keine lokale PostgreSQL, kein Backup-Cron; DB-Zugang und Secrets werden abgefragt
- Stoppt einen laufenden Bastion-Dienst kurz vor dem Binary-Austausch und startet ihn anschließend automatisch wieder
- Gibt am Ende eine **Zusammenfassung** aus (Admin, URLs, Dienststatus, Pfade)
- Bei einer bestehenden Installation (`/etc/bastion/config.yaml` vorhanden) werden **keine Fragen** gestellt; Konfiguration und Admin bleiben unverändert

## Erster Login

Das Initialpasswort wird **einmalig** ins Journal geschrieben:

```sh
journalctl -u bastion | grep -A4 'INITIAL SUPERADMIN'
```

- E-Mail: die beim Installer angegebene Adresse (Default: `admin@<hostname>` oder `admin@bastion.local`)
- GUI: `https://<hostname>/` oder `https://<server-ip>/` (selbstsigniertes Zertifikat akzeptieren)
- Das Passwort wird beim ersten Start generiert und im Journal ausgegeben, sofern keines übergeben wurde
- Beim ersten Login erscheint ein **Pflichtdialog**, der die Passwortänderung erzwingt (`must_change_password`)
- Wird das Passwort **händisch** eingegeben (Abfrage oder `--admin-password`), wird es zur Sicherheit **zweimal abgefragt** und **nicht ins Journal geschrieben**. Nur automatisch generierte Passwörter erscheinen einmalig im Journal (`journalctl -u bastion | grep -A4 INITIAL`)
- Der Installer fragt Hostname, Admin-E-Mail und Passwort gesammelt **vor** der Paketinstallation ab und zeigt am Ende eine Zusammenfassung; ohne Terminal (oder bei `--hostname`/`--admin-*`) werden Standardwerte verwendet. `curl … | sudo bash` funktioniert interaktiv (kein doppeltes sudo, keine hängenden Abfragen)
- Private/interne Upstreams: Die Upstream-Allowlist ist ab Werk leer – pro Tenant unter **Tenants → Upstream-Allowliste** eintragen (z. B. `10.0.0.0/8`)

## Upgrade

Der Installer ist idempotent: Er ersetzt das Binary und behält Konfiguration, Daten und Datenbank. Ein laufender Dienst wird während des Austauschs kurz gestoppt und danach automatisch wieder gestartet.

> Ab 1.3.1 den Installer einmal ausführen, damit rsyslog-Aggregation und der tägliche Backup-Cronjob eingerichtet werden. Bestehende Konfigurationen bleiben unverändert; die neuen Felder (`server.master`, `server.worker_name`, `logging.aggregate_dir`) greifen über ihre Standardwerte.

```sh
sudo bastion_update
```

`bastion_update` lädt das neueste GitHub-Release (architekturabhängig `amd64`/`arm64`), legt das aktuelle Binary als `/opt/bastion/bin/bastion.<alte-version>` ab, ersetzt Binary und CLI-Helfer, startet `bastion` neu und prüft `/healthz`. Schlägt der Healthcheck fehl, wird automatisch auf das Backup zurückgerollt.

```sh
sudo bastion_update --check          # nur prüfen
sudo bastion_update --version 1.4.16 # bestimmte Version installieren
sudo bastion_update --force          # auch bei identischem Binary neu installieren
```

Alternativ weiterhin der Installer:

```sh
curl -fsSL https://raw.githubusercontent.com/Inboxes-CIG/Bastion/main/get.sh | sudo bash
```

Oder manuell:

```sh
sudo cp bastion /opt/bastion/bin/bastion
sudo chown bastion:bastion /opt/bastion/bin/bastion
sudo systemctl restart bastion
```

> Die Version wird beim Release-Build per `-ldflags` gesetzt. Ein selbst gebautes Binary ohne `-X .../version.Version=...` meldet `dev`. `/opt/bastion/bin/bastion --version` gibt die Version aus.

## Deinstallation

```sh
sudo systemctl disable --now bastion
sudo rm -f /etc/systemd/system/bastion.service
sudo systemctl daemon-reload
sudo rm -rf /opt/bastion /etc/bastion /var/lib/bastion
sudo userdel bastion 2>/dev/null || true
```

Die Datenbank bleibt erhalten. Zum vollständigen Entfernen:

```sh
sudo -u postgres dropdb waf
sudo -u postgres dropuser waf
```

CrowdSec-Whitelist-Units und GeoIP-Cronjob bei Bedarf zusätzlich entfernen:

```sh
sudo systemctl disable --now crowdsec-bastion-whitelist.path
sudo rm -f /etc/systemd/system/crowdsec-bastion-whitelist.* /usr/local/bin/bastion-geoip-update.sh
sudo rm -f /etc/crowdsec/parsers/s02-enrich/bastion-good-actors.yaml
```

## Firewall

| Port | Zugriff |
|---|---|
| 80/tcp | öffentlich (ACME + Redirect) |
| 443/tcp, 443/udp | öffentlich (HTTPS + HTTP/3) |
| 8080/tcp | bindet standardmäßig an `127.0.0.1` (API) und ist damit **nicht** erreichbar; nur bei gesetztem `server.api_addr: ":8080"` öffentlich |
| 8080/tcp (intern) | optionaler interner API-Listener für Worker (`server.api_internal_addr`); nur für das Worker-Netz freigeben |
| 8081/tcp | nur localhost (CrowdSec LAPI) |
| 5140/tcp | nur Worker-Netz (rsyslog-Aggregation auf dem Master) |
| 5432/tcp | nur Worker-Netz (PostgreSQL auf dem Master, falls Worker genutzt werden) |

Beispiel mit ufw:

```sh
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp
sudo ufw deny 8080/tcp
```

Weiter: [Erste Schritte](https://github.com/Inboxes-CIG/Bastion/wiki/DE-Erste-Schritte)
