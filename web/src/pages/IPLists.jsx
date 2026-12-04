import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { Card, Button, Input, Select, Field, Modal, Alert, Spinner, Toggle, Badge } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import { t } from '../i18n.js'

const TTLS = [
  { v: '0', label: 'unbegrenzt' },
  { v: '600', label: '10 Minuten' },
  { v: '3600', label: '1 Stunde' },
  { v: '86400', label: '24 Stunden' },
  { v: '604800', label: '7 Tage' },
]

function ListCard({ title, subtitle, kind, entries, onAdd, onEdit, onDelete }) {
  return (
    <Card title={title} subtitle={subtitle}>
      <div className="flex justify-end mb-1">
        <Button variant="secondary" onClick={() => onAdd(kind)}>
          <Icon name="plus" className="w-4 h-4" stroke /> {t('Hinzufügen')}
        </Button>
      </div>
      {entries.length === 0 ? (
        <div className="text-sm text-slate-400 py-6 text-center">{t('Noch keine Einträge.')}</div>
      ) : (
        <div className="divide-y divide-slate-100">
          {entries.map(e => (
            <div key={e.id} className="flex items-center justify-between py-2">
              <div>
                <div className="font-mono text-sm text-slate-800">
                  {e.value}
                  {e.source === 'auto_ban' && <span className="ml-2 text-[10px] uppercase text-rose-500">{t('auto')}</span>}
                </div>
                {(e.note || e.expires_at) && (
                  <div className="text-xs text-slate-400">
                    {e.note}
                    {e.expires_at && <span className="ml-1">· {t('läuft ab')} {new Date(e.expires_at).toLocaleString()}</span>}
                  </div>
                )}
              </div>
              <div className="flex items-center">
                <button onClick={() => onEdit(e)} className="p-1.5 text-slate-400 hover:text-indigo-600"><Icon name="edit" className="w-4 h-4" stroke /></button>
                <button onClick={() => onDelete(e.id)} className="p-1.5 text-slate-400 hover:text-red-600"><Icon name="trash" className="w-4 h-4" stroke /></button>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  )
}

export default function IPLists() {
  const [tab, setTab] = useState('lists')
  const [entries, setEntries] = useState(null)
  const [err, setErr] = useState('')
  const [modal, setModal] = useState(null)
  const [busy, setBusy] = useState(false)
  const [external, setExternal] = useState(null)
  const [extErr, setExtErr] = useState('')
  const [extBusy, setExtBusy] = useState('')

  const load = () => api('/iplist').then(d => setEntries(d.data || [])).catch(e => setErr(e.message))
  const loadExternal = () => api('/external-blocklists').then(d => setExternal(d.data || [])).catch(e => setExtErr(e.message))
  useEffect(() => { load(); loadExternal() }, [])

  const openAdd = (kind) => setModal({ kind, id: null, value: '', note: '', ttl: '0', err: '' })
  const openEdit = (e) => setModal({ kind: e.kind, id: e.id, value: e.value, note: e.note || '', ttl: 'keep', err: '' })
  const set = (patch) => setModal(m => ({ ...m, ...patch }))

  const save = async () => {
    if (!(modal.value || '').trim()) { set({ err: t('IP oder CIDR erforderlich') }); return }
    setBusy(true)
    try {
      const body = { kind: modal.kind, value: modal.value.trim(), note: modal.note }
      if (modal.ttl !== 'keep') body.ttl_seconds = Number(modal.ttl) || 0
      await api(modal.id ? '/iplist/' + modal.id : '/iplist', { method: modal.id ? 'PUT' : 'POST', body: JSON.stringify(body) })
      setModal(null)
      load()
    } catch (e) {
      set({ err: e.message })
    } finally {
      setBusy(false)
    }
  }

  const del = async (id) => {
    if (!confirm(t('Eintrag löschen?'))) return
    try { await api('/iplist/' + id, { method: 'DELETE' }); load() } catch (e) { setErr(e.message) }
  }

  const toggleExternal = async (row, enabled) => {
    setExtErr(''); setExtBusy(row.id)
    try {
      const d = await api('/external-blocklists/' + row.id, { method: 'PUT', body: JSON.stringify({ enabled }) })
      setExternal(list => (list || []).map(x => x.id === row.id ? d.data : x))
      if (enabled) setTimeout(loadExternal, 2500)
    } catch (e) { setExtErr(e.message) } finally { setExtBusy('') }
  }

  const refreshExternal = async (row) => {
    setExtErr(''); setExtBusy(row.id)
    try {
      await api('/external-blocklists/' + row.id + '/refresh', { method: 'POST' })
      setTimeout(loadExternal, 2500)
    } catch (e) { setExtErr(e.message) } finally { setExtBusy('') }
  }

  if (err) return <Alert variant="error">{err}</Alert>
  if (!entries) return <Spinner />

  const allow = entries.filter(e => e.kind === 'allow')
  const deny = entries.filter(e => e.kind === 'deny')
  const listName = (kind) => (kind === 'allow' ? t('Allowlist') : t('Blocklist'))

  return (
    <div className="space-y-4 max-w-6xl">
      <div className="flex flex-wrap gap-1 border-b border-slate-200">
        <button type="button" onClick={() => setTab('lists')}
          className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'lists' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
          {t('IP-Listen')}
        </button>
        <button type="button" onClick={() => setTab('external')}
          className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px ${tab === 'external' ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
          {t('Externe Blocklisten')}
        </button>
      </div>

      {tab === 'lists' && (<>
      <Alert variant="info">
        <b>{t('Allowlist')}</b> {t('überspringt CrowdSec- und GeoIP-Sperren (z.B. für dein Büro/VPN), aber NICHT den per-Site Login.')}
        <b> {t('Blocklist')}</b> {t('sperrt IPs sofort und ohne Rückmeldung – hat Vorrang vor der Allowlist.')}
        <div className="mt-1 text-xs text-slate-500">{t('Einträge können mit Ablauf hinterlegt werden; abgelaufene Sperren werden automatisch entfernt. Automatische 404-Sperren eskalieren: zuerst kurz, dann 24h, danach dauerhaft.')}</div>
      </Alert>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <ListCard title={t('Allowlist (Whitelist)')} subtitle={t('Immer erlaubte IPs / CIDRs')} kind="allow" entries={allow} onAdd={openAdd} onEdit={openEdit} onDelete={del} />
        <ListCard title={t('Blocklist (Blacklist)')} subtitle={t('Immer gesperrte IPs / CIDRs')} kind="deny" entries={deny} onAdd={openAdd} onEdit={openEdit} onDelete={del} />
      </div>
      </>)}

      {tab === 'external' && (
      <Card title={t('Externe Blocklisten')} subtitle={t('Remote IP-/CIDR-Feeds, standardmäßig deaktiviert.')}>
        <Alert variant="info">
          <b>!!</b> {t('bedeutet: Lizenz- bzw. Kommerz-Hinweis beachten. Die Erklärung steht direkt bei der Liste.')}
          <div className="mt-1 text-xs text-slate-500">{t('Manuelle Allowlist-Einträge überschreiben externe Feeds. Feeds werden im Hintergrund geladen; bei einem Fehler bleibt der letzte gültige Stand aktiv.')}</div>
        </Alert>
        {extErr && <div className="text-sm text-red-600 mt-3">{extErr}</div>}
        {!external ? <div className="py-4"><Spinner /></div> : external.length === 0 ? (
          <div className="text-sm text-slate-400 py-4">{t('Keine externen Blocklisten vorhanden.')}</div>
        ) : (
          <div className="divide-y divide-slate-100 mt-3">
            {external.map(x => (
              <div key={x.id} className="py-3 flex flex-col lg:flex-row lg:items-center gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-slate-800">{x.name}</span>
                    {x.warning && <span className="text-amber-600 font-bold" title={x.license_note}>!!</span>}
                    <Badge variant={x.enabled ? 'green' : 'slate'}>{x.enabled ? t('aktiv') : t('inaktiv')}</Badge>
                  </div>
                  <div className="text-xs text-slate-400 break-all">{x.url}</div>
                  <div className="text-xs text-slate-500 mt-1">
                    {x.entry_count || 0} {t('Einträge')} · {t('Letzter Sync')}: {x.last_sync_at ? new Date(x.last_sync_at).toLocaleString() : t('Noch nie')}
                  </div>
                  {x.warning && x.license_note && <div className="text-xs text-amber-700 mt-1">!! {x.license_note}</div>}
                  {x.last_error && <div className="text-xs text-red-600 mt-1">{t('Fehler')}: {x.last_error}</div>}
                </div>
                <div className="flex items-center gap-3 shrink-0">
                  <Toggle checked={!!x.enabled} onChange={v => toggleExternal(x, v)} label={x.enabled ? t('an') : t('aus')} />
                  <Button variant="secondary" onClick={() => refreshExternal(x)} disabled={extBusy === x.id}>
                    {extBusy === x.id ? '...' : t('Jetzt aktualisieren')}
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
      )}

      {modal && (
        <Modal open onClose={() => setModal(null)}
          title={(modal.id ? t('Eintrag bearbeiten') : t('Neuer Eintrag') + ' – ' + listName(modal.kind))}
          footer={<>
            <Button variant="secondary" onClick={() => setModal(null)}>{t('Abbrechen')}</Button>
            <Button onClick={save} disabled={busy}>{busy ? t('Speichern...') : t('Speichern')}</Button>
          </>}>
          <div className="space-y-4">
            {modal.err && <Alert variant="error">{modal.err}</Alert>}
            <Field label={t('IP oder CIDR')} hint={t('z. B. 203.0.113.5 oder 203.0.113.0/24')}>
              <Input value={modal.value} onChange={e => set({ value: e.target.value })} placeholder="203.0.113.5" autoFocus />
            </Field>
            <Field label={t('Notiz')}>
              <Input value={modal.note} onChange={e => set({ note: e.target.value })} placeholder={t('Grund, Kunde, System...')} />
            </Field>
            <Field label={t('Ablauf')} hint={t('Abgelaufene Einträge werden automatisch entfernt.')}>
              <Select value={modal.ttl} onChange={e => set({ ttl: e.target.value })}>
                {modal.id && <option value="keep">{t('unverändert')}</option>}
                {TTLS.map(o => <option key={o.v} value={o.v}>{t(o.label)}</option>)}
              </Select>
            </Field>
          </div>
        </Modal>
      )}
    </div>
  )
}
