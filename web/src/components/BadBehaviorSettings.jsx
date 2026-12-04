import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Button, Input, Field, Toggle, Alert, Spinner } from './UI.jsx'
import { t } from '../i18n.js'

const STATUSES = [400, 401, 403, 404, 405, 406, 408, 409, 410, 411, 412, 413, 414, 415, 416, 417, 418, 421, 422, 423, 424, 426, 428, 431, 451]

export default function BadBehaviorSettings() {
  const [cfg, setCfg] = useState(null)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api('/settings/bad-behavior').then(d => setCfg(d.data)).catch(e => setMsg('Fehler: ' + e.message))
  }, [])

  const toggle = (s) => {
    const set = new Set(cfg.statuses || [])
    if (set.has(s)) set.delete(s)
    else set.add(s)
    setCfg({ ...cfg, statuses: STATUSES.filter(x => set.has(x)) })
  }

  const save = async () => {
    setMsg(''); setBusy(true)
    try {
      const r = await api('/settings/bad-behavior', { method: 'PUT', body: JSON.stringify(cfg) })
      setCfg(r.data); setMsg(t('Gespeichert.'))
    } catch (e) { setMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  if (!cfg) return msg ? <Alert variant="error">{msg}</Alert> : <Spinner />

  return (
    <Card title={t('Bad Behavior')} subtitle={t('Fehlerantworten pro IP zählen und automatisch sperren')}>
      <div className="space-y-4">
        <Toggle checked={!!cfg.enabled} onChange={v => setCfg({ ...cfg, enabled: v })} label={cfg.enabled ? t('Aktiv') : t('Aus')} />
        <Field label={t('Zählende Statuscodes')} hint={t('429, 444 und 5xx werden nie gezählt. Basic-Auth-401 zählt mit.')}>
          <div className="grid grid-cols-3 sm:grid-cols-5 gap-2">
            {STATUSES.map(s => (
              <label key={s} className="flex items-center gap-2 text-sm text-slate-700 rounded-lg border border-slate-200 px-3 py-2">
                <input type="checkbox" checked={(cfg.statuses || []).includes(s)} onChange={() => toggle(s)} />
                {s}
              </label>
            ))}
          </div>
        </Field>
        {(cfg.statuses || []).length === 0 && <Alert variant="warn">{t('Mindestens einen Statuscode auswählen.')}</Alert>}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field label={t('Schwelle (Treffer)')} hint={t('Anzahl gezählter Antworten pro IP im Zeitfenster.')}>
            <Input type="number" min="1" max="10000" value={cfg.threshold || 50} onChange={e => setCfg({ ...cfg, threshold: Number(e.target.value) })} />
          </Field>
          <Field label={t('Zeitfenster (Sekunden)')}>
            <Input type="number" min="1" max="86400" value={cfg.window_seconds || 600} onChange={e => setCfg({ ...cfg, window_seconds: Number(e.target.value) })} />
          </Field>
          <Field label={t('Erste Sperre')} hint={t('Dauerformat, z. B. 10m oder 1h.')}>
            <Input value={cfg.first_ban || '10m'} onChange={e => setCfg({ ...cfg, first_ban: e.target.value })} />
          </Field>
          <Field label={t('Zweite Sperre')} hint={t('Dauerformat, z. B. 24h oder 168h.')}>
            <Input value={cfg.second_ban || '24h'} onChange={e => setCfg({ ...cfg, second_ban: e.target.value })} />
          </Field>
        </div>
        <Alert variant="info">{t('Nach der Schwelle wird die IP gesperrt: Stufe 1, danach Stufe 2, danach dauerhaft. Die Sperre erscheint in der IP-Liste als auto_ban.')}</Alert>
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={save} disabled={busy}>{t('Speichern')}</Button>
          {msg && <span className={`text-sm ${msg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{msg}</span>}
        </div>
      </div>
    </Card>
  )
}
