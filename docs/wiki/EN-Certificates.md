# Certificates

![Certificate management with manual and issued certificates.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/10-certificates.png)

*Certificate management with manual and issued certificates.*

![TLS and certificate settings of a site.](https://raw.githubusercontent.com/wiki/Inboxes-CIG/Bastion/images/en/06-site-tls.png)

*TLS and certificate settings of a site.*


Bastion obtains TLS certificates via **Let's Encrypt (HTTP-01)**, **manual upload**, or a self-signed bootstrap certificate for the admin UI.

## Let's Encrypt (HTTP-01)

Requirements:

- Domain resolves to the server
- Port 80 reachable from the internet
- Public domain (no `.local`, `.test`, IPs)
- ACME email address is **optional**

In the GUI: **Site → TLS & certificate → Issue**. The **Certificates** page is only for manual uploads; issuance happens per site.

- One certificate with **all site domains** (primary + aliases) as SANs.
- Local/test domains are filtered out (`excluded` in the response).
- **Wildcards** (`*.example.com`) are **not** possible via HTTP-01; use manual upload instead.
- Renewal: on startup and every **12 hours**, certificates expiring within **30 days** are renewed.
- ACME storage: database (`acme_objects`); existing files under `/var/lib/bastion/certs/acme` are imported once on first start.
- **Multiple workers:** every worker can issue and renew certificates. The ACME account, HTTP-01 challenge tokens and locks live in the shared database; any worker can answer another worker's challenge. The certificates themselves live in `certificates` and are loaded by every worker within 60 seconds.

## Individual certificates per domain and manual certificates

Under **Site → TLS & certificate**, the **certificate type** is remembered per site (`cert_mode`):

- **Combined (all domains)**: one certificate for the site covering all domains/aliases.
- **Individual certificates per domain**: one certificate per domain group. Domain and `www` are only grouped when `www` is actually configured as an alias; no names are added automatically.
- The selected mode survives reopening the site; issuing certificates also persists it.

In per-domain mode, every domain group selects its certificate target:

- **Let's Encrypt** or an active custom ACME provider (issued via ACME)
- **Manual**: if a matching manual or self-signed certificate of the site tenant exists (SANs cover all domains of the group, not expired), it is assigned automatically when “Manual” is selected. The **Assign certificate** / **Change certificate** button opens a picker listing all **manual and self-signed** certificates of the site's tenant (`source=manual` or `source=selfsigned`). There is **no domain filter** in the list - selection is by tenant only (expiry is checked when applying). The assignment is stored internally as `manual:<cert-id>` in `cert_group_configs`
- **No certificate**: no certificate is issued or managed for this group

The per-group selection is made in the site TLS tab; when manual/no-certificate groups are present the button reads **Apply individual certificates**. On full success, ACME group certificates are issued/reused, manual/self-signed certificates are assigned and no-certificate groups are skipped. Old ACME group/combined certificates of the site are removed, the selection is stored in `cert_group_configs`, and `cert_id` points to the first active group certificate. Manual and self-signed certificates in the certificate store are never deleted here. If any group fails (e.g. Let's Encrypt because DNS is not ready yet), existing certificates, assignments and `cert_id` remain unchanged – **but the mode and group settings are saved** so the selection is not lost.

Certificates in `certificates` are reloaded by every worker within 60 seconds.

## Self-signed certificates

**Certificates → Create self-signed** or in a site under **TLS & certificate → Create self-signed**.

- Domain list (primary + aliases) becomes the SANs.
- Validity 1–3650 days (default 365).
- Key type ECDSA P-256 (default), RSA 2048 or RSA 4096.
- Stored like manual certificates under `/var/lib/bastion/certs/manual/<uuid>/`.
- Browsers treat these certificates as untrusted; use only for internal tests or upstreams.
- When created for a site, the certificate is assigned to that site automatically.

## Manual upload

- Optional: store a **CSR** (certificate signing request) PEM; it is kept for later renewals and not used for TLS.

**Certificates → Upload**

- Paste certificate (PEM, including chain) and private key (PEM).
- The **Domain** field is the primary label (CN/first domain).
- All **SANs** in the PEM are imported and served.
- **Wildcards** are supported: `*.example.com` matches `foo.example.com` (exactly one level).
- The apex (`example.com`) must also be a SAN if it should be served.
- Deleting a certificate clears the SNI cache; the next matching certificate or the admin bootstrap cert is used.

## Editing a certificate

**Certificates → pencil icon**

- **Tenant** can be changed (superadmin; tenant admins only within their tenant).
- **Auto-renew** can be toggled.
- For manual certificates the **domain label** can be changed.
- **Replace certificate:** fill in both certificate PEM and private key PEM; leave both empty to keep them unchanged. Both are validated and written atomically.
- For Let's Encrypt certificates the domain is defined by the certificate.

- **CSR:** download the stored CSR; a new CSR replaces it. Leave empty = unchanged.

## Storage

- Manual and self-signed certificates live **in PostgreSQL**
  (`certificates`): `cert_pem`, `key_pem`, optionally `csr_pem`. Metadata
  (`issuer`, `not_before`, `not_after`, `source`) are columns. The database is
  the authoritative source.
- Additionally, **all** certificates are mirrored from the database to the
  filesystem on startup, on the periodic reload and after changes:
  - manual and self-signed certificates under
    `/var/lib/bastion/certs/manual/<uuid>/`
  - Let's Encrypt and ACME certificates under
    `/var/lib/bastion/certs/issued/<uuid>/`
  - each with `cert.pem`, `key.pem`, optional `csr.pem` and `meta.json`.
    The directory is removed on deletion.
- In the view **Certificates → Edit**, certificate, private key and CSR are
  shown for manual certificates; for self-signed certificates the certificate
  and key are displayed read-only.
- Let's Encrypt certificates and ACME state live in the database:
  certificates in `certificates`, the ACME account and challenge tokens in
  `acme_objects`. The old files under `/var/lib/bastion/certs/acme` are
  imported once on first start.
- Benefit: every worker can issue/renew certificates and answer any HTTP-01
  challenge without a shared filesystem; the file mirrors are an additional
  local copy.

## Expiry notifications

Bastion can warn about expiring certificates by email. Configure it under **Settings → Notifications**.

- **Global SMTP (superadmin):** server, port, encryption (STARTTLS, implicit TLS, none), username, password, sender, fallback recipients, default threshold and whether self-signed certificates are included.
- **Per tenant:** notifications on/off, up to 20 recipients, threshold **10–40 days** before expiry.
- **Fallback:** certificates without a tenant, or without tenant recipients, use the certificate email or the global fallback recipients.
- The check runs at startup and every **6 hours**; exactly one mail is sent per certificate and expiry date (deduplicated in `certificate_notices`).
- Self-signed certificates are excluded by default.
- **Send test** and **Check now** are available in the superadmin section.
- SMTP credentials live in the `system_settings` table (JSON); the API never returns the password.

## Admin certificate

Issue a Let's Encrypt certificate for the GUI domain under **Settings → GUI certificate**. Admin domains come from `server.admin_hosts`; local IPs and `localhost` are served by a self-signed bootstrap certificate so the GUI is reachable right after installation.

## Verify

```sh
echo | openssl s_client -servername app.example.com -connect 127.0.0.1:443 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates

echo | openssl s_client -servername app.example.com -connect 127.0.0.1:443 2>/dev/null \
  | openssl x509 -noout -text | grep -A1 'Subject Alternative Name'
```

## SNI matching

1. Exact SNI match (`app.example.com`)
2. Wildcard fallback (`*.example.com` matches `foo.example.com`)
3. Otherwise: admin/bootstrap certificate

A domain listed only as an `extra_domain` but missing from the certificate will not be covered. Re-issue after domain changes.

## Troubleshooting

| Problem | Cause / fix |
|---|---|
| `precheck` fails | DNS does not point to the server or port 80 is blocked |
| `no domains provided` | No valid public domain left |
| Browser shows the wrong certificate | SNI domain is not in the certificate; check SANs |
| Wildcard does not work | HTTP-01 does not support wildcards → manual upload |
| GUI unreachable after install | Accept the self-signed cert or set `server.admin_hosts` |

Next: [Access & MFA](https://github.com/Inboxes-CIG/Bastion/wiki/EN-Access-and-MFA)
