import { useEffect, useState } from 'react'
import { api, getUser } from '../api.js'
import { Card, Button, Input, Textarea, Select, Field, Modal, Table, Alert, EmptyState, Spinner, Badge, Toggle } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import { t } from '../i18n.js'

export default function Certificates() {
  const [items, setItems] = useState(null)
  const [tenants, setTenants] = useState([])
  const [err, setErr] = useState('')
  const [openUpload, setOpenUpload] = useState(false)
  const [form, setForm] = useState({ domain:'', cert_pem:'', key_pem:'', tenant_id:'' })
  const [editing, setEditing] = useState(null)
  const [editForm, setEditForm] = useState({ domain:'', tenant_id:'', auto_renew:false, cert_pem:'', key_pem:'' })
  const [msg, setMsg] = useState('')

  const cu = getUser()
  const isSuper = cu?.role === 'superadmin'
  const myTenantId = isSuper ? '' : (cu?.tenant_id || '')

  const load = () => api('/certificates').then(d=>setItems(d.data||[])).catch(e=>setErr(e.message))
  useEffect(() => { load(); api('/tenants').then(d=>setTenants(d.data||[])).catch(()=>{}) }, [])

  const upload = async () => {
    try { await api('/certificates', { method:'POST', body: JSON.stringify({ ...form, tenant_id: isSuper ? form.tenant_id : myTenantId }) }); setOpenUpload(false); setForm({domain:'',cert_pem:'',key_pem:'',tenant_id:''}); load() }
    catch(e) { setMsg(e.message) }
  }
  const del = async (id) => { if (!confirm(t('Zertifikat löschen?'))) return; await api('/certificates/'+id, { method:'DELETE' }); load() }
  const openEdit = (c) => {
    setMsg('')
    setEditing(c)
    setEditForm({ domain: c.domain, tenant_id: c.tenant_id, auto_renew: !!c.auto_renew, cert_pem: '', key_pem: '' })
  }
  const saveEdit = async () => {
    try {
      if (!!editForm.cert_pem !== !!editForm.key_pem) {
        setMsg(t('Zertifikat und Schlüssel müssen gemeinsam angegeben werden.'))
        return
      }
      const body = {
        domain: editForm.domain,
        tenant_id: isSuper ? editForm.tenant_id : myTenantId,
        auto_renew: editForm.auto_renew,
      }
      if (editForm.cert_pem && editForm.key_pem) {
        body.cert_pem = editForm.cert_pem
        body.key_pem = editForm.key_pem
      }
      await api('/certificates/'+editing.id, { method: 'PUT', body: JSON.stringify(body) })
      setEditing(null)
      load()
    } catch (e) { setMsg(e.message) }
  }
  const fmt = (d) => d ? new Date(d).toLocaleDateString() : '—'

  if (err) return <Alert variant="error">{err}</Alert>
  if (!items) return <Spinner />

  return (
    <div className="space-y-4 max-w-7xl">
      {msg && <Alert variant="error">{msg}</Alert>}
      <Alert variant="info">{t("Let's Encrypt-Zertifikate werden pro Site unter Sites → Site → TLS & Zertifikat ausgestellt (inkl. aller Alias-Domains). Hier kannst du nur manuelle Zertifikate hochladen.")}</Alert>
      <div className="flex gap-2 justify-end">
        <Button variant="secondary" onClick={()=>setOpenUpload(true)}><Icon name="plus" className="w-4 h-4" stroke /> {t('Zertifikat hochladen')}</Button>
      </div>
      <Card className="p-0">
        {items.length === 0 ? (
          <EmptyState icon="certs" title={t('Keine Zertifikate')} description={t("Lade ein Zertifikat hoch oder stelle eines über die Site-Konfiguration via Let's Encrypt aus.")} />
        ) : (
          <Table columns={[t('Domain'),'Issuer',t('Source'),t('Gültig bis'),'Auto-Renew','']} rows={items} renderRow={c=>(
            <tr key={c.id} className="border-b border-slate-100 hover:bg-slate-50">
              <td className="px-4 py-3 font-medium text-slate-800">{c.domain}</td>
              <td className="px-4 py-3 text-sm text-slate-600">{c.issuer || '—'}</td>
              <td className="px-4 py-3"><Badge variant={c.source==='letsencrypt'?'green':'slate'}>{c.source}</Badge></td>
              <td className="px-4 py-3 text-sm text-slate-600">{fmt(c.not_after)}</td>
              <td className="px-4 py-3 text-sm">{c.auto_renew?t('Ja'):'—'}</td>
              <td className="px-4 py-3 text-right">
                <button onClick={()=>openEdit(c)} className="p-1.5 text-slate-400 hover:text-indigo-600" title={t('Zertifikat bearbeiten')}><Icon name="edit" className="w-4 h-4" stroke /></button>
                <button onClick={()=>del(c.id)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Zertifikat löschen')}><Icon name="trash" className="w-4 h-4" stroke /></button>
              </td>
            </tr>
          )} />
        )}
      </Card>

      <Modal open={openUpload} onClose={()=>setOpenUpload(false)} title={t('Zertifikat hochladen')}
        footer={<><Button variant="secondary" onClick={()=>setOpenUpload(false)}>{t('Abbrechen')}</Button><Button onClick={upload}>{t('Hochladen')}</Button></>}>
        <div className="space-y-4">
          <Field label={t('Domain')} hint={t('Primäre Domain (z. B. example.com). Alle SANs aus dem Zertifikat – auch Wildcards wie *.example.com – werden automatisch übernommen.')}><Input value={form.domain} onChange={e=>setForm({...form,domain:e.target.value})} /></Field>
          <Field label="Certificate PEM (inkl. Chain)"><Textarea value={form.cert_pem} onChange={e=>setForm({...form,cert_pem:e.target.value})} /></Field>
          <Field label="Private Key PEM"><Textarea value={form.key_pem} onChange={e=>setForm({...form,key_pem:e.target.value})} /></Field>
          <Field label={t('Tenant')}>
            {isSuper ? (
              <Select value={form.tenant_id} onChange={e=>setForm({...form,tenant_id:e.target.value})}><option value="">—</option>{tenants.map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
            ) : (
              <Select value={myTenantId} disabled>{tenants.filter(tn=>tn.id===myTenantId).map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
            )}
          </Field>
        </div>
      </Modal>

      <Modal open={!!editing} onClose={()=>setEditing(null)} title={t('Zertifikat bearbeiten')}
        footer={<><Button variant="secondary" onClick={()=>setEditing(null)}>{t('Abbrechen')}</Button><Button onClick={saveEdit}>{t('Speichern')}</Button></>}>
        <div className="space-y-4">
          <Field label={t('Domain')} hint={editing?.source==='letsencrypt' ? t('Bei Let\'s-Encrypt-Zertifikaten ist die Domain durch das Zertifikat vorgegeben.') : undefined}>
            <Input value={editForm.domain} onChange={e=>setEditForm({...editForm,domain:e.target.value})} disabled={editing?.source==='letsencrypt'} />
          </Field>
          <Field label={t('Tenant')}>
            {isSuper ? (
              <Select value={editForm.tenant_id} onChange={e=>setEditForm({...editForm,tenant_id:e.target.value})}>
                {tenants.map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}
              </Select>
            ) : (
              <Select value={myTenantId} disabled>{tenants.filter(tn=>tn.id===myTenantId).map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
            )}
          </Field>
          <Toggle checked={!!editForm.auto_renew} onChange={v=>setEditForm({...editForm,auto_renew:v})} label={t('Auto-Renew')} />
          {editing?.source === 'manual' && (
            <>
              <div className="text-xs text-slate-500">{t('Leer lassen = unverändert. Beide Felder ausfüllen, um Zertifikat und Schlüssel zu ersetzen.')}</div>
              <Field label={t('Zertifikat ersetzen (Certificate PEM)')}>
                <Textarea value={editForm.cert_pem} onChange={e=>setEditForm({...editForm,cert_pem:e.target.value})} rows={4} placeholder="-----BEGIN CERTIFICATE-----" />
              </Field>
              <Field label={t('Zertifikat ersetzen (Private Key PEM)')}>
                <Textarea value={editForm.key_pem} onChange={e=>setEditForm({...editForm,key_pem:e.target.value})} rows={4} placeholder="-----BEGIN PRIVATE KEY-----" />
              </Field>
            </>
          )}
        </div>
      </Modal>
    </div>
  )
}
