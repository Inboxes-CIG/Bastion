import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Button, Input, Select, Field, Toggle, Alert, Spinner, Badge, Textarea } from '../components/UI.jsx'
import { t } from '../i18n.js'

const RANGES = [
  { value: '1h', label: '1 Stunde' },
  { value: '24h', label: '24 Stunden' },
  { value: '7d', label: '7 Tage' },
  { value: '30d', label: '30 Tage' },
  { value: 'all', label: 'Alle' },
]

function fmtTime(v) {
  if (!v) return '—'
  try { return new Date(v).toLocaleString() } catch { return String(v) }
}

function actionVariant(a) {
  return a === 'block' ? 'red' : 'amber'
}

export default function WAF() {
  const [cfg, setCfg] = useState(null)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)
  const [tab, setTab] = useState('settings')

  const [filters, setFilters] = useState({ range: '24h', action: '', site: '', rule: '', ip: '', q: '' })
  const [audit, setAudit] = useState(null)
  const [offset, setOffset] = useState(0)
  const [auditMsg, setAuditMsg] = useState('')
  const [auditBusy, setAuditBusy] = useState(false)

  useEffect(() => {
    api('/waf/settings').then(d => setCfg(d.data)).catch(e => setMsg('Fehler: ' + e.message))
  }, [])

  const loadAudit = async (off = offset, f = filters) => {
    setAuditBusy(true); setAuditMsg('')
    try {
      const p = new URLSearchParams()
      p.set('range', f.range || '24h')
      p.set('limit', '100')
      p.set('offset', String(off))
      for (const k of ['action', 'site', 'rule', 'ip', 'q']) {
        if (f[k]) p.set(k, f[k])
      }
      const d = await api('/waf/audit?' + p.toString())
      setAudit(d.data)
    } catch (e) { setAuditMsg('Fehler: ' + e.message) } finally { setAuditBusy(false) }
  }

  useEffect(() => {
    if (tab === 'audit') loadAudit(offset, filters)
  }, [tab, offset, filters])

  const save = async () => {
    setMsg(''); setBusy(true)
    try {
      const body = {
        engine: cfg.engine,
        paranoia_level: Number(cfg.paranoia_level) || 1,
        anomaly_threshold: Number(cfg.anomaly_threshold) || 5,
        request_body_limit_kb: Number(cfg.request_body_limit_kb) || 128,
        disabled_rule_ids: cfg.disabled_rule_ids || '',
        custom_rules: cfg.custom_rules || '',
        audit_enabled: !!cfg.audit_enabled,
        audit_retention_days: Number(cfg.audit_retention_days) || 30,
      }
      const r = await api('/waf/settings', { method: 'PUT', body: JSON.stringify(body) })
      setCfg(r.data)
      setMsg(t('Gespeichert.'))
    } catch (e) { setMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  const clearAudit = async () => {
    if (!confirm(t('Gesamtes Coraza-Audit-Log löschen?'))) return
    setAuditMsg('')
    try {
      await api('/waf/audit', { method: 'DELETE' })
      setOffset(0)
      loadAudit(0, filters)
    } catch (e) { setAuditMsg('Fehler: ' + e.message) }
  }

  const setFilter = (k, v) => { setOffset(0); setFilters({ ...filters, [k]: v }) }
  const rows = audit?.items || []
  const total = audit?.total || 0

  if (!cfg) return msg ? <Alert variant="error">{msg}</Alert> : <Spinner />

  return (
    <div className="max-w-7xl space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold text-slate-800">{t('WAF')}</h2>
          <div className="text-sm text-slate-500">{t('WAF-Engine, Coraza/OWASP CRS und Audit-Log')}</div>
        </div>
      </div>

      <div className="flex flex-wrap gap-1 border-b border-slate-200">
        {[
          { id: 'settings', label: t('Einstellungen') },
          { id: 'audit', label: t('Audit-Log') },
        ].map(x => (
          <button key={x.id} onClick={() => setTab(x.id)}
            className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px transition-colors ${tab === x.id ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
            {x.label}
          </button>
        ))}
      </div>

      {tab === 'settings' && (
      <Card title={t('WAF-Engine')} subtitle={t('Regex-WAF (Standard) oder Coraza mit OWASP Core Rule Set')}>
        {cfg.engine === 'coraza' ? (
          cfg.engine_ready ? (
            <Alert variant="success">
              {t('Coraza {coraza} mit OWASP CRS {crs} ist geladen und einsatzbereit.', { coraza: cfg.coraza_version, crs: cfg.crs_version })}
            </Alert>
          ) : (
            <Alert variant="error">
              {t('Coraza ist nicht geladen:')} {cfg.engine_error || t('unbekannter Fehler')}
            </Alert>
          )
        ) : (
          <Alert variant="info">{t('Aktuell ist die eingebaute Regex-WAF aktiv (XSS, SQLi, LFI).')}</Alert>
        )}
        <div className="space-y-4 mt-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label={t('Engine')} hint={t('Gilt für alle Sites mit WAF-Modus ungleich „aus“, sofern an Site/Location nicht überschrieben.')}>
              <Select value={cfg.engine} onChange={e => setCfg({ ...cfg, engine: e.target.value })}>
                <option value="regex">{t('Regex-WAF (Standard)')}</option>
                <option value="coraza">{t('Coraza + OWASP CRS')}</option>
              </Select>
            </Field>
            <Field label={t('Paranoia-Level (Coraza)')} hint={t('1 = Standard, 4 = sehr strikt (hohe FALSE-Positive-Rate).')}>
              <Select value={cfg.paranoia_level || 1} onChange={e => setCfg({ ...cfg, paranoia_level: Number(e.target.value) })}>
                {[1, 2, 3, 4].map(n => <option key={n} value={n}>PL {n}</option>)}
              </Select>
            </Field>
            <Field label={t('Anomalie-Schwellwert')} hint={t('CRS blockiert, wenn der Inbound-Score diesen Wert erreicht.')}>
              <Input type="number" min="1" max="100" value={cfg.anomaly_threshold || 5} onChange={e => setCfg({ ...cfg, anomaly_threshold: Number(e.target.value) })} />
            </Field>
            <Field label={t('Request-Body-Limit (KB)')} hint={t('Maximaler Body-Anteil, den Coraza inspiziert (1–1048576 KB, max. 1 GB).')}>
              <Input type="number" min="1" max="1048576" value={cfg.request_body_limit_kb || 128} onChange={e => setCfg({ ...cfg, request_body_limit_kb: Number(e.target.value) })} />
            </Field>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 items-end">
            <Toggle checked={!!cfg.audit_enabled} onChange={v => setCfg({ ...cfg, audit_enabled: v })} label={t('Coraza-Audit-Log aktiv')} />
            <Field label={t('Audit-Aufbewahrung (Tage)')}>
              <Input type="number" min="1" max="365" value={cfg.audit_retention_days || 30} onChange={e => setCfg({ ...cfg, audit_retention_days: Number(e.target.value) })} />
            </Field>
          </div>
          <div className="border-t border-slate-100 pt-4 space-y-4">
            <div>
              <div className="text-sm font-semibold text-slate-800">{t('Eigene Coraza-Regeln')}</div>
              <div className="text-xs text-slate-500">{t('Globale Rule-ID-Ausnahmen und eigene SecRule-Direktiven für Coraza/OWASP CRS.')}</div>
            </div>
            <Field label={t('Rule-IDs deaktivieren')} hint={t('Kommagetrennt oder mit Leerzeichen, optional Bereiche wie 942100-942199. Wird als SecRuleRemoveById nach dem CRS angewendet.')}>
              <Input value={cfg.disabled_rule_ids || ''} onChange={e => setCfg({ ...cfg, disabled_rule_ids: e.target.value })} placeholder="942100, 942200-942299" />
            </Field>
            <Field label={t('Eigene Coraza-Direktiven (SecRule/SecAction)')} hint={t('Werden nach dem OWASP CRS geladen. Eigene Regeln brauchen eine eindeutige ID (z. B. 1000101) und für das Audit-Log ein severity. Ungültige Regeln werden beim Speichern abgelehnt.')}>
              <Textarea value={cfg.custom_rules || ''} onChange={e => setCfg({ ...cfg, custom_rules: e.target.value })} rows={10} spellCheck={false}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs font-mono text-slate-800 placeholder-slate-400 focus:outline-none focus:ring-2 focus:ring-indigo-500/30 focus:border-indigo-500 bg-white"
                placeholder={"# Eigene Regel (ID >= 1000000 empfohlen):\n# SecRule ARGS:foo \"@contains bar\" \"id:1000101,phase:2,deny,status:403,severity:'CRITICAL',msg:'Custom rule'\"\n\n# Site-spezifische Ausnahme per ctl:\n# SecRule REQUEST_HEADERS:Host \"@streq example.com\" \"id:1000102,phase:1,pass,nolog,ctl:ruleRemoveById=942100\""} />
            </Field>
            <Alert variant="info">
              {t('Die Regeln gelten global für alle Sites mit aktiver Coraza-Engine. Für site-spezifische Ausnahmen REQUEST_HEADERS:Host mit ctl:ruleRemoveById verwenden. Rule-IDs für CRS-Treffer stehen im Audit-Log.')}
            </Alert>
          </div>
          <Alert variant="info">
            {t('Audit-Einträge werden asynchron in der Tabelle waf_logs gespeichert und können Request-Pfade und Treffer-Daten enthalten. Das Audit-Log wird nur für Coraza-Treffer geschrieben; die Regex-WAF schreibt weiterhin nur ins Access-Log.')}
          </Alert>
          <div className="flex flex-wrap items-center gap-2">
            <Button onClick={save} disabled={busy}>{t('Speichern')}</Button>
            {msg && <span className={`text-sm ${msg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{msg}</span>}
          </div>
        </div>
      </Card>
      )}

      {tab === 'audit' && (
      <Card title={t('Coraza Audit-Log')} subtitle={t('Regel-Treffer des Coraza/OWASP-CRS-Moduls')}>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3 items-end">
          <Field label={t('Zeitraum')}>
            <Select value={filters.range} onChange={e => setFilter('range', e.target.value)}>
              {RANGES.map(r => <option key={r.value} value={r.value}>{t(r.label)}</option>)}
            </Select>
          </Field>
          <Field label={t('Aktion')}>
            <Select value={filters.action} onChange={e => setFilter('action', e.target.value)}>
              <option value="">{t('Alle')}</option>
              <option value="audit">{t('Audit')}</option>
              <option value="block">{t('Block')}</option>
            </Select>
          </Field>
          <Field label={t('Site')}>
            <Input value={filters.site} onChange={e => setFilter('site', e.target.value)} placeholder="example.com" />
          </Field>
          <Field label={t('Regel-ID')}>
            <Input value={filters.rule} onChange={e => setFilter('rule', e.target.value)} placeholder="942100" />
          </Field>
          <Field label={t('Client-IP')}>
            <Input value={filters.ip} onChange={e => setFilter('ip', e.target.value)} placeholder="203.0.113.1" />
          </Field>
          <Field label={t('Suche')}>
            <Input value={filters.q} onChange={e => setFilter('q', e.target.value)} placeholder={t('Pfad, Meldung, Daten')} />
          </Field>
        </div>
        <div className="flex flex-wrap items-center gap-2 mt-3">
          <Button variant="secondary" onClick={() => loadAudit(offset, filters)} disabled={auditBusy}>{t('Aktualisieren')}</Button>
          <Button variant="danger" onClick={clearAudit} disabled={auditBusy}>{t('Audit-Log leeren')}</Button>
          {auditMsg && <span className="text-sm text-red-600">{auditMsg}</span>}
          <span className="text-sm text-slate-500 ml-auto">{t('Gesamt:')} {total.toLocaleString()}</span>
        </div>

        <div className="mt-4 overflow-x-auto">
          {!audit ? <Spinner /> : (
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/70 text-left text-slate-600">
                  <th className="px-3 py-2 font-semibold whitespace-nowrap">Zeit</th>
                  <th className="px-3 py-2 font-semibold">Site</th>
                  <th className="px-3 py-2 font-semibold">Client</th>
                  <th className="px-3 py-2 font-semibold">Request</th>
                  <th className="px-3 py-2 font-semibold">Regel</th>
                  <th className="px-3 py-2 font-semibold">Meldung</th>
                  <th className="px-3 py-2 font-semibold">Schwere</th>
                  <th className="px-3 py-2 font-semibold">Aktion</th>
                  <th className="px-3 py-2 font-semibold">Status</th>
                </tr>
              </thead>
              <tbody>
                {rows.length === 0 && (
                  <tr><td colSpan="9" className="px-3 py-8 text-center text-slate-400">{t('Keine Audit-Einträge im Zeitraum.')}</td></tr>
                )}
                {rows.map(r => (
                  <tr key={r.id} className="border-b border-slate-100 align-top">
                    <td className="px-3 py-2 text-xs text-slate-500 whitespace-nowrap">{fmtTime(r.time)}</td>
                    <td className="px-3 py-2 text-xs text-slate-700">{r.domain || '—'}</td>
                    <td className="px-3 py-2 text-xs font-mono text-slate-700 whitespace-nowrap">
                      {r.client_ip || '—'}{r.country ? ` (${r.country})` : ''}
                    </td>
                    <td className="px-3 py-2 text-xs text-slate-600 max-w-[260px]">
                      <div className="font-mono">{r.method} {r.path}</div>
                    </td>
                    <td className="px-3 py-2 text-xs font-mono text-slate-700 whitespace-nowrap">{r.rule_id || '—'}</td>
                    <td className="px-3 py-2 text-xs text-slate-700 max-w-[320px]">
                      <div className="break-words" title={r.message}>{r.message || '—'}</div>
                      {r.data && <div className="text-[11px] text-slate-400 break-all" title={r.data}>{r.data}</div>}
                    </td>
                    <td className="px-3 py-2 text-xs text-slate-500 whitespace-nowrap">{r.severity || '—'}</td>
                    <td className="px-3 py-2 whitespace-nowrap"><Badge variant={actionVariant(r.action)}>{r.action || '—'}</Badge></td>
                    <td className="px-3 py-2 text-xs text-slate-500">{r.status || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
        <div className="flex items-center justify-between mt-3">
          <Button variant="secondary" size="sm" disabled={offset === 0 || auditBusy} onClick={() => setOffset(Math.max(0, offset - 100))}>{t('Zurück')}</Button>
          <span className="text-xs text-slate-500">
            {total > 0 ? `${offset + 1}–${Math.min(offset + 100, total)} / ${total}` : '0'}
          </span>
          <Button variant="secondary" size="sm" disabled={offset + 100 >= total || auditBusy} onClick={() => setOffset(offset + 100)}>{t('Weiter')}</Button>
        </div>
      </Card>
      )}
    </div>
  )
}
