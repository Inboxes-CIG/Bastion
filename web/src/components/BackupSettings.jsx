import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Alert, Spinner, Button, Input, Field, Badge, Toggle } from '../components/UI.jsx'
import { t } from '../i18n.js'

function fmtBytes(n) {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++ }
  return n.toFixed(1) + ' ' + u[i]
}

export default function BackupSettings() {
  const [cfg, setCfg] = useState(null)
  const [archives, setArchives] = useState([])
  const [dir, setDir] = useState('')
  const [workers, setWorkers] = useState([])
  const [current, setCurrent] = useState('')
  const [isMaster, setIsMaster] = useState(true)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false)

  const load = () => {
    api('/settings/backup').then(d => setCfg(d.data)).catch(() => {})
    api('/admin/backups').then(d => {
      setArchives(d.data.files || [])
      setDir(d.data.dir || '')
      setIsMaster(d.data.master !== false)
    }).catch(() => {})
    api('/admin/workers').then(d => { setWorkers(d.data.workers || []); setCurrent(d.data.current || '') }).catch(() => {})
  }
  useEffect(load, [])

  const save = async () => {
    setMsg(''); setBusy(true)
    try {
      const r = await api('/settings/backup', { method: 'PUT', body: JSON.stringify(cfg) })
      setCfg(r.data)
      setMsg(t('Gespeichert.'))
    } catch (e) { setMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  const runNow = async () => {
    setMsg(''); setBusy(true)
    try {
      await api('/admin/backups/run', { method: 'POST' })
      setMsg(t('Backup gestartet. Der Fortschritt erscheint nach Abschluss in der Liste.'))
      setTimeout(load, 4000)
    } catch (e) { setMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  return (
    <div className="space-y-6">
      <Card title={t('Backup-Zeitplan')} subtitle={t('Tägliche Sicherung von Datenbank und Konfiguration auf dem Master')}>
        {!cfg ? <Spinner /> : (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <Field label={t('Backup aktiviert')}>
                <div className="pt-2">
                  <Toggle checked={!!cfg.enabled} onChange={v => setCfg({ ...cfg, enabled: v })} label={cfg.enabled ? t('an') : t('aus')} />
                </div>
              </Field>
              <Field label={t('Täglich um')}>
                <Input type="time" value={cfg.time} onChange={e => setCfg({ ...cfg, time: e.target.value })} />
              </Field>
              <Field label={t('Aufbewahrung (Tage)')}>
                <Input type="number" min="1" max="365" value={cfg.keep_days} onChange={e => setCfg({ ...cfg, keep_days: Number(e.target.value) })} />
              </Field>
            </div>
            <div className="flex items-center gap-2 mt-4">
              <Button onClick={save} disabled={busy}>{t('Speichern')}</Button>
              {isMaster && <Button variant="secondary" onClick={runNow} disabled={busy}>{t('Jetzt sichern')}</Button>}
              {msg && <span className={msg.startsWith('Fehler') ? 'text-sm text-red-600' : 'text-sm text-emerald-600'}>{msg}</span>}
            </div>
            {!isMaster && <div className="mt-2 text-xs text-slate-400">{t('Backups laufen auf dem Master.')}</div>}
            <div className="mt-3 text-xs text-slate-400">
              {t('Der Cron-Job läuft auf dem Master und prüft die konfigurierte Zeit. Die Wiederherstellung erfolgt über die CLI:')}
              {' '}<code className="rounded bg-slate-100 px-1.5 py-0.5 font-mono">bastion backup restore &lt;datei&gt; --yes</code>
            </div>
          </>
        )}
      </Card>

      <Card title={t('Backup-Dateien')} subtitle={dir}>
        {archives.length === 0 ? <Alert variant="info">{t('Keine Backups vorhanden.')}</Alert> : (
          <div className="divide-y divide-slate-100">
            {archives.map(f => (
              <div key={f.name} className="flex items-center justify-between py-2">
                <span className="text-sm font-mono text-slate-700">{f.name}</span>
                <span className="text-xs text-slate-500">{fmtBytes(f.size)} · {new Date(f.modified).toLocaleString()}</span>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card title={t('Worker-Liste')} subtitle={t('Alle Instanzen, die dieselbe Datenbank nutzen')}>
        {workers.length === 0 ? <Alert variant="info">{t('Keine Worker registriert.')}</Alert> : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-xs uppercase text-slate-400">
                  <th className="py-2 pr-4">{t('Name')}</th>
                  <th className="py-2 pr-4">{t('Hostname')}</th>
                  <th className="py-2 pr-4">{t('IP')}</th>
                  <th className="py-2 pr-4">{t('Letzter Heartbeat')}</th>
                  <th className="py-2">{t('Status')}</th>
                </tr>
              </thead>
              <tbody>
                {workers.map(w => (
                  <tr key={w.id} className="border-t border-slate-100">
                    <td className="py-2 pr-4 font-medium text-slate-800">
                      {w.name} {w.current && <Badge variant="indigo">{t('Dieser Worker')}</Badge>}
                    </td>
                    <td className="py-2 pr-4 text-slate-600">{w.hostname}</td>
                    <td className="py-2 pr-4 text-slate-600">{w.ip || '—'}</td>
                    <td className="py-2 pr-4 text-slate-500">{w.last_heartbeat ? new Date(w.last_heartbeat).toLocaleString() : '—'}</td>
                    <td className="py-2">
                      <Badge variant={w.online ? 'green' : 'slate'}>{w.online ? t('Online') : t('Offline')}</Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}
