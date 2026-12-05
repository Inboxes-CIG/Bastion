import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Select, Field, Input, Alert, Spinner, Button } from '../components/UI.jsx'
import DomainList from '../components/DomainList.jsx'
import TopStats from '../components/TopStats.jsx'
import { t } from '../i18n.js'

const RANGES = [
  { v: '24h', label: 'Letzte 24 Stunden' },
  { v: '7d', label: 'Letzte 7 Tage' },
  { v: '30d', label: 'Letzte 30 Tage' },
  { v: 'all', label: 'Gesamt' },
]

const STATUS_ORDER = ['2xx', '3xx', '4xx', '5xx', 'other']
const PAGE_SIZE = 10

function Rows({ title, rows }) {
  if (!rows || rows.length === 0) return null
  return (
    <div className="mt-3">
      <div className="text-xs text-slate-500 mb-1">{title}</div>
      <div className="rounded-lg border border-slate-100 overflow-hidden">
        {rows.map(([label, value], i) => (
          <div key={label} className={`flex items-center justify-between px-2.5 py-1.5 text-xs ${i % 2 === 0 ? 'bg-white' : 'bg-slate-50'}`}>
            <span className="text-slate-600">{label}</span>
            <span className="font-mono text-slate-700">{value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export default function SiteStats() {
  const [tab, setTab] = useState('top')
  const [range, setRange] = useState('24h')
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const [data, setData] = useState(null)
  const [err, setErr] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    const timer = setTimeout(() => setQuery(q.trim()), 300)
    return () => clearTimeout(timer)
  }, [q])

  useEffect(() => {
    if (tab !== 'overview') return
    let alive = true
    setLoading(true)
    setErr('')
    const p = new URLSearchParams({
      range,
      page: String(page),
      limit: String(PAGE_SIZE),
    })
    if (query) p.set('q', query)
    api('/stats/sites?' + p.toString())
      .then(d => { if (alive) { setData(d.data); setLoading(false) } })
      .catch(e => { if (alive) { setErr(e.message); setLoading(false) } })
    return () => { alive = false }
  }, [tab, range, page, query])

  const changeRange = (v) => { setRange(v); setPage(1) }
  const changeQuery = (v) => { setQ(v); setPage(1) }

  const sites = data?.sites || []
  const total = data?.total || 0
  const totalPages = data?.total_pages || 0
  const currentPage = data?.page || page

  return (
    <div className="space-y-4 max-w-7xl">
      <div className="flex flex-wrap gap-1 border-b border-slate-200">
        <button type="button" onClick={() => setTab('top')}
          className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'top' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
          {t('Top-IPs & Agents')}
        </button>
        <button type="button" onClick={() => setTab('overview')}
          className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'overview' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
          {t('Übersicht')}
        </button>
      </div>

      {tab === 'top' ? <TopStats /> : (<>
        {err && <Alert variant="error">{err}</Alert>}
        <div className="flex flex-col sm:flex-row sm:items-end gap-3">
          <Field label={t('Zeitraum')} className="sm:w-64">
            <Select value={range} onChange={e => changeRange(e.target.value)}>
              {RANGES.map(r => <option key={r.v} value={r.v}>{t(r.label)}</option>)}
            </Select>
          </Field>
          <div className="flex-1" />
          {data && <div className="text-xs text-slate-400 pb-2.5">{total} {t('Sites')} · {t('Seite')} {currentPage}/{Math.max(totalPages, 1)}</div>}
          <Field label={t('Suche')} className="sm:w-80">
            <Input value={q} onChange={e => changeQuery(e.target.value)} placeholder={t('Site oder Alias-Domain suchen...')} />
          </Field>
        </div>
        <div className="text-xs text-slate-400 -mt-2">{t('Gesamt = gesamter Aufbewahrungszeitraum der Logs. Maximal 10 Sites pro Seite.')}</div>

        {!data && loading ? (
          <Spinner />
        ) : sites.length === 0 ? (
          <Card><div className="text-sm text-slate-400 py-8 text-center">{total === 0 && !query ? t('Keine Sites vorhanden.') : t('Keine Treffer für die Suche.')}</div></Card>
        ) : (
          <>
            <div className={`grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4 ${loading ? 'opacity-60' : ''}`}>
              {sites.map(s => {
                const statusRows = STATUS_ORDER.filter(k => s.by_status && s.by_status[k]).map(k => [k, s.by_status[k]])
                const reasonRows = Object.entries(s.by_reason || {}).sort((a, b) => b[1] - a[1])
                return (
                  <Card key={s.id}
                    title={<DomainList domain={s.domain} aliases={s.extra_domains||[]} />}
                    subtitle={(!s.extra_domains || s.extra_domains.length === 0) && s.total === 0 ? t('Keine Daten im Zeitraum.') : undefined}>
                    <div className="grid grid-cols-3 gap-2 mb-2">
                      <div className="rounded-lg bg-slate-50 p-2 text-center">
                        <div className="text-lg font-bold text-slate-800">{s.total}</div>
                        <div className="text-[11px] text-slate-500">{t('Zugriffe')}</div>
                      </div>
                      <div className="rounded-lg bg-rose-50 p-2 text-center">
                        <div className="text-lg font-bold text-rose-700">{s.blocked}</div>
                        <div className="text-[11px] text-slate-500">{t('Blockiert')}</div>
                      </div>
                      <div className="rounded-lg bg-amber-50 p-2 text-center">
                        <div className="text-lg font-bold text-amber-700">{s.block_rate}%</div>
                        <div className="text-[11px] text-slate-500">{t('Blockrate')}</div>
                      </div>
                    </div>

                    <Rows title={t('Status')} rows={statusRows} />
                    <Rows title={t('Blockgründe')} rows={reasonRows} />
                  </Card>
                )
              })}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
              <div className="text-xs text-slate-400">{t('Seite')} {currentPage} / {Math.max(totalPages, 1)} · {total} {t('Sites')}</div>
              <div className="flex gap-2">
                <Button variant="secondary" disabled={currentPage <= 1 || loading} onClick={() => setPage(p => Math.max(1, p - 1))}>{t('Zurück')}</Button>
                <Button variant="secondary" disabled={currentPage >= totalPages || loading} onClick={() => setPage(p => p + 1)}>{t('Weiter')}</Button>
              </div>
            </div>
          </>
        )}
      </>)}
    </div>
  )
}
