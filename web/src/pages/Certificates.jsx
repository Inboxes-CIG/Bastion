import { useEffect, useState } from 'react'
import { api, getUser, getToken } from '../api.js'
import { Card, Button, Input, Textarea, Select, Field, Modal, Table, Alert, EmptyState, Spinner, Badge, Toggle } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import { t } from '../i18n.js'

export default function Certificates() {
  const [items, setItems] = useState(null)
  const [tenants, setTenants] = useState([])
  const [err, setErr] = useState('')
  const [openUpload, setOpenUpload] = useState(false)
  const [form, setForm] = useState({ domain:'', cert_pem:'', key_pem:'', csr_pem:'', tenant_id:'' })
  const [openSelf, setOpenSelf] = useState(false)
  const [selfForm, setSelfForm] = useState({ domains:'', validity_days:365, key_type:'ec256', tenant_id:'' })
  const [editing, setEditing] = useState(null)
  const [editForm, setEditForm] = useState({ domain:'', tenant_id:'', auto_renew:false, cert_pem:'', key_pem:'', csr_pem:'' })
  const [msg, setMsg] = useState('')
  const [notice, setNotice] = useState('')

  const cu = getUser()
  const isSuper = cu?.role === 'superadmin'
  const myTenantId = isSuper ? '' : (cu?.tenant_id || '')

  const load = () => api('/certificates').then(d=>setItems(d.data||[])).catch(e=>setErr(e.message))
  useEffect(() => { load(); api('/tenants').then(d=>setTenants(d.data||[])).catch(()=>{}) }, [])

  const upload = async () => {
    try { await api('/certificates', { method:'POST', body: JSON.stringify({ ...form, tenant_id: isSuper ? form.tenant_id : myTenantId }) }); setOpenUpload(false); setForm({domain:'',cert_pem:'',key_pem:'',csr_pem:'',tenant_id:''}); setNotice(''); load() }
    catch(e) { setMsg(e.message) }
  }
  const del = async (id) => { if (!confirm(t('Zertifikat löschen?'))) return; await api('/certificates/'+id, { method:'DELETE' }); load() }
  const openEdit = (c) => {
    setMsg('')
    setEditing(c)
    setEditForm({ domain: c.domain, tenant_id: c.tenant_id, auto_renew: !!c.auto_renew, cert_pem: '', key_pem: '', csr_pem: '' })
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
      if (editForm.csr_pem.trim()) body.csr_pem = editForm.csr_pem
      await api('/certificates/'+editing.id, { method: 'PUT', body: JSON.stringify(body) })
      setEditing(null)
      load()
    } catch (e) { setMsg(e.message) }
  }

  const createSelfSigned = async () => {
    setMsg(''); setNotice('')
    const domains = selfForm.domains.split(/[\s,]+/).map(x=>x.trim()).filter(Boolean)
    if (domains.length === 0) { setMsg(t('Mindestens eine Domain angeben.')); return }
    try {
      const r = await api('/certificates/self-signed', { method:'POST', body: JSON.stringify({
        domains,
        validity_days: Number(selfForm.validity_days) || 365,
        key_type: selfForm.key_type,
        tenant_id: isSuper ? selfForm.tenant_id : myTenantId,
      }) })
      setOpenSelf(false)
      setSelfForm({ domains:'', validity_days:365, key_type:'ec256', tenant_id:'' })
      setNotice(t('Selbstsigniertes Zertifikat erstellt: {domain}', { domain: r.data.domain }))
      load()
    } catch (e) { setMsg(e.message) }
  }

  const downloadCSR = async (c) => {
    try {
      const token = getToken()
      const res = await fetch('/api/v1/certificates/'+c.id+'/csr', { headers: token ? { Authorization: 'Bearer ' + token } : {} })
      if (!res.ok) throw new Error('HTTP ' + res.status)
      const blob = await res.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = c.domain + '.csr'
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) { setMsg(e.message) }
  }

  const fmt = (d) => d ? new Date(d).toLocaleDateString() : '—'

  if (err) return <Alert variant="error">{err}</Alert>
  if (!items) return <Spinner />

  return (
    <div className="space-y-4 max-w-7xl">
      {msg && <Alert variant="error">{msg}</Alert>}
      {notice && <Alert variant="success">{notice}</Alert>}
      <Alert variant="info">{t("Let's Encrypt-Zertifikate werden pro Site unter Sites → Site → TLS & Zertifikat ausgestellt (inkl. aller Alias-Domains). Hier kannst du manuelle oder selbstsignierte Zertifikate anlegen.")}</Alert>
      <div className="flex flex-wrap gap-2 justify-end">
        <Button variant="secondary" onClick={()=>setOpenUpload(true)}><Icon name="plus" className="w-4 h-4" stroke /> {t('Zertifikat hochladen')}</Button>
        <Button variant="secondary" onClick={()=>{ setMsg(''); setNotice(''); setOpenSelf(true) }}><Icon name="certs" className="w-4 h-4" stroke /> {t('Selbstsigniert erstellen')}</Button>
      </div>
      <Card className="p-0">
        {items.length === 0 ? (
          <EmptyState icon="certs" title={t('Keine Zertifikate')} description={t("Lade ein Zertifikat hoch oder stelle eines über die Site-Konfiguration via Let's Encrypt aus.")} />
        ) : (
          <Table columns={[t('Domain'),'Issuer',t('Source'),t('Gültig bis'),'Auto-Renew','']} rows={items} renderRow={c=>(
            <tr key={c.id} className="border-b border-slate-100 hover:bg-slate-50">
              <td className="px-4 py-3 font-medium text-slate-800">{c.domain}</td>
              <td className="px-4 py-3 text-sm text-slate-600">{c.issuer || '—'}</td>
              <td className="px-4 py-3"><Badge variant={c.source==='letsencrypt'?'green':(c.source==='selfsigned'?'amber':'slate')}>{c.source}</Badge></td>
              <td className="px-4 py-3 text-sm text-slate-600">{fmt(c.not_after)}</td>
              <td className="px-4 py-3 text-sm">{c.auto_renew?t('Ja'):'—'}</td>
              <td className="px-4 py-3 text-right">
                {c.has_csr && <button onClick={()=>downloadCSR(c)} className="p-1.5 text-slate-400 hover:text-emerald-600" title={t('CSR herunterladen')}><Icon name="download" className="w-4 h-4" stroke /></button>}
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
          <Field label={t('CSR (optional, für spätere Verlängerung)')} hint={t('Wird nur aufbewahrt und nicht für TLS verwendet.')}>
            <Textarea value={form.csr_pem} onChange={e=>setForm({...form,csr_pem:e.target.value})} rows={4} placeholder="-----BEGIN CERTIFICATE REQUEST-----" />
          </Field>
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
              <Field label={t('CSR (optional, für spätere Verlängerung)')} hint={editing?.has_csr ? t('Ein CSR ist gespeichert. Leer lassen = unverändert.') : t('Wird nur aufbewahrt und nicht für TLS verwendet.')}>
                <Textarea value={editForm.csr_pem} onChange={e=>setEditForm({...editForm,csr_pem:e.target.value})} rows={4} placeholder="-----BEGIN CERTIFICATE REQUEST-----" />
              </Field>
            </>
          )}
        </div>
      </Modal>

      <Modal open={openSelf} onClose={()=>setOpenSelf(false)} title={t('Selbstsigniertes Zertifikat erstellen')}
        footer={<><Button variant="secondary" onClick={()=>setOpenSelf(false)}>{t('Abbrechen')}</Button><Button onClick={createSelfSigned}>{t('Erstellen')}</Button></>}>
        <div className="space-y-4">
          <Alert variant="warn">{t('Selbstsignierte Zertifikate werden von Browsern nicht vertrauenswürdig eingestuft. Nur für interne Tests oder Upstreams geeignet.')}</Alert>
          <Field label={t('Domains (eine pro Zeile oder mit Komma getrennt)')}>
            <Textarea value={selfForm.domains} onChange={e=>setSelfForm({...selfForm,domains:e.target.value})} rows={4} placeholder={'example.test\nwww.example.test'} />
          </Field>
          <div className="grid grid-cols-2 gap-4">
            <Field label={t('Gültigkeit (Tage)')}>
              <Input type="number" min="1" max="3650" value={selfForm.validity_days} onChange={e=>setSelfForm({...selfForm,validity_days:e.target.value})} />
            </Field>
            <Field label={t('Schlüsseltyp')}>
              <Select value={selfForm.key_type} onChange={e=>setSelfForm({...selfForm,key_type:e.target.value})}>
                <option value="ec256">ECDSA P-256</option>
                <option value="rsa2048">RSA 2048</option>
                <option value="rsa4096">RSA 4096</option>
              </Select>
            </Field>
          </div>
          <Field label={t('Tenant')}>
            {isSuper ? (
              <Select value={selfForm.tenant_id} onChange={e=>setSelfForm({...selfForm,tenant_id:e.target.value})}><option value="">—</option>{tenants.map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
            ) : (
              <Select value={myTenantId} disabled>{tenants.filter(tn=>tn.id===myTenantId).map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
            )}
          </Field>
        </div>
      </Modal>
    </div>
  )
}
