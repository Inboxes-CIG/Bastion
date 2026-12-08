# Logs, Audit & Dashboard

![Statistik pro Site.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/07-statistics.png)

*Statistik pro Site.*

![Access-Logs mit Filtern.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/08-logs.png)

*Access-Logs mit Filtern.*

![Audit-Log.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/13-audit.png)

*Audit-Log.*


## Zugriffslogs

Bastion schreibt zwei Formate:

| Datei | Format |
|---|---|
| `/var/lib/bastion/logs/access-YYYY-MM-DD.jsonl` | lokale Datei jeder Instanz (ein JSON-Objekt pro Request) |
| `/var/lib/bastion/logs/aggregated/access-YYYY-MM-DD.jsonl` | Master: alle Worker zusammengeführt (rsyslog) |
| `/var/lib/bastion/logs/access.log` | Combined Log Format (nginx-ähnlich) |

JSONL-Felder:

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

- Rotation: täglich
- Retention: `logging.retention_days` (Standard 30 Tage), ältere Dateien werden beim Start gelöscht
- Zusätzlich ein In-Memory-Ringpuffer (`logging.max_memory`, Standard 10000) für schnelle Abfragen
- Admin-Requests werden protokolliert, aber aus den Site-Statistiken ausgeschlossen
- Blockierte Requests werden mit `status: 444` protokolliert; das ist ein nginx-Stil-Marker für „ohne Antwort geschlossen“ und wird nicht an den Client gesendet
- Bei AutoBans steht `block_reason: "auto_ban"`; manuelle Blocks stehen als `blacklist` im Log
- WAF-Treffer stehen als `waf_xss` bzw. `waf_sqli` im Log; im Modus `audit` bleibt `blocked: false`
- Externe Blocklisten stehen als `external:<slug>` im Log (z. B. `external:tor-exits`)
- Benutzerdefinierte Filter stehen als `filter:<Name>` im Log
- Das Feld `path` enthält den vollständigen Pfad **inklusive Query-String** (`/suche?q=…&page=2`); Fragmente (`#…`) werden nie an den Server gesendet und erscheinen daher nicht im Log
- In der Log-Ansicht steht unter der IP eine kurze Client-Kennung aus dem User-Agent (Chrome, Firefox, Safari, Edge, Googlebot, Bingbot, Meta, SEO-Bots, curl, Python usw.); bei unbekannten Agents wird der Anfang des User-Agents angezeigt, der vollständige Agent bleibt als Tooltip erhalten
- GUI-/Bastion-Requests sind standardmäßig ausgeblendet. Im Site-Filter **(admin - GUI)** auswählen, um sie anzuzeigen.
- Jede Instanz setzt `worker` (`server.worker_name`, Standard Hostname). Die Log-Tabelle hat eine Spalte **Worker**.
- Auf dem Master werden die eigenen Logs direkt nach `logs/aggregated` geschrieben; Worker senden ihre JSONL-Zeilen per rsyslog an **5140/tcp**. Datei-Ansicht, Historie und Statistik auf dem Master enthalten daher alle Worker. Ein Worker ohne gemeinsamen Speicher sieht nur seine lokalen Logs.
- Auf dem Master speist ein Tailer die Aggregat-Datei in den Live-Puffer: Live-Konsole und Standard-Logansicht zeigen auch die Requests aller Worker (kurze Verzögerung durch rsyslog/Datei-Tail). Auf einem Worker zeigt die Live-Konsole die Requests aller Worker, wenn `server.master_api` gesetzt ist; ohne diese Option nur die lokalen Requests.
- `logging.aggregate_dir` steuert den Aggregat-Pfad (nur Master).
- Ist auf einem Worker `server.master_api` gesetzt, fragt die GUI die Log-API des Masters ab: Tabelle, Dateiliste, Worker-Filter und Live-Konsole zeigen die aggregierten Logs. Der interne Listener des Masters (`server.api_internal_addr`) nutzt dieselbe Anmeldung und gehört hinter die Firewall (nur Worker-IPs).
- Die Tabelle ist kompakt: Zeit mit Worker, Host/Site, Client-IP mit Agent, Methode mit Pfad, Status mit Blockgrund und Dauer am Ende.

### Logs

Für aggregierte Auswertungen je Site (Zugriffe, Blocks, Blockgründe, Zeitraum 24h/7d/30d/gesamt) siehe **Sites → Statistik** in der GUI.

**Logs** mit Filtern und Pagination:

- Site/Domain
- `blocked=true/false`
- Statuscode (exakt, z. B. 403, 429, 444)
- Blockgrund (Teilstring, z. B. `crowdsec`, `geoip`, `ratelimit`)
- Suche über Pfad, Client-IP, Host
- Tagesdatei auswählen (für die komplette Historie; die Live-Ansicht ist der RAM-Puffer)
- Worker-Filter (nur Einträge eines Workers)
- Site-Filter **(admin - GUI)** zeigt die standardmäßig ausgeblendeten Admin-/GUI-Einträge
- Pro Seite 50/100/200/500; Erste/Zurück/Weiter/Letzte und Gesamtzahl

Die Live-Ansicht aktualisiert sich automatisch nur auf Seite 1; in der Datei-Ansicht und auf weiteren Seiten wird manuell mit **Refresh** aktualisiert.

API: `GET /api/v1/logs?site=…&blocked=true&status=444&reason=crowdsec&q=…&limit=100&offset=0&file=access-2026-11-24.jsonl&hide_admin=true` – die Antwort bleibt ein Array, die Gesamtzahl steht im Header `X-Total-Count`. Sortierung: neueste zuerst.

### Live-Konsole

Der Tab **Live-Konsole** ist nur für **Superadmins** sichtbar. Er zeigt die Access-Log-Zeilen im Combined-Log-Format wie `tail -f`:

- zuerst die letzten 200 Einträge aus dem In-Memory-Puffer
- danach neue Requests live
- **Pause/Fortsetzen**, **Folgen an/aus**, **Neu verbinden**, **Leeren**
- maximal 5.000 Zeilen im Browser
- Filter der Tabellenansicht gelten hier nicht; die Konsole zeigt alle Logs inklusive GUI/Admin

Die Zeilen sind nach HTTP-Status eingefärbt: **2xx grün**, **3xx grau**, **4xx gelb**, **5xx rot**, **444 violett** (bewusster Silent-Block).

Beim Pausieren bleibt die Verbindung offen, neue Zeilen werden lokal verworfen. **Neu verbinden** leert den Puffer und startet den Stream neu, damit keine Zeilen doppelt erscheinen.

Technisch: `GET /api/v1/logs/stream` als NDJSON-Stream, nur mit gültigem Superadmin-Token.

## Audit-Log

Das Audit-Log liegt in PostgreSQL (`audit_logs`) und wird in der GUI unter **Audit** angezeigt. Die Spalte `worker` kennzeichnet die Instanz, die die Änderung ausgeführt hat.

Erfasst werden:

- Alle schreibenden **authentifizierten** API-Requests (`POST`, `PUT`, `PATCH`, `DELETE`) auf **gematchten API-Routen** mit Aktion `create`/`update`/`delete`
- Login-Erfolge (`login`) und Fehlversuche (`login_failed`)
- Automatische 404-Bans (`auto_ban`)

Felder: Zeit, Benutzer/E-Mail, Aktion, Ressource, Ressourcen-ID, Methode, Pfad, Status, IP, Details.

Die Spalte **Vorgang** zeigt eine lesbare Beschreibung, z. B.:

- `Tenant "Kunde A" angelegt`
- `Site "app.example.com" geändert`
- `Location "/api" angelegt`
- `Zertifikat "example.com" ausgestellt`
- `IP-Eintrag "203.0.113.10" angelegt`
- `Cache geleert`
- `MFA aktiviert`
- `auto_ban`-Einträge mit Details `blocked after repeated 404 responses`

Die Suche im Audit-Log durchsucht auch diese Details.

Unbekannte `/api`- und `/api/*`-Pfade liefern jetzt `404 {"error":"not found"}` (kein SPA-Fallback) und werden nicht als `create` geloggt. Unauthentifizierte Probes erscheinen nicht im Audit-Log.

Nicht erfasst: lesende GET-Requests (außer Login), unauthentifizierte Requests und unbekannte API-Pfade.

## Dashboard

`GET /api/v1/stats` liefert:

| Bereich | Inhalt |
|---|---|
| Zähler | Sites, Zertifikate, Benutzer, Tenants, GeoIP-Regeln, Templates |
| `expiring_certs` | Zertifikate, die in 30 Tagen ablaufen |
| `metrics` | Gesamt-Requests, geblockt/erlaubt, Statusverteilung, Blockgründe, Top-Sites, blockierte Länder, Uptime, RPS |
| `traffic_24h` | dieselben Aggregate für die letzten 24 Stunden (aus den JSONL-Dateien) |
| `system` | CPU, RAM, Disk, Load, Uptime |

- `traffic_24h` wird 30 Sekunden gecacht.
- `metrics` basiert auf dem In-Memory-Ringpuffer seit dem Start (bzw. seit dem Laden der letzten Logs).
- `system` liest `/proc/stat`, `/proc/meminfo` und `statfs`.

## Dashboard anpassen

Über **Dashboard anpassen** lassen sich Widgets per Drag & Drop verschieben, in der Breite ändern (1/3, 2/3, 100 %) und ausblenden. Ausgeblendete Widgets können wieder eingeblendet werden; **Zurücksetzen** stellt das Standardlayout her. Das Layout wird im Browser gespeichert.

## Nützliche Befehle

```sh
# Letzte Requests
tail -f /var/lib/bastion/logs/access-$(date +%F).jsonl | jq .

# Top-Statuscodes
jq -r '.status' /var/lib/bastion/logs/access-$(date +%F).jsonl | sort | uniq -c | sort -rn

# Geblockte Requests
jq -c 'select(.blocked==true)' /var/lib/bastion/logs/access-$(date +%F).jsonl | tail

# Audit (PostgreSQL)
sudo -u postgres psql -d waf -c "SELECT created_at, user_email, action, resource, status, ip FROM audit_logs ORDER BY created_at DESC LIMIT 20;"
```

Weiter: [Benutzer, Tenants & Rollen](https://github.com/Inboxes-CIG/Bastion/wiki/DE-Benutzer-Tenants-und-Rollen)
