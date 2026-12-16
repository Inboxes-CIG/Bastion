import { useEffect, useRef, useState } from 'react'
import { api, getUser } from '../api.js'
import { Card, Button, Input, Select, Badge, Spinner, Alert, EmptyState } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import LiveConsole from '../components/LiveConsole.jsx'
import { t } from '../i18n.js'

function statusVariant(code) {
  if (code >= 500) return 'red'
  if (code >= 400) return 'amber'
  if (code >= 300) return 'blue'
  return 'green'
}

// Older log lines only store "geoip"; show the country that triggered it.
function blockReason(e) {
  if (e.block_reason === 'geoip' && e.country) return `geoip (${e.country})`
  return e.block_reason
}

function clientLabel(ua) {
  if (!ua) return ''
  const known = [
    [/Googlebot|Google-InspectionTool|Storebot-Google/i, 'Googlebot'],
    [/bingbot/i, 'Bingbot'],
    [/DuckDuckBot/i, 'DuckDuckBot'],
    [/YandexBot/i, 'YandexBot'],
    [/Baiduspider/i, 'Baiduspider'],
    [/Applebot/i, 'Applebot'],
    [/facebookexternalhit|meta-externalagent|facebot|facebookbot/i, 'Meta'],
    [/AhrefsBot/i, 'AhrefsBot'],
    [/SemrushBot/i, 'SemrushBot'],
    [/MJ12bot/i, 'MJ12bot'],
    [/PetalBot/i, 'PetalBot'],
    [/Bytespider/i, 'Bytespider'],
    [/GPTBot|ChatGPT-User/i, 'OpenAI'],
    [/ClaudeBot|Claude-Web/i, 'ClaudeBot'],
    [/CCBot/i, 'CCBot'],
    [/curl\//i, 'curl'],
    [/Wget/i, 'Wget'],
    [/python-requests|python-urllib|aiohttp/i, 'Python'],
    [/Go-http-client/i, 'Go HTTP'],
    [/okhttp/i, 'OkHttp'],
    [/PostmanRuntime/i, 'Postman'],
  ]
  for (const [re, label] of known) {
    if (re.test(ua)) return label
  }
  if (/Edg\//i.test(ua)) return 'Edge'
  if (/OPR\/|Opera/i.test(ua)) return 'Opera'
  if (/Firefox\//i.test(ua)) return 'Firefox'
  if (/Chrome\//i.test(ua)) return 'Chrome'
  if (/Safari\//i.test(ua) && /Version\//i.test(ua)) return 'Safari'
  if (/bot|crawler|spider|slurp|scraper/i.test(ua)) {
    const m = ua.match(/([A-Za-z0-9_.-]*(?:bot|crawler|spider))[\/\s]/i)
    return m ? m[1].slice(0, 24) : 'Bot'
  }
  const short = ua.trim().replace(/\s+/g, ' ')
  return short.length > 32 ? short.slice(0, 32) + '…' : short
}

const STATUS_OPTIONS = ['200', '201', '204', '206', '301', '302', '304', '308', '400', '401', '403', '404', '408', '413', '421', '429', '444', '500', '502', '503']

function LogTabs({ tab, setTab, showConsole }) {
  return (
    <div className="flex flex-wrap gap-1 border-b border-slate-200">
      <button type="button" onClick={() => setTab('table')}
        className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'table' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
        {t('Tabelle')}
      </button>
      {showConsole && (
        <button type="button" onClick={() => setTab('console')}
          className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'console' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
          {t('Live-Konsole')}
        </button>
      )}
    </div>
  )
}

export default function Logs() {
  const [sites, setSites] = useState([])
  const [files, setFiles] = useState([])
  const [entries, setEntries] = useState(null)
  const [total, setTotal] = useState(0)
  const [err, setErr] = useState('')
  const [site, setSite] = useState('')
  const [worker, setWorker] = useState('')
  const [workers, setWorkers] = useState([])
  const [file, setFile] = useState('')
  const [blocked, setBlocked] = useState('')
  const [status, setStatus] = useState('')
  const [reason, setReason] = useState('')
  const [q, setQ] = useState('')
  const [live, setLive] = useState(true)
  const [tab, setTab] = useState('table')
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(100)
  const timer = useRef(null)

  const isSuper = getUser()?.role === 'superadmin'
  const pages = Math.max(1, Math.ceil(total / pageSize))

  useEffect(() => {
    api('/sites').then(d=>setSites(d.data||[])).catch(()=>{})
    api('/logs/files').then(d=>setFiles(d.data||[])).catch(()=>{})
    api('/logs/workers').then(d=>setWorkers(d.data||[])).catch(()=>{})
  }, [])

  const load = () => {
    const p = new URLSearchParams()
    if (site) p.set('site', site)
    if (blocked) p.set('blocked', blocked)
    if (status) p.set('status', status)
    if (reason) p.set('reason', reason)
    if (q) p.set('q', q)
    if (worker) p.set('worker', worker)
    if (file) p.set('file', file)
    p.set('limit', String(pageSize))
    p.set('offset', String(page * pageSize))
    api('/logs?'+p.toString(), { meta: true })
      .then(r => { setEntries(r.data||[]); setTotal(r.total||0) })
      .catch(e=>setErr(e.message))
  }

  useEffect(() => {
    load()
    if (timer.current) clearInterval(timer.current)
    if (tab === 'table' && live && page === 0 && !file) timer.current = setInterval(load, 5000)
    return () => timer.current && clearInterval(timer.current)
  }, [site, worker, blocked, status, reason, q, live, file, page, pageSize, tab])

  const refreshFiles = () => api('/logs/files').then(d=>setFiles(d.data||[])).catch(()=>{})
  const fmtTime = (value) => new Date(value).toLocaleString(undefined, { hour12: false })

  const setFilter = (setter, value) => { setter(value); setPage(0) }

  if (tab === 'console' && isSuper) {
    return (
      <div className="space-y-4 max-w-7xl">
        <LogTabs tab={tab} setTab={setTab} showConsole={isSuper} />
        <LiveConsole />
      </div>
    )
  }

  return (
    <div className="space-y-4 max-w-7xl">
      <LogTabs tab={tab} setTab={setTab} showConsole={isSuper} />
      {err && <Alert variant="error">{err}</Alert>}

      <div className="flex flex-col xl:flex-row xl:items-end gap-3">
        <div className="flex-1 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-7 gap-3">
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Datei')}</label>
            <Select value={file} onChange={e=>{ setFilter(setFile, e.target.value); refreshFiles() }}>
              <option value="">{t('Live (Speicher)')}</option>
              {files.map(f=><option key={f.name} value={f.name}>{f.name.replace('access-','').replace('.jsonl','')}</option>)}
            </Select>
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Site')}</label>
            <Select value={site} onChange={e=>setFilter(setSite, e.target.value)}>
              <option value="">{t('Alle Sites')}</option>
              {isSuper && (
                <>
                  <option value="(admin)">{t('(admin - GUI)')}</option>
                  <option value="(unknown)">{t('(unknown – fremde Hosts)')}</option>
                </>
              )}
              {sites.map(s=><option key={s.id} value={s.domain}>{s.domain}</option>)}
            </Select>
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Worker')}</label>
            <Select value={worker} onChange={e=>setFilter(setWorker, e.target.value)}>
              <option value="">{t('Alle Worker')}</option>
              {workers.map(w=><option key={w} value={w}>{w}</option>)}
            </Select>
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Typ')}</label>
            <Select value={blocked} onChange={e=>setFilter(setBlocked, e.target.value)}>
              <option value="">{t('Alle')}</option>
              <option value="true">{t('Nur geblockt')}</option>
              <option value="false">{t('Nur erlaubt')}</option>
            </Select>
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Status')}</label>
            <Select value={status} onChange={e=>setFilter(setStatus, e.target.value)}>
              <option value="">{t('Alle')}</option>
              {STATUS_OPTIONS.map(s=><option key={s} value={s}>{s}</option>)}
            </Select>
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Blockgrund')}</label>
            <Input value={reason} onChange={e=>setFilter(setReason, e.target.value)} placeholder={t('z. B. crowdsec, geoip')} />
          </div>
          <div>
            <label className="text-xs text-slate-500 mb-1 block">{t('Suche')}</label>
            <Input value={q} onChange={e=>setFilter(setQ, e.target.value)} placeholder={t('IP, Pfad, Host...')} />
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Button variant={live ? 'success' : 'secondary'} onClick={()=>setLive(!live)}>
            <span className={`w-2 h-2 rounded-full ${live?'bg-white':'bg-slate-400'}`}></span> {live ? 'Live' : t('Pausiert')}
          </Button>
          <Button variant="secondary" onClick={load}><Icon name="refresh" className="w-4 h-4" stroke /> {t('Refresh')}</Button>
        </div>
      </div>

      <Card className="p-0">
        {entries === null ? <Spinner /> : entries.length === 0 ? (
          <EmptyState icon="clock" title={t('Keine Log-Einträge')} description={total > 0 ? t('Keine Einträge auf dieser Seite.') : t('Sobald Traffic über den Proxy läuft, erscheinen hier Einträge.')} />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/70 text-left text-slate-600">
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">
                    <div>{t('Zeit')}</div>
                    <div className="text-[10px] font-normal uppercase tracking-wide text-slate-400">{t('Worker')}</div>
                  </th>
                  <th className="px-3 py-2.5 font-semibold">Host / {t('Site')}</th>
                  <th className="px-3 py-2.5 font-semibold">
                    <div>Client IP</div>
                    <div className="text-[10px] font-normal uppercase tracking-wide text-slate-400">{t('Agent')}</div>
                  </th>
                  <th className="px-3 py-2.5 font-semibold">
                    <div>{t('Methode')}</div>
                    <div className="text-[10px] font-normal uppercase tracking-wide text-slate-400">{t('Pfad')}</div>
                  </th>
                  <th className="px-3 py-2.5 font-semibold">
                    <div>{t('Status')}</div>
                    <div className="text-[10px] font-normal uppercase tracking-wide text-slate-400">{t('Blockgrund')}</div>
                  </th>
                  <th className="px-3 py-2.5 font-semibold text-right">{t('Dauer')}</th>
                </tr>
              </thead>
              <tbody>
                {entries.map((e, i) => (
                  <tr key={e.time + '|' + e.client_ip + '|' + i} className={`border-b border-slate-100 ${e.blocked ? 'bg-rose-50/40' : 'hover:bg-slate-50'}`}>
                    <td className="px-3 py-2 text-slate-500 whitespace-nowrap text-xs align-top">
                      <div>{fmtTime(e.time)}</div>
                      <div className="text-[11px] text-slate-400">{e.worker || '-'}</div>
                    </td>
                    <td className="px-3 py-2 align-top">
                      <div className="font-medium text-slate-800">{e.domain || e.host || '-'}{e.admin && <span className="ml-1 text-[10px] uppercase text-indigo-500">admin</span>}</div>
                      {e.domain && e.host && e.domain !== e.host && <div className="text-xs text-slate-400">{e.host}</div>}
                    </td>
                    <td className="px-3 py-2 align-top">
                      <div className="font-mono text-xs text-slate-600">{e.client_ip}</div>
                      <div className="text-[11px] text-slate-400 truncate max-w-[240px]" title={e.user_agent || ''}>{e.agent_label || clientLabel(e.user_agent) || '-'}</div>
                    </td>
                    <td className="px-3 py-2 align-top">
                      <div className="text-xs font-medium text-slate-700">{e.method}</div>
                      <div className="text-slate-600 max-w-xs truncate" title={e.path}>{e.path}</div>
                    </td>
                    <td className="px-3 py-2 align-top">
                      <div><Badge variant={statusVariant(e.status)}>{e.status}</Badge></div>
                      <div className="mt-1 text-[11px]">
                        {e.blocked ? <span className="text-rose-600">{blockReason(e) || t('blocked')}</span> : (/^(waf_|filter:)/.test(e.block_reason||'') ? <span className="text-amber-600">{e.block_reason}</span> : <span className="text-slate-300">-</span>)}
                      </div>
                    </td>
                    <td className="px-3 py-2 text-right text-xs text-slate-500 align-top whitespace-nowrap">{e.duration_ms} ms</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {entries !== null && (
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 px-3 py-3 border-t border-slate-100">
            <div className="text-xs text-slate-500">
              {total === 0 ? `0 ${t('Einträge')}` : `${page*pageSize+1}–${Math.min((page+1)*pageSize, total)} ${t('von')} ${total.toLocaleString()} ${t('Einträge')}`}
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-slate-500">{t('Pro Seite')}</span>
              <Select value={pageSize} onChange={e=>{ setPageSize(Number(e.target.value)); setPage(0) }}>
                {[50, 100, 200, 500].map(n=><option key={n} value={n}>{n}</option>)}
              </Select>
              <Button variant="secondary" disabled={page === 0} onClick={()=>setPage(0)} title={t('Erste Seite')}>«</Button>
              <Button variant="secondary" disabled={page === 0} onClick={()=>setPage(p=>Math.max(0, p-1))}>{t('Zurück')}</Button>
              <span className="text-sm text-slate-600 whitespace-nowrap">{t('Seite')} {page+1} / {pages}</span>
              <Button variant="secondary" disabled={page+1 >= pages} onClick={()=>setPage(p=>p+1)}>{t('Weiter')}</Button>
              <Button variant="secondary" disabled={page+1 >= pages} onClick={()=>setPage(pages-1)} title={t('Letzte Seite')}>»</Button>
            </div>
          </div>
        )}
      </Card>
      <div className="text-xs text-slate-400">
        {t('Persistente Logs:')} <code className="font-mono">/var/lib/bastion/logs/access-YYYY-MM-DD.jsonl</code> ({t('tägliche Rotation, JSON Lines')}).
        {t('Live-Ansicht ist ein In-Memory-Puffer (letzte 10.000 Einträge).')}
      </div>
    </div>
  )
}
