import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Select, Field, Input, Alert, Spinner, Table, Badge, StatCard } from '../components/UI.jsx'
import { t } from '../i18n.js'

const RANGES = [
  { v: '1h', label: 'Letzte Stunde' },
  { v: '24h', label: 'Letzte 24 Stunden' },
  { v: '7d', label: 'Letzte 7 Tage' },
  { v: '30d', label: 'Letzte 30 Tage' },
]
const LIMITS = [10, 25, 50]
const CATEGORY_LABELS = { search: 'Suche', ai: 'KI', seo: 'SEO', social: 'Social', feed: 'Feeds', monitoring: 'Monitoring', security: 'Security', unknown: 'Unbekannt' }
const CATEGORY_VARIANTS = { search: 'green', ai: 'indigo', seo: 'amber', social: 'blue', feed: 'blue', monitoring: 'slate', security: 'red', unknown: 'slate' }

function fmtTime(v) {
  if (!v) return '—'
  return new Date(v).toLocaleString(undefined, { hour12: false })
}

export default function TopStats() {
  const [range, setRange] = useState('24h')
  const [site, setSite] = useState('')
  const [limit, setLimit] = useState(10)
  const [ipFilter, setIpFilter] = useState('')
  const [agentFilter, setAgentFilter] = useState('')
  const [sites, setSites] = useState([])
  const [data, setData] = useState(null)
  const [err, setErr] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    api('/sites').then(d => setSites(d.data || [])).catch(() => {})
  }, [])

  useEffect(() => {
    let alive = true
    const timer = setTimeout(() => {
      setLoading(true)
      const p = new URLSearchParams({ range, limit: String(limit) })
      if (site) p.set('site', site)
      if (ipFilter.trim()) p.set('ip', ipFilter.trim())
      if (agentFilter.trim()) p.set('agent', agentFilter.trim())
      api('/stats/top?' + p.toString())
        .then(d => { if (alive) { setData(d.data); setErr(''); setLoading(false) } })
        .catch(e => { if (alive) { setErr(e.message); setLoading(false) } })
    }, 250)
    return () => { alive = false; clearTimeout(timer) }
  }, [range, site, limit, ipFilter, agentFilter])

  const blocked = data?.blocked_ips || []
  const allowed = data?.allowed_ips || []
  const agents = data?.agents || []
  const bots = data?.bots || []

  return (
    <div className="space-y-4">
      <div className="flex flex-col xl:flex-row xl:items-end gap-3">
        <Field label={t('Zeitraum')} className="xl:w-56">
          <Select value={range} onChange={e => setRange(e.target.value)}>
            {RANGES.map(r => <option key={r.v} value={r.v}>{t(r.label)}</option>)}
          </Select>
        </Field>
        <Field label={t('Site')} className="xl:w-64">
          <Select value={site} onChange={e => setSite(e.target.value)}>
            <option value="">{t('Alle Sites')}</option>
            {sites.map(s => <option key={s.id} value={s.domain}>{s.domain}</option>)}
          </Select>
        </Field>
        <Field label={t('Limit')} className="xl:w-32">
          <Select value={String(limit)} onChange={e => setLimit(Number(e.target.value))}>
            {LIMITS.map(n => <option key={n} value={n}>{n}</option>)}
          </Select>
        </Field>
        <Field label={t('IP-Filter')} className="flex-1 min-w-[180px]">
          <Input value={ipFilter} onChange={e => setIpFilter(e.target.value)} placeholder={t('IP suchen...')} />
        </Field>
        <Field label={t('Agent/Bot-Filter')} className="flex-1 min-w-[180px]">
          <Input value={agentFilter} onChange={e => setAgentFilter(e.target.value)} placeholder={t('Agent oder Bot suchen...')} />
        </Field>
      </div>
      <div className="text-xs text-slate-400 -mt-2">{t('Access-Log-Auswertung, 30 s Cache.')}</div>

      {err && <Alert variant="error">{err}</Alert>}
      {!data && loading ? <Spinner /> : data && (
        <>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <StatCard label={t('Zugriffe')} value={(data.total || 0).toLocaleString()} icon="stats" accent="indigo" />
            <StatCard label={t('Blockiert')} value={(data.blocked || 0).toLocaleString()} icon="shield" accent="rose" />
            <StatCard label={t('Erlaubt')} value={(data.allowed || 0).toLocaleString()} icon="check" accent="emerald" />
          </div>

          <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
            <Card title={t('Top blockierte IPs')} subtitle={t('Nach Anzahl blockierter Anfragen')}>
              <Table columns={[t('IP'), t('Treffer'), t('Gründe'), t('Zuletzt gesehen')]} rows={blocked} empty={t('Keine Daten im Zeitraum.')} renderRow={x => (
                <tr key={x.ip} className="border-b border-slate-100">
                  <td className="px-4 py-2 font-mono text-xs text-slate-800">
                    {x.ip}
                    {x.country && <span className="ml-1 font-sans text-[11px] text-slate-500">({x.country})</span>}
                  </td>
                  <td className="px-4 py-2 text-sm font-medium">{x.count.toLocaleString()}</td>
                  <td className="px-4 py-2">
                    <div className="flex flex-wrap gap-1">
                      {Object.entries(x.reasons || {}).map(([r, n]) => <Badge key={r} variant="red">{r} · {n}</Badge>)}
                      {Object.keys(x.reasons || {}).length === 0 && <span className="text-xs text-slate-400">—</span>}
                    </div>
                  </td>
                  <td className="px-4 py-2 text-xs text-slate-500 whitespace-nowrap">{fmtTime(x.last_seen)}</td>
                </tr>
              )} />
            </Card>

            <Card title={t('Top erlaubte IPs')} subtitle={t('Nach Anzahl nicht blockierter Anfragen')}>
              <Table columns={[t('IP'), t('Treffer'), t('Zuletzt gesehen')]} rows={allowed} empty={t('Keine Daten im Zeitraum.')} renderRow={x => (
                <tr key={x.ip} className="border-b border-slate-100">
                  <td className="px-4 py-2 font-mono text-xs text-slate-800">{x.ip}</td>
                  <td className="px-4 py-2 text-sm font-medium">{x.count.toLocaleString()}</td>
                  <td className="px-4 py-2 text-xs text-slate-500 whitespace-nowrap">{fmtTime(x.last_seen)}</td>
                </tr>
              )} />
            </Card>
          </div>

          <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
            <Card title={t('Top Agents')} subtitle={t('Browser und Werkzeuge ohne Bot-Erkennung')}>
              <Table columns={[t('Agent'), t('Treffer'), t('Zuletzt gesehen')]} rows={agents} empty={t('Keine Daten im Zeitraum.')} renderRow={a => (
                <tr key={a.label} className="border-b border-slate-100">
                  <td className="px-4 py-2 text-sm text-slate-800 break-all">{a.label}</td>
                  <td className="px-4 py-2 text-sm font-medium">{a.count.toLocaleString()}</td>
                  <td className="px-4 py-2 text-xs text-slate-500 whitespace-nowrap">{fmtTime(a.last_seen)}</td>
                </tr>
              )} />
            </Card>

            <Card title={t('Top Bots')} subtitle={t('Bekannte Bots und unbekannte Bot-User-Agents')}>
              <Table columns={[t('Bot'), t('Kategorie'), t('Treffer'), t('Zuletzt gesehen')]} rows={bots} empty={t('Keine Daten im Zeitraum.')} renderRow={a => (
                <tr key={a.label} className="border-b border-slate-100">
                  <td className="px-4 py-2 text-sm text-slate-800 break-all">{a.label}</td>
                  <td className="px-4 py-2">
                    {a.category ? <Badge variant={CATEGORY_VARIANTS[a.category] || 'slate'}>{t(CATEGORY_LABELS[a.category] || a.category)}</Badge> : <span className="text-xs text-slate-400">—</span>}
                  </td>
                  <td className="px-4 py-2 text-sm font-medium">{a.count.toLocaleString()}</td>
                  <td className="px-4 py-2 text-xs text-slate-500 whitespace-nowrap">{fmtTime(a.last_seen)}</td>
                </tr>
              )} />
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
