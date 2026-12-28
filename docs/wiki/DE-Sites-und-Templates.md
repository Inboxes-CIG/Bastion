# Sites & Templates

![Site-Liste mit Template, Upstream und Status.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/03-sites.png)

*Site-Liste mit Template, Upstream und Status.*

![Templates für wiederverwendbare Site-Einstellungen.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/09-templates.png)

*Templates für wiederverwendbare Site-Einstellungen.*


Eine **Site** verbindet eine oder mehrere Domains mit einem Upstream. **Templates** enthalten wiederverwendbare Standardwerte; jede Site kann einzelne Werte überschreiben oder erben. **Locations** überschreiben die Site-Konfiguration zusätzlich für einen Pfad-Prefix.

## Site-Felder

| Feld | Bedeutung |
|---|---|
| `domain` | Primäre Domain (Host-Matching) |
| `extra_domains` | Weitere Domains/Aliase, gleicher Upstream |
| `notes` | Freie Bemerkung/Notiz zur Site (nur Dokumentation) |
| `upstream_url` | Ziel, z. B. `http://127.0.0.1:3000` |
| `upstream_host` | Optionaler `Host`-Header zum Backend |
| `upstream_auto_scheme` | Optional: Schema des Upstreams automatisch an die eingehende Anfrage anpassen (HTTP → `http://`, HTTPS → `https://`); Host, Port und Pfad bleiben aus `upstream_url`. `null`/inherit = Template-Wert |
| `upstream_sni_from_host` | Bei HTTPS-Upstreams die **aufgerufene Domain** (bzw. den effektiven Host-Header) als TLS-SNI verwenden; wichtig für Backends mit strikter SNI-Prüfung und Sites mit mehreren Domains |
| `upstream_insecure_skip_verify` | TLS-Zertifikat des HTTPS-Upstreams ignorieren (nur für selbstsignierte Backends) |
| `tenant_id` | Mandant |
| `template_id` | Optionales Template |
| `cert_id` | Zugeordnetes Zertifikat |
| `enabled` | Site aktiv/inaktiv (inaktiv → stiller Block, `444` im Log) |
| `auth_enabled` | Per-Site Basic Auth |
| `waf_mode` | Basis-WAF für XSS/SQLi/LFI: `off`, `audit` (nur loggen) oder `block` (stiller Block) |
| `custom_filters` | Eigene User-Agent-/Pfad-Regeln; `null` erbt Template-Regeln, eigene Liste ersetzt sie |
| `cache_enabled` / `cache_ttl` / `cache_max_object_kb` | Response-Cache |
| `rate_limit_rps` / `rate_limit_burst` | Token-Bucket |
| `geoip_enabled` / `geoip_mode` / `geoip_countries` | Länderfilter |
| `http3_enabled` | HTTP/3 per `Alt-Svc` bewerben |
| `http2_enabled` | HTTP/2 (Server-seitig immer verfügbar) |
| `force_https`, `hsts_enabled`, `hsts_max_age` | Siehe Einschränkungen |
| `websocket_enabled` | WebSocket-Upgrades (werden automatisch durchgereicht) |
| `compression_enabled` | Siehe Einschränkungen |
| `max_body_size_mb` | Siehe Einschränkungen |
| `custom_headers` | Siehe Einschränkungen |

## Locations (Pfad-Overrides)

Eine Location gilt für einen Pfad-Prefix und kann fast alles überschreiben, was auch eine Site konfiguriert:

| Feld | Bedeutung |
|---|---|
| `path_prefix` | Pfad, z. B. `/api` oder `/static` |
| `enabled` | Location aktiv/inaktiv |
| `upstream_url` / `upstream_host` | Eigenes Backend für diesen Pfad |
| `upstream_auto_scheme` | Schema (http/https) für diesen Pfad automatisch wie die eingehende Anfrage verwenden |
| `upstream_sni_from_host` | TLS-SNI für diesen Pfad aus der aufgerufenen Domain bilden |
| `upstream_insecure_skip_verify` | TLS-Prüfung zum HTTPS-Upstream deaktivieren |
| `auth_enabled` | Basic Auth für diesen Pfad |
| `waf_mode` | WAF-Modus für diesen Pfad (`off`, `audit`, `block`) |
| `custom_filters` | Eigene Filter für diesen Pfad; `null` erbt Site/Template-Regeln |
| `auth_users_mode` | `inherit` = Site-Benutzer, `own` = eigene Benutzer der Location |
| `ip_rules_mode` | `inherit` = Site-Regeln, `own` = eigene Allow/Deny-Regeln |
| `cache_enabled` / `cache_ttl` / `cache_max_object_kb` | Cache-Override |
| `rate_limit_rps` / `rate_limit_burst` | Rate-Limit-Override |
| `geoip_enabled` / `geoip_mode` / `geoip_countries` | GeoIP-Override |
| `http3_enabled` | HTTP/3-Override |

**Vererbung:** `Location → Site → Template → interner Standard`. Nicht gesetzte Felder (`null` / „inherit") werden von der nächsthöheren Ebene übernommen.

**Pfad-Matching:**

- Der **längste** passende Prefix gewinnt.
- Prefixes matchen ganze Segmente: `/api` matcht `/api` und `/api/v1`, aber **nicht** `/apix`.
- `/` ist ein Catch-all für alle Pfade.
- Es gibt **kein** Wildcard-Matching für Pfade.
- Deaktivierte Locations werden übersprungen; dann gilt die Site-Konfiguration.

**Wichtig:**

- **Eigene oder geerbte Benutzer:** `auth_users_mode=inherit` nutzt die Site-Benutzer, `own` eine eigene Benutzerliste der Location.
- **Eigene oder geerbte IP-Regeln:** `ip_rules_mode=inherit` nutzt die Site-Regeln, `own` eine eigene Allow/Deny-Liste. „Own" **ersetzt** die Site-Regeln, es ist keine Addition.
- Eigene Benutzer/Regeln werden unter **Site → Zugriff** über die Auswahl **Zugriffsebene** (Site oder Location) verwaltet.
- `auth_enabled` bleibt der Schalter, ob für die Location überhaupt ein Login nötig ist.
- Ist `own` gewählt und die Liste leer, gibt es keine gültigen Benutzer bzw. Regeln – Auth lehnt dann alle ab, die nicht über eine Allow-Regel der Location freigeschaltet sind.
- Beim Anlegen/Ändern/Löschen einer Location wird der Cache der Site geleert.
- Locations werden in der GUI unter **Site → Locations** verwaltet.

### Beispiel

| Prefix | Upstream | Auth | Cache |
|---|---|---|---|
| `/` (Site) | `http://127.0.0.1:3000` | aus | aus |
| `/api` | `http://127.0.0.1:8080` | aus | aus |
| `/static` | `http://127.0.0.1:9000` | aus | an, 1 h |
| `/admin` | `http://127.0.0.1:3000` | **an** | aus |

## Vererbung mit Templates

Jedes Feld ist ein Zeiger (`*bool`, `*int`, `*string`):

- **Wert gesetzt** → Site-/Location-Wert gilt.
- **`null` / „inherit"** → Wert aus der nächsthöheren Ebene.
- **Template leer** → interner Standard.

## Host-Matching

Bastion vergleicht den `Host`-Header (ohne Port) case-insensitiv mit `domain` und allen `extra_domains`. Kein Treffer → `502 Bad Gateway` mit `block_reason=unknown_site`.

## Domains in der GUI

- **Alias-Domains** können komma-, leerzeichen- oder zeilengetrennt eingegeben werden (z. B. `www.example.com shop.example.com` oder `www.example.com, shop.example.com`). Beim Verlassen des Feldes und beim Speichern werden Leerzeichen durch Kommas ersetzt; die API normalisiert `extra_domains` ebenfalls (Komma, Semikolon, Leerzeichen, Zeilenumbruch) und entfernt Duplikate.
- Unter **Site → Domains** gibt es ein Freifeld **Webserver-Konfiguration (Snippet)**: eingefügte Apache-, nginx- oder LiteSpeed-Konfigurationen werden nach Domains durchsucht (`ServerName`/`ServerAlias`, `server_name`, `vhDomain`/`vhAliases`); die gefundenen Domains (ohne die Primary Domain und bereits vorhandene Einträge) werden in die Alias-Domains übernommen.
- **Templates kopieren:** In der Template-Liste erstellt das Kopier-Symbol eine vollständige Kopie aller Einstellungen mit dem Namen `<Name> (Kopie)`.

## Sites per Kommandozeile anlegen (`bastion_add_site`)

Auf installierten Systemen liegt der Console-Helfer unter `/usr/local/bin/bastion_add_site` (im Quellbaum `./bastion_add_site`). Er legt Sites direkt über die Datenbank an, ohne GUI-/API-Login, und benötigt `python3` sowie `psql`. Konfiguration und DB-Zugang kommen aus `/etc/bastion/config.yaml` (`BASTION_CONFIG` oder `--config` überschreibbar).

### Einzelne Site

```bash
bastion_add_site \
  --domain "example.com" \
  --alias-domains "www.example.com,foo.example.com" \
  --template "Default" \
  --tenant "Default"
```

| Option | Bedeutung |
|---|---|
| `--domain <FQDN>` | Primäre Domain (Pflicht); wird kleingeschrieben, ein abschließender Punkt entfernt und validiert |
| `--alias-domains <FQDN,FQDN,...>` | Optionale Alias-Domains, komma-getrennt; mehrfach angebbar; Duplikate werden entfernt |
| `--template <NAME>` | Template-Name innerhalb des Tenants (Groß-/Kleinschreibung egal, Pflicht) |
| `--tenant <NAME>` | Tenant-Name oder Slug (Groß-/Kleinschreibung egal, Pflicht) |
| `--csv <DATEI>` | Statt Einzelwerten: Import aus einer Semikolon-getrennten CSV-Datei |
| `--config <DATEI>` | Alternative `config.yaml` (Default: `$BASTION_CONFIG` bzw. `/etc/bastion/config.yaml`) |
| `--dry-run` | Alles validieren und Ausgabe zeigen, ohne in die Datenbank zu schreiben |

### CSV-Import

Die CSV-Datei ist UTF-8 (BOM erlaubt), **semikolon-getrennt** und hat eine Kopfzeile. `alias-domains` ist optional und enthält komma-getrennte FQDNs. Leerzeilen und Zeilen, die mit `#` beginnen, werden ignoriert.

```csv
domain;alias-domains;template;tenant
example.com;www.example.com,foo.example.com;Default;Default
example.org;;Default;Default
```

```bash
bastion_add_site --csv sites.csv --dry-run   # nur prüfen
bastion_add_site --csv sites.csv             # anlegen
```

- Ein CSV-Import läuft in **einer Transaktion** (all-or-nothing): schlägt eine Zeile fehl, wird nichts angelegt.
- Fehlermeldungen nennen Datei und Zeilennummer.
- `--csv` kann nicht mit `--domain`/`--alias-domains`/`--template`/`--tenant` kombiniert werden.

### Verhalten und Prüfungen

- Domains werden normalisiert (Kleinschreibung, abschließender Punkt entfernt) und als FQDN validiert; Wildcards sind nicht erlaubt.
- `--tenant` wird über ID, Slug oder Name aufgelöst, `--template` über ID oder Name innerhalb dieses Tenants.
- Primäre und Alias-Domains werden gegen bestehende Sites (inkl. deren Aliase) sowie untereinander in derselben CSV geprüft; Konflikte brechen mit Hinweis auf die bestehende Site ab.
- Die neue Site ist aktiv (`enabled=true`) und erbt alle Einstellungen vom Template (`template_id`); die übrigen Override-Felder bleiben leer.
- **Kein TLS-Zertifikat:** Die Ausstellung/Zuordnung erfolgt anschließend über die GUI (Site → TLS & Zertifikat bzw. ACME).
- Jede angelegte Site schreibt einen Eintrag ins Audit-Log (`action=create`, `resource=sites`, `user_email=cli`, `method=CLI`, `path=bastion_add_site`).
- Ausgabe pro Site: `created site_id=<uuid> domain=<domain> aliases=<...> template=<...> tenant=<...>`; Exit-Code `0` bei Erfolg, `1` bei Fehlern, `2` bei ungültiger Syntax.

## Upstream

- `upstream_url` muss ein vollständiges `http://`- oder `https://`-Ziel sein.
- Mit `upstream_auto_scheme: true` (Site/Template/Location) wird das Schema der `upstream_url` pro Request durch das der eingehenden Anfrage ersetzt: HTTP → `http://`, HTTPS → `https://`. Host, Port und Pfad bleiben unverändert. Die SSRF-Prüfung läuft auf der effektiven URL; `X-Forwarded-Proto` bleibt das Protokoll des Clients. `null`/inherit = Template- bzw. Site-Wert, Standard `aus`.
- Bastion setzt `X-Forwarded-Proto: https`, `X-Forwarded-Host` und (falls konfiguriert) den `Host`-Header.
- WebSocket-Upgrades werden automatisch unterstützt.
- Der Upstream muss vom Bastion-Host erreichbar sein; `127.0.0.1` bezieht sich auf den Bastion-Server.

### SSRF-Schutz (v1.0.6)

Upstream-Ziele werden beim Speichern **und** beim Request geprüft, um Server-side-Request-Forgery zu verhindern:

- Nur die Schemata `http`/`https`; `file:`, `gopher:` usw. werden abgelehnt.
- Loopback-, Link-Local- (inkl. `169.254.169.254` Cloud-Metadata), CGNAT- (`100.64/10`) und RFC1918-Netze sind standardmäßig blockiert.
- Hostnamen werden beim Speichern aufgelöst; löst ein Name auf eine private Adresse, wird er abgelehnt.
- **Ausnahmen:** die Tenant-Liste `allowed_upstream_hosts` (GUI → Tenants; primäre Pflegestelle), optional `security.upstream.allowed_hosts` (global) oder `security.upstream.allow_private: true`.
- Beim Anlegen/Bearbeiten: `400` mit `upstream: …`; im Betrieb wird bei jedem Request erneut geprüft (Hostname-Auflösung mit kurzem Cache) und bei Verstoß `502` mit `block_reason=ssrf` geliefert.

> **Beispiel:** Ein Backend im Netz `10.0.0.0/8` funktioniert nur, wenn dieses CIDR in `security.upstream.allowed_hosts` (oder in der Tenant-Allowlist) steht.

> **HTTPS-Upstream mit selbstsigniertem Zertifikat:** Setze `upstream_insecure_skip_verify` (Site/Location/Template) auf `true`. Damit wird die Zertifikatsprüfung zum Backend deaktiviert. Nur verwenden, wenn der Upstream vertrauenswürdig und das Zertifikat nicht anders lösbar ist.

> **WAF (XSS/SQLi/LFI):** `waf_mode` prüft Query-String, ausgewählte Header und den Request-Body auf häufige XSS-/SQLi-Muster. Zusätzlich erkennt sie Local-File-Inclusion-Muster (Path Traversal, sensible Dateien, Stream-Wrapper, Null-Byte). `audit` schreibt nur `waf_xss`/`waf_sqli` ins Access-Log, `block` schließt den Request still. Das ist eine **Basisprüfung**, kein vollständiger mod_security/CRS-Ersatz; bei false positives zuerst `audit` verwenden. Die Scan-Größe für Bodies ist global über `security.waf.scan_body_kb` (Default 64) steuerbar.

> **Backend mit strikter SNI-Prüfung:** Wenn der Backend-Server SNI und HTTP-`Host` abgleicht (z. B. Apache `SSLPolicy secure`), setze `upstream_sni_from_host: true`. Bastion verbindet dann weiterhin zur `upstream_url`, verwendet aber die jeweils aufgerufene Domain als TLS-SNI — auch bei mehreren Domains/Aliassen einer Site. Ohne diese Option bleibt der Host aus der Upstream-URL die SNI.

## HTTP/2 und HTTP/3

- **HTTP/2** ist pro Site/Template über `http2_enabled` steuerbar (Default: an). Die Aushandlung erfolgt beim TLS-Handshake per ALPN; Änderungen greifen für **neue** Verbindungen (SNI-Cache max. 10 s). Bei `off` wird HTTP/1.1 ausgehandelt.
- **Ohne Zertifikat für den Host** (exakte Domain oder passende Wildcard im SNI-Cache) werden **weder HTTP/2 noch HTTP/3** angeboten: ALPN handelt nur HTTP/1.1 aus, HTTP/3-Handshakes werden abgelehnt und `Alt-Svc` wird nicht gesendet. Das betrifft z. B. Domain-Gruppen mit „Kein Zertifikat“ im Einzelzertifikat-Modus.
- **HTTP/3** wird beworben, wenn `http3_enabled` (Location/Site/Template) oder global `server.http3` aktiv ist:

```
Alt-Svc: h3=":443"; ma=86400
```

UDP/443 muss in der Firewall offen sein.

## Force HTTPS

Ist **Force HTTPS** für eine Site oder ein Template aktiv (Default), werden HTTP-Anfragen mit `301` auf HTTPS umgeleitet – **aber nur für Hosts, für die ein Zertifikat im SNI-Cache vorhanden ist** (exakte Domain oder passende Wildcard). Domains ohne Zertifikat (z. B. eine Domain-Gruppe mit „Kein Zertifikat“ im Einzelzertifikat-Modus) bleiben per HTTP erreichbar und werden an den Upstream weitergeleitet (`X-Forwarded-Proto: http`). Ist die Option für eine Site explizit deaktiviert, werden alle HTTP-Anfragen an den Upstream weitergeleitet.

Admin-Hosts und IP-Adressen werden **immer** auf HTTPS umgeleitet, unabhängig von der Site-Einstellung.

## HTTP-Methoden

Unter **Site → HTTP** bzw. **Template → HTTP** und in jeder Location lässt sich eine Allowlist setzen:

- **Alle Methoden** (Default)
- **Nur ausgewählte Methoden:** GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS
- **Inherit** (Site/Location): Wert vom Template bzw. von der Site übernehmen

Nicht erlaubte Methoden beantwortet Bastion mit `405 Method Not Allowed` und einem `Allow`-Header. `HEAD` ist automatisch erlaubt, wenn `GET` erlaubt ist. Location-Regeln überschreiben die Site, diese das Template.

## Weiterleitungen

Unter **Site → Weiterleitungen** und in der Location:

- **Prefix** oder **Exakt** als Treffer
- Ziel als relativer Pfad (`/neu`) oder absolute `http(s)`-URL
- Status `301`, `302`, `307`, `308`
- **Pfad beibehalten** hängt den Rest des Pfads an das Ziel
- **Query beibehalten** übernimmt die ursprüngliche Query

Der längste passende Prefix gewinnt. Location-Weiterleitungen ersetzen die der Site. Weiterleitungen werden nach den Sicherheitsprüfungen und vor Auth/Cache/Upstream ausgewertet. Selbst-Schleifen werden beim Speichern abgelehnt.

## Wartungsmodus

Unter **Site → Wartung**:

- Wartungsmodus an/aus
- **Retry-After** in Sekunden (1–86400)
- Eigene HTML-Seite; leer = eingebaute Standardseite
- Platzhalter `{{site}}` und `{{retry_after}}`

Antwort ist `503 Service Unavailable` mit `Retry-After` und `Cache-Control: no-store`. Die globale Allowlist und die Site-IP-Allowlist werden weiterhin durchgelassen. Wartung hat Vorrang vor Redirects, Auth, Cache und Upstream; Blacklist/CrowdSec/WAF bleiben vorgeschaltet.

## Bot-Management

Unter **Site → Bots**, **Template → Bots** und in jeder Location:

- **Aus** (Default)
- **Allowlist:** nur ausgewählte Bots erlauben; alle anderen erkannten Bots werden still mit `444` blockiert
- **Blocklist:** ausgewählte Bots blockieren
- Der Katalog umfasst Suche, KI-Crawler, SEO, Social, Monitoring und Security-Scanner.
- **rDNS-Verifikation:** Googlebot, Bingbot, Applebot und Amazonbot werden per Forward-Confirmed-rDNS geprüft. Mismatch → `bot_spoof` (`444`); DNS-Fehler → fail open.
- **Allowlistete Bots ausnehmen:** allowlistete Bots werden nicht von Rate Limit und Bad Behavior gezählt.
- **Allowlistete Bots von GeoIP ausnehmen:** allowlistete, verifizierte Bots werden vom GeoIP-Filter (Länderliste und GeoIP-Regeln) ausgenommen. Standard: aus.
- Blockierte Bots erscheinen im Access-Log mit `bot_block` bzw. `bot_spoof` und Status `444`.
- **Eigene Bots:** pro Template/Site/Location lassen sich Regeln mit Name, User-Agent-Teilstring und Aktion `allow`/`block` definieren. Sie werden vor dem Katalog ausgewertet.
- Im Template-Editor haben **Bots** und **Filter** eigene Reiter.

## Statistik (Sites → Statistik)

Die Seite **Statistik** (Seitenleiste unter *Sites*) hat die Tabs **Top-IPs & Agents** (zuerst) und **Übersicht**. Die Übersicht zeigt je Site eine Kachel mit:

- Zugriffen, Blocks und Blockrate im gewählten Zeitraum
- Statusverteilung (2xx/3xx/4xx/5xx)
- den häufigsten Blockgründen (auch `blacklist` und `crowdsec` – vor der Site-Auflösung geblockte Requests werden über den Host zugeordnet)

Suche nach Site- oder **Alias-Domain** filtert die Kacheln; angezeigt wird immer die Haupt-Domain. Status und Blockgründe erscheinen als Tabelle mit wechselnden Zeilenfarben.

Zeitraum wählbar: **letzte 24 Stunden**, **letzte 7 Tage**, **letzte 30 Tage** und **Gesamt** (gesamter Aufbewahrungszeitraum der Logs). Nicht-Superadmins sehen nur die Sites ihres Tenants. Datenquelle sind die Tages-Logs unter `/var/lib/bastion/logs`, nicht nur der RAM-Puffer. Die Übersicht zeigt maximal **10 Sites pro Seite**; Seitenwechsel laden die nächste Seite serverseitig nach, die Aggregation wird 30 Sekunden gecacht.

### Top-IPs & Agents

Der Tab **Top-IPs & Agents** auf der Statistik-Seite zeigt:

- Top blockierte IPs mit Anzahl, Blockgründen und letztem Zugriff
- Top erlaubte IPs
- **Top Agents:** Browser und Werkzeuge mit normalisierten Labels (z. B. `Chrome 157 · Windows`, `curl 8`)
- **Top Bots:** bekannter Bot-Katalog plus unbekannte Bot-User-Agents, getrennt von den Agents
- Filter: Zeitraum (1h/24h/7d/30d), Site, IP-Suche, Agent-Suche und Limit (10/25/50)

Die Auswertung liest die Access-Logs und cached das Ergebnis 30 Sekunden. Tenant-Admins sehen nur die Domains ihres Tenants; die API ist `GET /api/v1/stats/top`.

## Löschen, Deaktivieren und Cache

- **Site löschen** entfernt die Site (Soft-Delete). Der Cache wird **nicht** automatisch geleert.
- **Site deaktivieren** → alle Requests werden still geschlossen (`444` im Log).
- **Location deaktivieren** → Fallback auf die Site-Konfiguration.
- Nach Änderungen an Site oder Locations den Cache im Site-Detail manuell leeren, falls nötig (Location-Änderungen tun das automatisch).

## Response-Optionen (wirksam)

Diese Optionen werden im Request-Pfad angewendet und von **Site → Template** geerbt (Site-Override gewinnt; `null` = erben):

| Option | Wirkung |
|---|---|
| `hsts_enabled` / `hsts_max_age` | `Strict-Transport-Security: max-age=…` auf HTTPS-Antworten (Default: aus; `max-age <= 0` → 1 Jahr) |
| `compression_enabled` | gzip für geeignete Antworten (Text/JSON/XML/SVG/JS; nicht bei Bildern, Range, SSE, 204/304/101, `no-transform` oder bereits kodiert); `Vary: Accept-Encoding`, ETag wird weak |
| `max_body_size_mb` | Request-Body-Limit; Überschreitung → `413` (auch bei chunked) |
| `custom_headers` | Eigene Response-Header als JSON-Objekt, z. B. `{"X-Robots-Tag":"noindex"}`; Site-`null` erbt, `{}` = keine; geschützte Header (u. a. `Content-Length`, `Content-Encoding`, `Connection`, `Upgrade`) werden abgelehnt |
| `http2_enabled` | HTTP/2 per ALPN (Default: an); `off` → HTTP/1.1 für neue TLS-Verbindungen |
| `websocket_enabled` | `Upgrade: websocket` erlauben (Default: an); `off` → `403`. WebSockets laufen über HTTP/1.1 (kein RFC-8441-Extended-CONNECT) |

- Änderungen an `http2_enabled` greifen für **neue** Verbindungen (SNI-Cache max. 10 s); bestehende Verbindungen behalten ihr Protokoll.
- HSTS wird nur über HTTPS gesetzt; HTTP-Redirects erhalten keinen HSTS-Header.
- Kompression und Response-Cache sind kompatibel: der Cache speichert die Variante passend zum `Accept-Encoding`.
- In der GUI: **Site → Erweitert** bzw. Template-Dialog. Per API sind die Felder Teil des Site-/Template-Payloads (`custom_headers` als JSON-Objekt).

**Wirksam sind außerdem:** Upstream, Domains, Locations, Templates/Vererbung, Enabled, Auth, Cache, Rate Limit, GeoIP, HTTP/3 und Force HTTPS.

Weiter: [Zertifikate](https://github.com/Inboxes-CIG/Bastion/wiki/DE-Zertifikate)
