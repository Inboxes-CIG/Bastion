# Zertifikate

![Zertifikatsverwaltung mit manuellen und automatisch ausgestellten Zertifikaten.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/10-certificates.png)

*Zertifikatsverwaltung mit manuellen und automatisch ausgestellten Zertifikaten.*

![TLS- und Zertifikatseinstellungen einer Site.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/de/06-site-tls.png)

*TLS- und Zertifikatseinstellungen einer Site.*


Bastion bezieht TLS-Zertifikate über **Let's Encrypt (HTTP-01)**, per **manueller Upload** oder als selbstsigniertes Bootstrap-Zertifikat für die Admin-Oberfläche.

## Let's Encrypt (HTTP-01)

Voraussetzungen:

- Domain zeigt per DNS auf den Server
- Port 80 ist von außen erreichbar
- Domain ist öffentlich (keine `.local`, `.test`, IPs)
- E-Mail-Adresse für ACME ist **optional**

Ablauf in der GUI: **Site → TLS & Zertifikat → Ausstellen**. Die Seite **Certificates** dient nur dem manuellen Upload; die Ausstellung erfolgt pro Site.

- Es wird **ein Zertifikat mit allen Domains der Site** (Primary + Aliase) als SANs ausgestellt.
- Lokale/Test-Domains werden vorher aussortiert (`excluded` in der Antwort).
- **Wildcards** (`*.example.com`) sind über HTTP-01 **nicht** möglich – dafür ist DNS-01 nötig. Nutze in diesem Fall den manuellen Upload.
- Erneuerung: Beim Start und danach alle **12 Stunden** prüft Bastion Zertifikate, die in **30 Tagen** ablaufen, und erneuert sie automatisch.
- ACME-Speicher: Datenbank (`acme_objects`); bestehende Dateien unter `/var/lib/bastion/certs/acme` werden beim ersten Start einmalig importiert.
- **Mehrere Worker:** Jeder Worker kann Zertifikate ausstellen und erneuern. ACME-Konto, HTTP-01-Challenge-Tokens und Locks liegen in der gemeinsamen Datenbank; jeder Worker kann die Challenge eines anderen beantworten. Die Zertifikate selbst liegen in `certificates` und werden von allen Workern innerhalb von 60 Sekunden geladen.

## Einzelzertifikate pro Domain und manuelle Zertifikate

Unter **Site → TLS & Zertifikat** wird der **Zertifikatstyp** pro Site gespeichert (`cert_mode`):

- **Gemeinsam (alle Domains)**: ein Zertifikat für die Site mit allen Domains/Aliassen.
- **Einzelzertifikate pro Domain**: pro Domain-Gruppe ein eigenes Zertifikat. Domain und `www` werden nur gruppiert, wenn `www` tatsächlich als Alias eingetragen ist; es werden keine Namen automatisch ergänzt.
- Der Modus bleibt beim erneuten Öffnen der Site erhalten; auch eine Ausstellung speichert ihn.

Im Einzel-Modus wird pro Domain-Gruppe das Zertifikatsziel gewählt:

- **Let's Encrypt** oder ein aktiver benutzerdefinierter ACME-Anbieter (Ausstellung über ACME)
- **Manuell**: Wenn ein passendes manuelles oder selbstsigniertes Zertifikat des Site-Tenants vorhanden ist (SANs decken alle Domains der Gruppe ab, nicht abgelaufen), wird es beim Auswählen von „Manuell“ automatisch zugewiesen. Über die Schaltfläche **Zertifikat zuweisen** bzw. **Zertifikat ändern** öffnet sich ein Auswahlfenster mit allen **manuellen und selbstsignierten** Zertifikaten des Site-Tenants (`source=manual` oder `source=selfsigned`). Es gibt **keinen Domain-Filter** in der Liste – die Auswahl richtet sich nur nach dem Tenant (Ablaufdatum wird bei der Anwendung geprüft). Die Zuweisung wird intern als `manual:<cert-id>` in `cert_group_configs` gespeichert
- **Kein Zertifikat**: für diese Gruppe wird kein Zertifikat ausgestellt oder verwaltet

Die Auswahl wird im Tab **Site → TLS & Zertifikat** getroffen; die Schaltfläche heißt bei manuellen/Kein-Zertifikat-Gruppen **Einzelzertifikate anwenden**. Beim vollständigen Erfolg werden ACME-Zertifikate für die Gruppen ausgestellt bzw. wiederverwendet, manuelle/selbstsignierte Zertifikate zugewiesen und Kein-Zertifikat-Gruppen übersprungen. Alte ACME-Gruppen-/Sammelzertifikate der Site werden entfernt, die Auswahl in `cert_group_configs` gespeichert und `cert_id` auf das erste aktive Gruppen-Zertifikat gesetzt. Manuelle und selbstsignierte Zertifikate im Zertifikatsspeicher werden nicht gelöscht. Schlägt eine Gruppe fehl (z. B. Let's Encrypt wegen noch nicht auflösendem DNS), bleiben die bisherigen Zertifikate, Zuordnungen und `cert_id` unverändert – **der Modus und die Gruppeneinstellungen werden aber gespeichert**, damit die Auswahl nicht verloren geht.

Zertifikate in `certificates` werden von allen Workern innerhalb von 60 Sekunden geladen.

## Selbstsignierte Zertifikate

**Certificates → Selbstsigniert erstellen** oder in einer Site unter **TLS & Zertifikat → Self-Signed erstellen**.

- Domainliste (Primary + Aliase) wird als SAN übernommen.
- Gültigkeit 1–3650 Tage (Default 365).
- Schlüsseltyp ECDSA P-256 (Default), RSA 2048 oder RSA 4096.
- Ablage wie manuelle Zertifikate unter `/var/lib/bastion/certs/manual/<uuid>/`.
- Browser stufen die Zertifikate als nicht vertrauenswürdig ein; nur für interne Tests oder Upstreams geeignet.
- Beim Erstellen für eine Site wird das Zertifikat direkt der Site zugewiesen.

## Manueller Upload

- Optional: **CSR** (Certificate Signing Request) als PEM hinterlegen; wird nur aufbewahrt und nicht für TLS verwendet.

**Certificates → Upload**

- Zertifikat (PEM, inkl. Kette) und privater Schlüssel (PEM) einfügen.
- Das Feld **Domain** ist die primäre Bezeichnung (CN/erste Domain).
- Beim Upload werden **alle SANs** aus dem PEM übernommen und ausgeliefert.
- **Wildcards** werden unterstützt: `*.example.com` matcht `foo.example.com` (genau eine Ebene).
- Die Apex-Domain (`example.com`) muss zusätzlich als SAN im Zertifikat stehen, wenn sie bedient werden soll.
- Beim Löschen eines Zertifikats wird der SNI-Cache bereinigt; danach greift das nächste passende Zertifikat oder das Admin-Bootstrap-Zertifikat.

## Zertifikat bearbeiten

**Certificates → Stift-Symbol**

- **Tenant** kann geändert werden (Superadmin; Tenant-Admins nur innerhalb ihres Tenants).
- **Auto-Renew** kann umgeschaltet werden.
- Bei manuellen Zertifikaten kann die **Domain-Bezeichnung** geändert werden.
- **Zertifikat ersetzen:** Certificate PEM und Private Key PEM beide ausfüllen; leer lassen heißt unverändert. Beide Felder werden gemeinsam validiert und atomar geschrieben.
- Bei Let's-Encrypt-Zertifikaten ist die Domain durch das Zertifikat vorgegeben.

- **CSR:** vorhandenen CSR herunterladen; ein neuer CSR ersetzt den gespeicherten. Leer lassen = unverändert.

## Speicherung

- Manuelle und selbstsignierte Zertifikate liegen **in PostgreSQL**
  (`certificates`): `cert_pem`, `key_pem`, optional `csr_pem`. Metadaten
  (`issuer`, `not_before`, `not_after`, `source`) sind Spalten. Die Datenbank ist
  die maßgebliche Quelle.
- Zusätzlich werden **alle** Zertifikate beim Start (und beim regelmäßigen
  Reload bzw. nach Änderungen) aus der Datenbank ins Dateisystem gespiegelt:
  - manuelle und selbstsignierte Zertifikate unter
    `/var/lib/bastion/certs/manual/<uuid>/`
  - Let's-Encrypt- und ACME-Zertifikate unter
    `/var/lib/bastion/certs/issued/<uuid>/`
  - jeweils mit `cert.pem`, `key.pem`, optional `csr.pem` und `meta.json`.
    Beim Löschen wird das Verzeichnis entfernt.
- In der Ansicht **Zertifikate → Bearbeiten** werden Zertifikat, privater
  Schlüssel und CSR für manuelle Zertifikate angezeigt; bei selbstsignierten
  Zertifikaten sind Zertifikat und Schlüssel schreibgeschützt sichtbar.
- Let's-Encrypt-Zertifikate und der ACME-Status liegen in der Datenbank:
  Zertifikate in `certificates`, ACME-Konto und Challenge-Tokens in
  `acme_objects`. Die alten Dateien unter `/var/lib/bastion/certs/acme` werden
  beim ersten Start einmalig importiert.
- Vorteil: Jeder Worker kann Zertifikate ausstellen/erneuern und jede
  HTTP-01-Challenge beantworten; ein gemeinsames Dateisystem ist nicht nötig,
  die Dateispiegel dienen als zusätzliche lokale Ablage.

## Ablauf-Benachrichtigungen

Bastion kann vor ablaufenden Zertifikaten per E-Mail warnen. Die Einstellungen liegen unter **Settings → Benachrichtigungen**.

- **SMTP global (Superadmin):** Server, Port, Verschlüsselung (STARTTLS, implizites TLS, keine), Benutzername, Passwort, Absender, Fallback-Empfänger, Standard-Schwelle und ob selbstsignierte Zertifikate einbezogen werden.
- **Pro Tenant:** Benachrichtigungen an/aus, bis zu 20 Empfänger, Schwelle **10–40 Tage** vor Ablauf.
- **Fallback:** Hat ein Zertifikat keinen Tenant oder keine Tenant-Empfänger, gilt die E-Mail des Zertifikats bzw. die globalen Fallback-Empfänger.
- Der Check läuft beim Start und danach alle **6 Stunden**; pro Zertifikat und Ablaufdatum wird genau eine Mail gesendet (Dedupe in `certificate_notices`).
- Selbstsignierte Zertifikate sind standardmäßig ausgenommen.
- **Test senden** und **Jetzt prüfen** stehen im Superadmin-Bereich zur Verfügung.
- SMTP-Zugangsdaten liegen in der Tabelle `system_settings` (JSON); das Passwort wird über die API nie zurückgegeben.

## Admin-Zertifikat

Für die GUI-Domain kannst du unter **Settings → GUI-Zertifikat** ein Let's-Encrypt-Zertifikat ausstellen. Die Admin-Domains kommen aus `server.admin_hosts`; zusätzlich werden lokale IPs und `localhost` mit einem selbstsignierten Bootstrap-Zertifikat bedient, damit die GUI nach der Installation erreichbar ist.

## Prüfen

```sh
# Welches Zertifikat liefert der Server für eine Domain?
echo | openssl s_client -servername app.example.com -connect 127.0.0.1:443 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates

# SANs anzeigen
echo | openssl s_client -servername app.example.com -connect 127.0.0.1:443 2>/dev/null \
  | openssl x509 -noout -text | grep -A1 'Subject Alternative Name'
```

## SNI-Matching

1. Exakter Treffer der SNI (`app.example.com`)
2. Wildcard-Fallback (`*.example.com` matcht `foo.example.com`)
3. Sonst: Admin-/Bootstrap-Zertifikat

Es gibt **kein** Zertifikat für eine Domain, die nur als `extra_domain` eingetragen, aber nicht im Zertifikat enthalten ist. Nach Domain-Änderungen daher neu ausstellen.

## Fehlerbehebung

| Problem | Ursache / Lösung |
|---|---|
| `precheck` schlägt fehl | DNS zeigt nicht auf den Server oder Port 80 blockiert |
| `no domains provided` | Keine gültige öffentliche Domain übrig |
| Browser zeigt falsches Zertifikat | SNI-Domain nicht im Zertifikat; SANs prüfen |
| Wildcard funktioniert nicht | HTTP-01 unterstützt keine Wildcards → manueller Upload |
| Admin-GUI nach Installation nicht erreichbar | Selbstsigniertes Zertifikat akzeptieren oder `server.admin_hosts` setzen |

Weiter: [Zugriff & MFA](https://github.com/Inboxes-CIG/Bastion/wiki/DE-Zugriff-und-MFA)
