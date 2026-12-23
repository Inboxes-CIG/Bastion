import { useEffect, useState } from 'react'
import { api, getUser, getToken } from '../api.js'
import { Card, Button, Input, Textarea, Select, Field, Modal, Table, Alert, EmptyState, Spinner, Badge, Toggle } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import { t } from '../i18n.js'

const emptyProviderForm = { name: '', directory_url: '', profile: '', validity_days: 0, renew_before_days: 0, eab_enabled: false, eab_key_id: '', eab_hmac: '', email: '', enabled: true }

export default function Certificates() {
  const [items, setItems] = useState(null)
  const [tab, setTab] = useState('certs')
  const [tenants, setTenants] = useState([])
  const [providers, setProviders] = useState([])
  const [err, setErr] = useState('')
  const [openUpload, setOpenUpload] = useState(false)
  const [form, setForm] = useState({ domain:'', cert_pem:'', key_pem:'', csr_pem:'', tenant_id:'' })
  const [openSelf, setOpenSelf] = useState(false)
  const [selfForm, setSelfForm] = useState({ domains:'', validity_days:365, key_type:'ec256', tenant_id:'' })
  const [editing, setEditing] = useState(null)
  const [editLoading, setEditLoading] = useState(false)
  const [editOriginal, setEditOriginal] = useState({ cert_pem:'', key_pem:'', csr_pem:'' })
  const [editForm, setEditForm] = useState({ domain:'', tenant_id:'', auto_renew:false, cert_pem:'', key_pem:'', csr_pem:'' })
  const [msg, setMsg] = useState('')
  const [notice, setNotice] = useState('')

  const [openACME, setOpenACME] = useState(false)
  const [acmeForm, setAcmeForm] = useState({ provider_id: 'letsencrypt', domains: '', email: '', tenant_id: '' })
  const [acmeBusy, setAcmeBusy] = useState(false)

  const [openProv, setOpenProv] = useState(false)
  const [provEditing, setProvEditing] = useState(null)
  const [provForm, setProvForm] = useState(emptyProviderForm)
  const [provMsg, setProvMsg] = useState('')
  const [provBusy, setProvBusy] = useState(false)
  const [provTestMsg, setProvTestMsg] = useState('')

  const cu = getUser()
  const isSuper = cu?.role === 'superadmin'
  const myTenantId = isSuper ? '' : (cu?.tenant_id || '')

  const load = () => api('/certificates').then(d=>setItems(d.data||[])).catch(e=>setErr(e.message))
  const loadProviders = () => api('/acme/providers').then(d=>setProviders(d.data||[])).catch(()=>{})
  useEffect(() => { load(); loadProviders(); api('/tenants').then(d=>setTenants(d.data||[])).catch(()=>{}) }, [])

  const activeProviders = providers.filter(p => p.enabled !== false)
  const isACMECert = (c) => c && (c.source === 'letsencrypt' || c.source === 'acme')
  const providerLabel = (c) => {
    if (!c) return '—'
    if (c.source === 'letsencrypt') return "Let's Encrypt"
    if (c.source === 'acme') return providers.find(p => p.id === c.acme_provider_id)?.name || t('Unbekannt')
    return '—'
  }

  const upload = async () => {
    try { await api('/certificates', { method:'POST', body: JSON.stringify({ ...form, tenant_id: isSuper ? form.tenant_id : myTenantId }) }); setOpenUpload(false); setForm({domain:'',cert_pem:'',key_pem:'',csr_pem:'',tenant_id:''}); setNotice(''); load() }
    catch(e) { setMsg(e.message) }
  }
  const del = async (id) => { if (!confirm(t('Zertifikat löschen?'))) return; await api('/certificates/'+id, { method:'DELETE' }); load() }
  const openEdit = async (c) => {
    setMsg('')
    setEditing(c)
    setEditLoading(true)
    setEditOriginal({ cert_pem: '', key_pem: '', csr_pem: '' })
    setEditForm({ domain: c.domain, tenant_id: c.tenant_id, auto_renew: !!c.auto_renew, cert_pem: '', key_pem: '', csr_pem: '' })
    try {
      const d = await api('/certificates/'+c.id)
      const full = { ...c, ...(d.data || {}) }
      const certPem = full.cert_pem || ''
      const keyPem = full.key_pem || ''
      const csrPem = full.csr_pem || ''
      setEditing(full)
      setEditForm({ domain: full.domain, tenant_id: full.tenant_id, auto_renew: !!full.auto_renew, cert_pem: certPem, key_pem: keyPem, csr_pem: csrPem })
      setEditOriginal({ cert_pem: certPem, key_pem: keyPem, csr_pem: csrPem })
    } catch (e) { setMsg(e.message) } finally { setEditLoading(false) }
  }
  const saveEdit = async () => {
    try {
      const certChanged = editForm.cert_pem.trim() !== editOriginal.cert_pem.trim()
      const keyChanged = editForm.key_pem.trim() !== editOriginal.key_pem.trim()
      const pairChanged = editing?.source === 'manual' && (certChanged || keyChanged)
      if (pairChanged && (!editForm.cert_pem.trim() || !editForm.key_pem.trim())) {
        setMsg(t('Zertifikat und Schlüssel müssen gemeinsam angegeben werden.'))
        return
      }
      const body = {
        domain: editForm.domain,
        tenant_id: isSuper ? editForm.tenant_id : myTenantId,
        auto_renew: editing?.source === 'letsencrypt' ? true : editForm.auto_renew,
      }
      if (pairChanged) {
        body.cert_pem = editForm.cert_pem
        body.key_pem = editForm.key_pem
      }
      if (editing?.source === 'manual' && editForm.csr_pem.trim() !== editOriginal.csr_pem.trim()) {
        body.csr_pem = editForm.csr_pem
      }
      await api('/certificates/'+editing.id, { method: 'PUT', body: JSON.stringify(body) })
      setEditing(null)
      load()
    } catch (e) { setMsg(e.message) }
  }

  const openACMECreate = () => {
    setMsg(''); setNotice('')
    setAcmeForm({ provider_id: 'letsencrypt', domains: '', email: '', tenant_id: isSuper ? '' : myTenantId })
    setOpenACME(true)
  }
  const issueACME = async () => {
    setMsg(''); setNotice(''); setAcmeBusy(true)
    try {
      const domains = acmeForm.domains.split(/[\s,]+/).map(x=>x.trim()).filter(Boolean)
      if (domains.length === 0) { setMsg(t('Mindestens eine Domain angeben.')); setAcmeBusy(false); return }
      await api('/certificates/issue', { method:'POST', body: JSON.stringify({
        domains,
        email: acmeForm.email,
        tenant_id: isSuper ? acmeForm.tenant_id : myTenantId,
        acme_provider_id: acmeForm.provider_id || 'letsencrypt',
        mode: 'combined',
      }) })
      setOpenACME(false)
      setNotice(t('ACME-Zertifikat ausgestellt.'))
      load()
    } catch (e) { setMsg(e.message) } finally { setAcmeBusy(false) }
  }

  const openNewProv = () => {
    setProvEditing(null); setProvForm(emptyProviderForm); setProvMsg(''); setProvTestMsg(''); setOpenProv(true)
  }
  const openEditProv = (p) => {
    setProvEditing(p)
    setProvForm({
      name: p.name || '', directory_url: p.directory_url || '',
      profile: p.profile || '', validity_days: Number(p.validity_days) || 0,
      renew_before_days: Number(p.renew_before_days) || 0,
      eab_enabled: !!p.eab_enabled, eab_key_id: p.eab_key_id || '', eab_hmac: '',
      email: p.email || '', enabled: p.enabled !== false,
    })
    setProvMsg(''); setProvTestMsg(''); setOpenProv(true)
  }
  const saveProv = async () => {
    setProvMsg(''); setProvBusy(true)
    try {
      const body = { ...provForm, validity_days: Number(provForm.validity_days) || 0, renew_before_days: Number(provForm.renew_before_days) || 0, eab_hmac: provForm.eab_enabled ? (provForm.eab_hmac || '') : '' }
      if (!body.eab_enabled) body.eab_key_id = ''
      if (provEditing) await api('/acme/providers/'+provEditing.id, { method:'PUT', body: JSON.stringify(body) })
      else await api('/acme/providers', { method:'POST', body: JSON.stringify(body) })
      setOpenProv(false)
      setNotice(t('ACME-Anbieter gespeichert.'))
      loadProviders()
    } catch (e) { setProvMsg(e.message) } finally { setProvBusy(false) }
  }
  const delProv = async (p) => {
    if (!confirm(t('ACME-Anbieter löschen?'))) return
    setProvMsg('')
    try {
      await api('/acme/providers/'+p.id, { method:'DELETE' })
      loadProviders()
    } catch (e) { setProvMsg(e.message); setNotice('') }
  }
  const testProv = async () => {
    setProvTestMsg('')
    try {
      await api('/acme/providers/test', { method:'POST', body: JSON.stringify({ directory_url: provForm.directory_url }) })
      setProvTestMsg(t('ACME-Verzeichnis erreichbar und gültig.'))
    } catch (e) { setProvTestMsg('Fehler: ' + e.message) }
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
      <div className="flex flex-wrap gap-1 border-b border-slate-200">
        {[
          { id: 'certs', label: t('Zertifikate') },
          ...(isSuper ? [{ id: 'providers', label: t('ACME-Anbieter') }] : []),
        ].map(x => (
          <button key={x.id} onClick={() => setTab(x.id)}
            className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px transition-colors ${tab === x.id ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
            {x.label}
          </button>
        ))}
      </div>

      {tab === 'certs' && (
      <>
      <Alert variant="info">{t("ACME-Zertifikate werden pro Site unter Sites → Site → TLS & Zertifikat (gemeinsam oder einzeln pro Domain) oder hier für freie Domains ausgestellt. Eigene ACME-Directory-URLs und EAB werden von Superadmins verwaltet.")}</Alert>
      <div className="flex flex-wrap gap-2 justify-end">
        {isSuper && <Button onClick={openACMECreate}><Icon name="certs" className="w-4 h-4" /> {t('ACME-Zertifikat ausstellen')}</Button>}
        <Button variant="secondary" onClick={()=>setOpenUpload(true)}><Icon name="plus" className="w-4 h-4" stroke /> {t('Zertifikat hochladen')}</Button>
        <Button variant="secondary" onClick={()=>{ setMsg(''); setNotice(''); setOpenSelf(true) }}><Icon name="certs" className="w-4 h-4" /> {t('Selbstsigniert erstellen')}</Button>
      </div>
      <Card className="p-0">
        {items.length === 0 ? (
          <EmptyState icon="certs" title={t('Keine Zertifikate')} description={t("Lade ein Zertifikat hoch oder stelle eines über die Site-Konfiguration via ACME aus.")} />
        ) : (
          <Table columns={[t('Domain'),'Issuer',t('Source'),t('Anbieter'),t('Gültig bis'),'Auto-Renew','']} rows={items} renderRow={c=>(
            <tr key={c.id} className="border-b border-slate-100 hover:bg-slate-50">
              <td className="px-4 py-3 font-medium text-slate-800">{c.domain}</td>
              <td className="px-4 py-3 text-sm text-slate-600">{c.issuer || '—'}</td>
              <td className="px-4 py-3">
                <Badge variant={c.source==='letsencrypt'?'green':(c.source==='acme'?'indigo':(c.source==='selfsigned'?'amber':'slate'))}>
                  {c.source === 'acme' ? 'ACME' : c.source}
                </Badge>
              </td>
              <td className="px-4 py-3 text-sm text-slate-600">{providerLabel(c)}</td>
              <td className="px-4 py-3 text-sm text-slate-600">{fmt(c.not_after)}</td>
              <td className="px-4 py-3 text-sm">{c.source==='letsencrypt' ? t('Ja') : (c.auto_renew ? t('Ja') : '—')}</td>
              <td className="px-4 py-3 text-right">
                {c.has_csr && <button onClick={()=>downloadCSR(c)} className="p-1.5 text-slate-400 hover:text-emerald-600" title={t('CSR herunterladen')}><Icon name="download" className="w-4 h-4" stroke /></button>}
                <button onClick={()=>openEdit(c)} className="p-1.5 text-slate-400 hover:text-indigo-600" title={t('Zertifikat bearbeiten')}><Icon name="edit" className="w-4 h-4" stroke /></button>
                <button onClick={()=>del(c.id)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Zertifikat löschen')}><Icon name="trash" className="w-4 h-4" stroke /></button>
              </td>
            </tr>
          )} />
        )}
      </Card>
      </>
      )}

      {tab === 'providers' && isSuper && (
        <Card title={t('ACME-Anbieter')} subtitle={t('Eigene ACME-Verzeichnis-URLs und optionales External Account Binding (EAB)')}
          actions={<Button onClick={openNewProv}><Icon name="plus" className="w-4 h-4" stroke /> {t('Anbieter hinzufügen')}</Button>}>
          {provMsg && !openProv && <div className="mb-3"><Alert variant="error">{provMsg}</Alert></div>}
          {providers.length === 0 ? (
            <div className="text-sm text-slate-400">{t('Keine benutzerdefinierten ACME-Anbieter. Let\'s Encrypt ist immer verfügbar.')}</div>
          ) : (
            <Table columns={[t('Name'), 'Directory-URL', 'EAB', t('Laufzeit / Profil'), t('Erneuerung'), t('Status'), '']} rows={providers} renderRow={p=>(
              <tr key={p.id} className="border-b border-slate-100">
                <td className="px-4 py-3 font-medium text-slate-800">{p.name}</td>
                <td className="px-4 py-3 text-xs font-mono text-slate-600 break-all">{p.directory_url}</td>
                <td className="px-4 py-3 text-sm">{p.eab_enabled ? <Badge variant="indigo">{p.eab_key_id || 'EAB'}</Badge> : <span className="text-slate-400">—</span>}</td>
                <td className="px-4 py-3 text-xs text-slate-600">
                  <div>{p.validity_days > 0 ? `${p.validity_days} ${t('Tage')}` : t('Standard')}</div>
                  {p.profile && <div className="font-mono text-[11px] text-slate-400">{p.profile}</div>}
                </td>
                <td className="px-4 py-3 text-xs text-slate-600">
                  {p.renew_before_days > 0 ? `${p.renew_before_days} ${t('Tage')} ${t('vor Ablauf')}` : t('Automatisch')}
                </td>
                <td className="px-4 py-3"><Badge variant={p.enabled ? 'green' : 'slate'}>{p.enabled ? t('aktiv') : t('deaktiviert')}</Badge></td>
                <td className="px-4 py-3 text-right whitespace-nowrap">
                  <button onClick={()=>openEditProv(p)} className="p-1.5 text-slate-400 hover:text-indigo-600" title={t('Anbieter bearbeiten')}><Icon name="edit" className="w-4 h-4" stroke /></button>
                  <button onClick={()=>delProv(p)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Anbieter löschen')}><Icon name="trash" className="w-4 h-4" stroke /></button>
                </td>
              </tr>
            )} />
          )}
        </Card>
      )}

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

      <Modal open={openACME} onClose={()=>setOpenACME(false)} title={t('ACME-Zertifikat ausstellen')}
        footer={<><Button variant="secondary" onClick={()=>setOpenACME(false)}>{t('Abbrechen')}</Button><Button onClick={issueACME} disabled={acmeBusy}>{acmeBusy ? t('Stelle aus...') : t('Ausstellen')}</Button></>}>
        <div className="space-y-4">
          <Alert variant="info">{t('Es werden nur die angegebenen Domains verwendet; www wird nicht automatisch ergänzt. Wildcard-Domains benötigen DNS-01 und werden noch nicht unterstützt.')}</Alert>
          <Field label={t('ACME-Anbieter')}>
            <Select value={acmeForm.provider_id} onChange={e=>setAcmeForm({...acmeForm,provider_id:e.target.value})}>
              <option value="letsencrypt">Let's Encrypt</option>
              {activeProviders.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
            </Select>
          </Field>
          <Field label={t('Domains (eine pro Zeile oder mit Komma getrennt)')}>
            <Textarea value={acmeForm.domains} onChange={e=>setAcmeForm({...acmeForm,domains:e.target.value})} rows={4} placeholder={'example.com\nwww.example.com'} />
          </Field>
          <Field label={t('E-Mail für ACME (optional)')}>
            <Input value={acmeForm.email} onChange={e=>setAcmeForm({...acmeForm,email:e.target.value})} placeholder={t('leer lassen ist erlaubt')} />
          </Field>
          <Field label={t('Tenant')}>
            <Select value={isSuper ? acmeForm.tenant_id : myTenantId} disabled={!isSuper} onChange={e=>setAcmeForm({...acmeForm,tenant_id:e.target.value})}>
              <option value="">—</option>
              {tenants.map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}
            </Select>
          </Field>
        </div>
      </Modal>

      <Modal open={openProv} onClose={()=>setOpenProv(false)} title={provEditing ? t('ACME-Anbieter bearbeiten') : t('ACME-Anbieter hinzufügen')}
        footer={<><Button variant="secondary" onClick={()=>setOpenProv(false)}>{t('Abbrechen')}</Button><Button onClick={saveProv} disabled={provBusy}>{provBusy ? '...' : t('Speichern')}</Button></>}>
        <div className="space-y-4">
          {provMsg && <Alert variant="error">{provMsg}</Alert>}
          <Field label={t('Name')}>
            <Input value={provForm.name} onChange={e=>setProvForm({...provForm,name:e.target.value})} placeholder="z. B. ZeroSSL / Sectigo" />
          </Field>
          <Field label="ACME Directory URL" hint={t('HTTPS-URL des ACME-Verzeichnisses (directory), z. B. https://acme.example.com/directory')}>
            <Input value={provForm.directory_url} onChange={e=>setProvForm({...provForm,directory_url:e.target.value})} placeholder="https://acme.example.com/directory" />
          </Field>
          <div className="flex flex-wrap items-center gap-3">
            <Button variant="secondary" size="sm" onClick={testProv} disabled={!provForm.directory_url}>{t('Directory testen')}</Button>
            {provTestMsg && <span className={`text-sm ${provTestMsg.startsWith('Fehler') ? 'text-red-600' : 'text-emerald-600'}`}>{provTestMsg}</span>}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label={t('Laufzeit (Tage, optional)')} hint={t('0 = Standard des Anbieters. Wird als ACME-notAfter-Wunsch übermittelt; der Anbieter kann abweichende Laufzeiten vergeben.')}>
              <Input type="number" min="0" max="3650" value={provForm.validity_days} onChange={e=>setProvForm({...provForm,validity_days:Number(e.target.value)||0})} />
            </Field>
            <Field label={t('ACME-Profil (optional)')} hint={t('Profilname aus dem ACME-Directory (meta.profiles), z. B. shortlived. Leer = Standardprofil.')}>
              <Input value={provForm.profile} onChange={e=>setProvForm({...provForm,profile:e.target.value})} placeholder="z. B. shortlived" />
            </Field>
          </div>
          <Field label={t('Erneuerung vor Ablauf (Tage, optional)')} hint={t('0 = automatisch (1/3 der Laufzeit, max. 30 Tage). Fester Wert für alle Zertifikate dieses Anbieters; zu große Werte werden auf 2/3 der tatsächlichen Laufzeit begrenzt.')}>
            <Input type="number" min="0" max="365" value={provForm.renew_before_days} onChange={e=>setProvForm({...provForm,renew_before_days:Number(e.target.value)||0})} />
          </Field>
          <div className="border-t border-slate-100 pt-3 space-y-3">
            <Toggle checked={!!provForm.eab_enabled} onChange={v=>setProvForm({...provForm,eab_enabled:v})} label={t('EAB verwenden')} />
            {provForm.eab_enabled && (
              <>
                <Field label="EAB Key ID">
                  <Input value={provForm.eab_key_id} onChange={e=>setProvForm({...provForm,eab_key_id:e.target.value})} autoComplete="off" />
                </Field>
                <Field label="EAB HMAC Key" hint={provEditing?.eab_hmac_set ? t('Leer lassen = unverändert.') : t('Wird verschlüsselt gespeichert und nicht angezeigt.')}>
                  <Input type="password" value={provForm.eab_hmac} onChange={e=>setProvForm({...provForm,eab_hmac:e.target.value})} autoComplete="new-password" placeholder={provEditing?.eab_hmac_set ? t('leer = unverändert') : ''} />
                </Field>
              </>
            )}
          </div>
          <Field label={t('E-Mail für ACME (optional)')}>
            <Input value={provForm.email} onChange={e=>setProvForm({...provForm,email:e.target.value})} placeholder={t('Standard-Kontaktadresse des Anbieters')} />
          </Field>
          <Toggle checked={!!provForm.enabled} onChange={v=>setProvForm({...provForm,enabled:v})} label={t('Anbieter aktiv')} />
        </div>
      </Modal>

      <Modal open={!!editing} onClose={()=>setEditing(null)} title={t('Zertifikat bearbeiten')}
        footer={<><Button variant="secondary" onClick={()=>setEditing(null)}>{t('Abbrechen')}</Button><Button onClick={saveEdit} disabled={editLoading}>{t('Speichern')}</Button></>}>
        {editLoading ? (
          <div className="py-8 flex justify-center"><Spinner /></div>
        ) : (
        <div className="space-y-4">
          <Field label={t('Domain')} hint={isACMECert(editing) ? t('Bei ACME-Zertifikaten ist die Domain durch das Zertifikat vorgegeben.') : undefined}>
            <Input value={editForm.domain} onChange={e=>setEditForm({...editForm,domain:e.target.value})} disabled={isACMECert(editing)} />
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
          {editing?.source === 'letsencrypt' ? (
            <div className="text-xs text-slate-500">{t("Let's-Encrypt-Zertifikate werden immer automatisch verlängert.")}</div>
          ) : (
            <Toggle checked={!!editForm.auto_renew} onChange={v=>setEditForm({...editForm,auto_renew:v})} label={t('Auto-Renew')} />
          )}
          {(editing?.source === 'manual' || editing?.source === 'selfsigned') && (
            <>
              <div className="text-xs text-slate-500">
                {editing?.source === 'manual'
                  ? t('Vorhandenes Zertifikat und Schlüssel. Änderungen nur zum Ersetzen anpassen; Zertifikat und Schlüssel müssen gemeinsam gültig sein.')
                  : t('Selbstsigniertes Zertifikat – Zertifikat und Schlüssel nur zur Anzeige.')}
              </div>
              <Field label={t('Zertifikat (Certificate PEM)')}>
                <Textarea value={editForm.cert_pem} onChange={e=>setEditForm({...editForm,cert_pem:e.target.value})} rows={6} readOnly={editing?.source !== 'manual'} placeholder="-----BEGIN CERTIFICATE-----" />
              </Field>
              <Field label={t('Private Key (Private Key PEM)')}>
                <Textarea value={editForm.key_pem} onChange={e=>setEditForm({...editForm,key_pem:e.target.value})} rows={6} readOnly={editing?.source !== 'manual'} placeholder="-----BEGIN PRIVATE KEY-----" />
              </Field>
              {editing?.source === 'manual' && (
                <Field label={t('CSR (optional, für spätere Verlängerung)')} hint={t('CSR wird nur aufbewahrt und nicht für TLS verwendet. Leeren entfernt den gespeicherten CSR.')}>
                  <Textarea value={editForm.csr_pem} onChange={e=>setEditForm({...editForm,csr_pem:e.target.value})} rows={4} placeholder="-----BEGIN CERTIFICATE REQUEST-----" />
                </Field>
              )}
            </>
          )}
        </div>
        )}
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
