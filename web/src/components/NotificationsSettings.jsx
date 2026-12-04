import { useEffect, useState } from 'react'
import { api, getUser } from '../api.js'
import { Card, Button, Input, Select, Textarea, Field, Alert, Spinner, Toggle } from './UI.jsx'
import { t } from '../i18n.js'

function splitRecipients(s) {
  return (s || '').split(/[\s,;]+/).map(x => x.trim()).filter(Boolean)
}

export default function NotificationsSettings() {
  const user = getUser()
  const isSuper = user?.role === 'superadmin'
  const [globalCfg, setGlobalCfg] = useState(null)
  const [globalMsg, setGlobalMsg] = useState('')
  const [password, setPassword] = useState('')
  const [clearPassword, setClearPassword] = useState(false)
  const [testTo, setTestTo] = useState('')
  const [testMsg, setTestMsg] = useState('')
  const [tenants, setTenants] = useState([])
  const [tenantId, setTenantId] = useState('')
  const [tenantCfg, setTenantCfg] = useState(null)
  const [tenantMsg, setTenantMsg] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!isSuper) return
    api('/settings/notifications').then(d => {
      const c = d.data || {}
      setGlobalCfg({ ...c, _fallbackText: (c.fallback_recipients || []).join('\n') })
    }).catch(e => setGlobalMsg(e.message))
    api('/tenants').then(d => {
      const list = d.data || []
      setTenants(list)
      if (list.length) setTenantId(list[0].id)
    }).catch(() => {})
  }, [isSuper])

  useEffect(() => {
    if (isSuper && !tenantId) return
    const q = isSuper ? '?tenant_id=' + tenantId : ''
    api('/settings/notifications/tenant' + q).then(d => {
      const c = d.data || {}
      setTenantCfg({ ...c, _recipientsText: (c.notify_recipients || []).join('\n') })
    }).catch(e => setTenantMsg(e.message))
  }, [tenantId, isSuper])

  const saveGlobal = async () => {
    setGlobalMsg(''); setBusy(true)
    try {
      const body = { ...globalCfg, password, clear_password: clearPassword, fallback_recipients: splitRecipients(globalCfg._fallbackText) }
      delete body.has_password
      delete body._fallbackText
      const r = await api('/settings/notifications', { method: 'PUT', body: JSON.stringify(body) })
      const c = r.data || {}
      setGlobalCfg({ ...c, _fallbackText: (c.fallback_recipients || []).join('\n') })
      setPassword(''); setClearPassword(false); setGlobalMsg(t('Gespeichert.'))
    } catch (e) { setGlobalMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  const sendTest = async () => {
    setTestMsg(''); setBusy(true)
    try {
      await api('/settings/notifications/test', { method: 'POST', body: JSON.stringify({ to: testTo }) })
      setTestMsg(t('Testnachricht gesendet.'))
    } catch (e) { setTestMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  const checkNow = async () => {
    setTestMsg(''); setBusy(true)
    try {
      const r = await api('/settings/notifications/check', { method: 'POST' })
      setTestMsg(t('Prüfung: {sent} gesendet, {failed} fehlgeschlagen.', { sent: r.data.sent, failed: r.data.failed }))
    } catch (e) { setTestMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  const saveTenant = async () => {
    setTenantMsg(''); setBusy(true)
    try {
      const body = {
        notify_enabled: !!tenantCfg.notify_enabled,
        notify_recipients: splitRecipients(tenantCfg._recipientsText),
        notify_days_before: Number(tenantCfg.notify_days_before) || 30,
      }
      if (isSuper) body.tenant_id = tenantId
      const r = await api('/settings/notifications/tenant', { method: 'PUT', body: JSON.stringify(body) })
      const c = r.data || {}
      setTenantCfg({ ...c, _recipientsText: (c.notify_recipients || []).join('\n') })
      setTenantMsg(t('Gespeichert.'))
    } catch (e) { setTenantMsg('Fehler: ' + e.message) } finally { setBusy(false) }
  }

  return (
    <div className="space-y-6">
      {isSuper && (
        <Card title={t('SMTP-Server')} subtitle={t('Globale Einstellungen für Ablauf-Benachrichtigungen')}>
          {!globalCfg ? <Spinner /> : (
            <>
              <div className="space-y-4">
                <Toggle checked={!!globalCfg.enabled} onChange={v => setGlobalCfg({ ...globalCfg, enabled: v })} label={globalCfg.enabled ? t('Benachrichtigungen aktiv') : t('Benachrichtigungen aus')} />
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <Field label={t('SMTP-Server')} className="sm:col-span-2">
                    <Input value={globalCfg.host || ''} onChange={e => setGlobalCfg({ ...globalCfg, host: e.target.value })} placeholder="smtp.example.com" />
                  </Field>
                  <Field label={t('SMTP-Port')}>
                    <Input type="number" value={globalCfg.port || 587} onChange={e => setGlobalCfg({ ...globalCfg, port: Number(e.target.value) })} />
                  </Field>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <Field label={t('Verschlüsselung')}>
                    <Select value={globalCfg.tls || 'starttls'} onChange={e => setGlobalCfg({ ...globalCfg, tls: e.target.value })}>
                      <option value="starttls">STARTTLS</option>
                      <option value="tls">{t('Implizites TLS')}</option>
                      <option value="none">{t('Keine')}</option>
                    </Select>
                  </Field>
                  <Field label={t('Absender')}>
                    <Input value={globalCfg.from || ''} onChange={e => setGlobalCfg({ ...globalCfg, from: e.target.value })} placeholder="bastion@example.com" />
                  </Field>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <Field label={t('Benutzername')}>
                    <Input value={globalCfg.username || ''} onChange={e => setGlobalCfg({ ...globalCfg, username: e.target.value })} />
                  </Field>
                  <Field label={t('Passwort')} hint={globalCfg.has_password ? t('Ein Passwort ist gesetzt. Leer lassen = unverändert.') : undefined}>
                    <Input type="password" value={password} onChange={e => setPassword(e.target.value)} placeholder={globalCfg.has_password ? '••••••••' : ''} />
                  </Field>
                </div>
                <Toggle checked={clearPassword} onChange={setClearPassword} label={t('Passwort löschen')} />
                <Field label={t('Fallback-Empfänger')} hint={t('Eine pro Zeile oder mit Komma getrennt. Gilt für Zertifikate ohne Tenant.')}>
                  <Textarea value={globalCfg._fallbackText || ''} onChange={e => setGlobalCfg({ ...globalCfg, _fallbackText: e.target.value })} rows={3} />
                </Field>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 items-end">
                  <Field label={t('Standard-Schwelle (Tage)')} hint={t('10–40 Tage vor Ablauf für Zertifikate ohne Tenant.')}>
                    <Input type="number" min="10" max="40" value={globalCfg.default_days_before || 30} onChange={e => setGlobalCfg({ ...globalCfg, default_days_before: Number(e.target.value) })} />
                  </Field>
                  <Toggle checked={!!globalCfg.include_self_signed} onChange={v => setGlobalCfg({ ...globalCfg, include_self_signed: v })} label={t('Selbstsignierte Zertifikate einbeziehen')} />
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2 mt-4">
                <Button onClick={saveGlobal} disabled={busy}>{t('Speichern')}</Button>
                {globalMsg && <span className={`text-sm ${globalMsg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{globalMsg}</span>}
              </div>
              <div className="mt-4 pt-4 border-t border-slate-100 flex flex-wrap items-end gap-2">
                <Field label={t('Test-E-Mail an')} className="flex-1 min-w-[220px]">
                  <Input value={testTo} onChange={e => setTestTo(e.target.value)} placeholder="admin@example.com" />
                </Field>
                <Button variant="secondary" onClick={sendTest} disabled={busy}>{t('Test senden')}</Button>
                <Button variant="secondary" onClick={checkNow} disabled={busy}>{t('Jetzt prüfen')}</Button>
              </div>
              {testMsg && <div className={`text-sm mt-2 ${testMsg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{testMsg}</div>}
            </>
          )}
        </Card>
      )}

      <Card title={t('Benachrichtigungen pro Tenant')} subtitle={t('Empfänger und Schwelle für ablaufende Zertifikate')}>
        {isSuper && (
          <Field label={t('Tenant')} className="mb-4">
            <Select value={tenantId} onChange={e => setTenantId(e.target.value)}>
              {tenants.map(tn => <option key={tn.id} value={tn.id}>{tn.name}</option>)}
            </Select>
          </Field>
        )}
        {!tenantCfg ? <Spinner /> : (
          <>
            <Toggle checked={!!tenantCfg.notify_enabled} onChange={v => setTenantCfg({ ...tenantCfg, notify_enabled: v })} label={tenantCfg.notify_enabled ? t('Benachrichtigungen aktiv') : t('Benachrichtigungen aus')} />
            <Field label={t('Empfänger')} hint={t('Eine pro Zeile oder mit Komma getrennt, maximal 20.')} className="mt-4">
              <Textarea value={tenantCfg._recipientsText || ''} onChange={e => setTenantCfg({ ...tenantCfg, _recipientsText: e.target.value })} rows={4} placeholder="admin@example.com" />
            </Field>
            <Field label={t('Tage vor Ablauf')} hint={t('Erlaubt sind 10 bis 40 Tage.')} className="mt-4 max-w-xs">
              <Input type="number" min="10" max="40" value={tenantCfg.notify_days_before || 30} onChange={e => setTenantCfg({ ...tenantCfg, notify_days_before: Number(e.target.value) })} />
            </Field>
            <div className="flex flex-wrap items-center gap-2 mt-4">
              <Button onClick={saveTenant} disabled={busy}>{t('Speichern')}</Button>
              {tenantMsg && <span className={`text-sm ${tenantMsg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{tenantMsg}</span>}
            </div>
            {!isSuper && <div className="mt-3"><Alert variant="info">{t('SMTP-Server und Absender werden vom Superadmin global konfiguriert.')}</Alert></div>}
          </>
        )}
      </Card>
    </div>
  )
}
