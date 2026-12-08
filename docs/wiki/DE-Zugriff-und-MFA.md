# Zugriff & MFA

![Globale Allowlist und Blocklist.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/12-ip-lists.png)

*Globale Allowlist und Blocklist.*


Bastion prüft mehrere Schutzschichten in fester Reihenfolge.

## Prüfreihenfolge

1. **Admin-Host?** → GUI/API, Sicherheitsfilter werden übersprungen (Aussperrschutz).
2. **Globale IP-Deny-Liste** → Block.
3. **CrowdSec-Ban** → Block.
4. **Site auflösen** (Domain/Extra-Domains) → sonst `502`.
5. **Site deaktiviert** → stiller Block (`444` im Log).
6. **Site-IP-Regeln** (Deny → Block, Allow → Auth-Bypass).
7. **Basic Auth** (Site oder Location).
8. **GeoIP** (Location/Site/Template + Regeln).
9. **Rate Limit** (Location/Site/Template).
10. **Cache** / Reverse Proxy zum Upstream.

> **Admin-Hosts:** Jede IP-Adresse als Host sowie alle Einträge in `server.admin_hosts` gelten als Admin-Host. Ist die Liste leer, gilt `localhost`; jede IP-Adresse ist zusätzlich automatisch Admin-Host. Setze `server.admin_hosts` für deine GUI-Domain. Admin-Hosts sind von IP-Listen, CrowdSec, GeoIP und Rate Limit ausgenommen.

## Globale IP-Listen

**IP Lists** in der GUI, Tabelle `ip_list_entries`.

- `kind`: `allow` oder `deny`
- `value`: IPv4, IPv6 oder CIDR
- `note`: freier Text
- `expires_at`: optionales Ablaufdatum; abgelaufene Einträge werden automatisch entfernt

Verhalten:

- **Deny** blockt sofort (auch beim TLS-Handshake).
- **Allow** überspringt CrowdSec, GeoIP und Rate Limit – **nicht** den per-Site-Login.
- Die Liste wird alle 60 Sekunden neu geladen; Änderungen über die GUI sind sofort aktiv.

## Externe Blocklisten

Im Tab **Externe Blocklisten** der Seite **IP-Listen** können vordefinierte Remote-Feeds aktiviert werden. Alle Presets sind **standardmäßig deaktiviert**. `!!` markiert Listen mit Lizenz- oder Kommerz-Hinweis; die Erklärung steht direkt an der Liste.

| Preset | Lizenz / Hinweis |
|---|---|
| IPsum | Unlicense/Public Domain – kommerziell nutzbar |
| blocklist.de | kostenlos; bei sehr hohem Downloadvolumen können Einschränkungen gelten |
| Tor Exit Nodes | CC BY 4.0 – Attribution nötig; Tor-Nutzer sind nicht automatisch bösartig |
| FireHOL level1/2/3 | aggregiert u. a. Spamhaus DROP; kommerzielle Nutzung vorher prüfen |
| ThreatHive | kommerzielle interne Nutzung erlaubt; nicht weiterverkaufen oder in ein bezahltes Produkt bündeln |
| Bitwire Inbound | CC BY-NC-SA 4.0 – **nur nicht-kommerziell**; enthält Spamhaus-Daten |

Verhalten:

- global für alle Sites
- Hintergrund-Download; der letzte gültige Snapshot bleibt bei Fehlern aktiv
- Snapshots unter `/var/lib/bastion/blocklists/`
- Treffer werden still geschlossen (`444`) und als `external:<slug>` im Access-Log geführt
- manuelle Allowlist-Einträge überschreiben externe Feeds
- Admin-Hosts bleiben ausgenommen
- große Listen (Bitwire: ca. 4 Mio. Einträge) brauchen spürbar RAM; Presets deshalb bewusst einzeln aktivieren

## Benutzerdefinierte Filter

Pro **Site**, **Template** und **Location** lassen sich eigene Regeln anlegen. Eine Regel kann User-Agent und Pfad prüfen:

- **User-Agent:** `contains` (case-insensitive) oder `regex`
- **Pfad:** `contains`, `prefix` oder `regex`
- **Methode:** optional, z. B. `GET`
- **Aktion:** `block` (stiller `444`) oder `log` (nur Access-Log)

Alle gesetzten Bedingungen einer Regel müssen zutreffen (**AND**). Mehrere Regeln werden der Reihe nach geprüft; die erste passende gewinnt. Im Access-Log steht der Grund als `filter:<Name>`.

- Die **globale Allowlist hat Vorrang**: allowlistete IPs werden von Custom-Filtern nicht blockiert.
- **Site/Location:** `custom_filters = null` erbt die Template-Regeln; eine eigene Liste (auch leer) ersetzt sie.
- Regexe werden mit Go/RE2 kompiliert und beim Speichern validiert.
- GUI: **Site → Filter**, **Template → Sicherheit**, **Location → Benutzerdefinierte Filter**.

## Block-Antworten (`444`)

Blockierte Requests werden **ohne HTTP-Antwort** geschlossen. Im Access-Log steht dafür `status: 444` – ein nginx-Stil-Marker für „Verbindung ohne Antwort geschlossen“. Es wird **kein** 444-Status an den Client gesendet.

Das gilt für:

- globale IP-Deny-Liste und externe Blocklisten
- CrowdSec-Bans
- GeoIP-Blocks
- deaktivierte Sites
- aktive 404-AutoBans (auch auf dem Admin-Host)

HTTP/1.1-Verbindungen werden geschlossen, HTTP/2-Streams abgebrochen. Im Log bleiben `blocked: true` und `block_reason` erhalten (z. B. `blacklist`, `crowdsec`, `geoip`, `auto_ban`).

Der **GUI-Zugriffsschutz** über IP-/GeoIP-Freigaben bleibt bewusst bei `403` mit einer kurzen Erklärung, damit Betreiber Fehlkonfigurationen erkennen.

## GUI-Zugriffsschutz (IP + GeoIP)

Die Admin-Oberfläche hat eine **eigene** Zugriffssteuerung, unabhängig von den Site-Regeln (**Settings → GUI-Security**, nur Superadmin):

- **Allowlist/Blocklist der GUI**: eigene IP-/CIDR-Regeln (Tabelle `admin_ip_rules`). Ein Block hat Vorrang; sobald die Allowlist nicht leer ist, sind nur deren Einträge zugelassen.
- **GeoIP-Policy**: Länder sperren oder nur bestimmte Länder erlauben. Leere Länderliste = keine GeoIP-Einschränkung.
- **Loopback (127.0.0.1)** ist immer erlaubt (Health-Checks, Server-Tooling).
- **Aussperr-Schutz**: Änderungen, die den eigenen Zugriff sperren würden, lehnt die API mit `400` ab und rollt sie zurück.
- Änderungen erscheinen im Audit-Log als „GUI-Regel …" bzw. „GUI-GeoIP …".

## Site-IP-Regeln

Pro Site unter **Site → Zugriff**:

- **Deny** blockt die IP für diese Site.
- **Allow** überspringt den Site-Login (Basic Auth), aber **nicht** GeoIP oder Rate Limit.

Für Locations gibt es `ip_rules_mode`:

- `inherit` → Site-Regeln gelten
- `own` → nur die eigenen Regeln der Location gelten (Site-Regeln werden **ersetzt**, nicht ergänzt)

Location-Regeln werden über **Site → Zugriff → Zugriffsebene** verwaltet. Ein Allow der Location überspringt den Login dieser Location; ein Deny blockt sie. Die globale Whitelist hebt den Site-Login **nicht** auf.

## Basic Auth pro Site/Location

- Benutzer werden pro Site gepflegt (`SiteAuthUser`, bcrypt).
- `auth_enabled` kann pro Site und pro Location gesetzt werden.
- Für Locations gibt es `auth_users_mode`:
  - `inherit` → Site-Benutzer
  - `own` → eigene Benutzerliste der Location
- Nach **3 Fehlversuchen** wird die Kombination Site+Location+IP für **5 Minuten** gesperrt → `429` mit `Retry-After: 300`.
- Ein erfolgreicher Login setzt den Zähler zurück.
- Requests mit `Authorization`-Header umgehen den Response-Cache.

**Verwaltung:** **Site → Zugriff → Zugriffsebene** (Site oder Location). Dort werden Benutzer und IP-Regeln der gewählten Ebene angezeigt und bearbeitet. Die Modi `inherit`/`own` werden im Tab **Locations** gesetzt.

## Automatischer 404-Ban

Bastion zählt **404-Antworten pro Client-IP** in einem Zeitfenster. Wird die Schwelle überschritten, landet die IP automatisch als **Deny**-Eintrag mit Ablauf in der globalen Blocklist – **eskaliend**:

1. **Stufe 1:** kurz sperren (Default `10m`)
2. **Stufe 2:** lang sperren (Default `24h`)
3. **Stufe 3+:** dauerhaft

Die Stufenzahl pro IP wird in der Tabelle `ban_strikes` persistiert und verfällt nach 30 Tagen ohne Auffälligkeit. Ein manueller dauerhafter Deny für dieselbe IP hat Vorrang und unterdrückt weitere Auto-Einträge.

Standardwerte:

```yaml
security:
  auto_ban_404:
    enabled: true
    threshold: 50
    window_seconds: 600
    first_ban: 10m
    second_ban: 24h
```

- 50 × 404 innerhalb von 10 Minuten → Ban.
- Nach Ablauf der Sperrzeit entfernt Bastion den Eintrag automatisch (Reload alle 60 s); erst dann kann dieselbe IP wieder Traffic sehen.
- **Nicht gezählt:** authentifizierte API-Requests (`Authorization`), globale Allowlist-IPs, statische Assets, Status ≠ 404.
- **Admin-/API-404s ohne Authorization zählen mit** (Scanner/Probes); unbekannte `/api/*`-Pfade liefern dafür `404`.
- Ein aktiver Auto-Ban sperrt auch den Admin-Host. Dafür wird die **echte Peer-IP** verwendet; eingehende `X-Forwarded-For`/`X-Real-IP` führen beim Admin-AutoBan bewusst zu keiner Zählung (Spoofing-Schutz).
- Der Ban wird im **Audit-Log** als `auto_ban` festgehalten.
- Im **Access-Log** erscheint der blockierte Request mit `status: 444` und `block_reason: "auto_ban"`; der Client erhält keine Antwort.
- Nach dem Ban wird die IP-Liste sofort neu geladen; weitere Requests werden blockiert.

**Anpassen:** `/etc/bastion/config.yaml` bearbeiten und `systemctl restart bastion`. Für stark frequentierte APIs ggf. höher setzen; für statische Sites niedriger.

**Achtung:** Der Ban gilt global für alle Sites. Eine einzelne Seite mit vielen fehlenden Assets kann eine IP treffen – Schwelle deshalb nicht zu niedrig wählen.

## TOTP-MFA (optional)

Jeder GUI-Benutzer kann MFA unter **Settings → Zwei-Faktor-Authentifizierung (MFA)** aktivieren.

- Standard-TOTP (RFC 6238), 6 Stellen, 30 Sekunden
- QR-Code + manueller Schlüssel
- Secret wird mit **AES-256-GCM** verschlüsselt gespeichert (Key aus `auth.session_secret`; ältere, mit `jwt_secret` verschlüsselte Secrets bleiben lesbar)
- Login wird zweistufig: Passwort → `mfa_token` (5 Min.) → Code → Tokens
- **Deaktivieren** erfordert den aktuellen TOTP-Code **und** das Konto-Passwort
- Keine Recovery-Codes

**MFA zurücksetzen** (z. B. Gerät verloren):

```sql
UPDATE users SET mfa_enabled = false, mfa_secret = '' WHERE email = '<user-email>';
```

## Sessions

- Access-Token: 15 Minuten
- Refresh-Token: 7 Tage, rotierend; benutzte Tokens werden serverseitig gesperrt (Tabelle `refresh_tokens`). Wiederverwendung widerruft die ganze Familie.
- MFA-Token: 5 Minuten
- Logout und Passwort-Änderung widerrufen alle Refresh-Tokens des Kontos.
- GUI-Login-Lockout: 3 Fehlversuche / 10 Minuten pro IP **und** E-Mail → `429`.

Weiter: [GeoIP & CrowdSec](https://github.com/Inboxes-CIG/Bastion/wiki/DE-GeoIP-und-CrowdSec)
