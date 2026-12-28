import { useEffect, useState } from 'react'
import { api, getUser } from '../api.js'
import { Card, Button, Input, Select, Field, Modal, Table, Toggle, Alert, EmptyState, Spinner, MultiSelect, Textarea } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import FilterEditor from '../components/FilterEditor.jsx'
import MethodsEditor from '../components/MethodsEditor.jsx'
import BotEditor from '../components/BotEditor.jsx'
import { t } from '../i18n.js'

const empty = { name:'', description:'', tenant_id:'', upstream_url:'', upstream_host:'', upstream_auto_scheme:false, upstream_sni_from_host:false, waf_mode:'off', custom_filters:[], upstream_insecure_skip_verify:false, geoip_enabled:false, geoip_mode:'allow', geoip_countries:[], http2_enabled:true, http3_enabled:false, force_https:true, hsts_enabled:true, hsts_max_age:31536000, websocket_enabled:false, compression_enabled:true, rate_limit_rps:0, rate_limit_burst:0, max_body_size_mb:0, cache_enabled:true, cache_ttl:60, cache_max_object_kb:256, cache_force:false, cache_allow_cookie:false, auth_enabled:false, methods_mode:'all', allowed_methods:[], bot_mode:'off', bot_allow:[], bot_block:[], bot_verify:true, bot_exempt:true, bot_geo_exempt:false, custom_bots_mode:'own', custom_bots:[], custom_headers:{} }

const TABS = [
  { id: 'general', label: t('Allgemein') },
  { id: 'upstream', label: t('Upstream') },
  { id: 'http', label: t('HTTP') },
  { id: 'geoip', label: t('GeoIP') },
  { id: 'cache', label: t('Cache') },
  { id: 'security', label: t('Sicherheit') },
  { id: 'filters', label: t('Filter') },
  { id: 'bots', label: t('Bots') },
  { id: 'advanced', label: t('Erweitert') },
]

export default function Templates() {
  const [items, setItems] = useState(null)
  const [tenants, setTenants] = useState([])
  const [err, setErr] = useState('')
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState(empty)
  const [countries, setCountries] = useState([])
  const [bots, setBots] = useState([])
  const [customHeadersText, setCustomHeadersText] = useState('{}')

  const cu = getUser()
  const isSuper = cu?.role === 'superadmin'
  const myTenantId = isSuper ? '' : (cu?.tenant_id || '')

  const load = () => api('/templates').then(d=>setItems(d.data||[])).catch(e=>setErr(e.message))
  useEffect(() => { load(); api('/tenants').then(d=>setTenants(d.data||[])).catch(()=>{}); api('/geoip/countries').then(d=>setCountries(d.data||[])).catch(()=>{}); api('/bots').then(d=>setBots(d.data||[])).catch(()=>{}) }, [])

  const openNew = () => { setEditing(null); setTab('general'); setForm({...empty, tenant_id: myTenantId}); setCustomHeadersText('{}'); setOpen(true) }
  const openEdit = (tpl) => {
    setEditing(tpl.id)
    setTab('general')
    setForm({
      name:tpl.name, description:tpl.description||'', tenant_id:tpl.tenant_id, upstream_url:tpl.upstream_url||'', upstream_host:tpl.upstream_host||'', upstream_auto_scheme:tpl.upstream_auto_scheme??false, upstream_sni_from_host:tpl.upstream_sni_from_host??false, waf_mode:tpl.waf_mode||'off', custom_filters:tpl.custom_filters||[], upstream_insecure_skip_verify:tpl.upstream_insecure_skip_verify??false,
      geoip_enabled:tpl.geoip_enabled??false, geoip_mode:tpl.geoip_mode||'allow', geoip_countries:tpl.geoip_countries||[], http2_enabled:tpl.http2_enabled??true,
      http3_enabled:tpl.http3_enabled??false, force_https:tpl.force_https??true, hsts_enabled:tpl.hsts_enabled??true,
      hsts_max_age:tpl.hsts_max_age??31536000, websocket_enabled:tpl.websocket_enabled??false,
      compression_enabled:tpl.compression_enabled??true, rate_limit_rps:tpl.rate_limit_rps??0,
      rate_limit_burst:tpl.rate_limit_burst??0, max_body_size_mb:tpl.max_body_size_mb??0, cache_enabled:tpl.cache_enabled, cache_ttl:tpl.cache_ttl, cache_max_object_kb:tpl.cache_max_object_kb, cache_force:tpl.cache_force??false, cache_allow_cookie:tpl.cache_allow_cookie??false, auth_enabled:tpl.auth_enabled??false,
      methods_mode:tpl.methods_mode||'all', allowed_methods:tpl.allowed_methods||[],
      bot_mode:tpl.bot_mode||'off', bot_allow:tpl.bot_allow||[], bot_block:tpl.bot_block||[], bot_verify:tpl.bot_verify??true, bot_exempt:tpl.bot_exempt??true, bot_geo_exempt:tpl.bot_geo_exempt??false, custom_bots_mode:tpl.custom_bots_mode||'own', custom_bots:tpl.custom_bots||[],
      custom_headers:tpl.custom_headers||{},
    })
    setCustomHeadersText(JSON.stringify(tpl.custom_headers || {}, null, 2))
    setOpen(true)
  }

  const save = async () => {
    try {
      let customHeaders = {}
      try {
        customHeaders = JSON.parse(customHeadersText || '{}')
      } catch {
        setErr(t('Ungültiges JSON für Custom Headers')); return
      }
      if (customHeaders === null || typeof customHeaders !== 'object' || Array.isArray(customHeaders) ||
          Object.values(customHeaders).some(v => typeof v !== 'string')) {
        setErr(t('Custom Headers müssen ein JSON-Objekt mit String-Werten sein')); return
      }
      const payload = { ...form, custom_headers: customHeaders, tenant_id: isSuper ? form.tenant_id : myTenantId, upstream_url: form.upstream_url || null, upstream_host: form.upstream_host || null }
      if (editing) await api('/templates/'+editing, { method:'PUT', body: JSON.stringify(payload) })
      else await api('/templates', { method:'POST', body: JSON.stringify(payload) })
      setOpen(false); load()
    } catch(e) { setErr(e.message) }
  }

  const copy = async (id) => {
    setErr('')
    try {
      await api('/templates/'+id+'/copy', { method:'POST' })
      load()
    } catch(e) { setErr(e.message) }
  }

  const del = async (id) => {
    if (!confirm(t('Template löschen? Sites werden abgekoppelt.'))) return
    await api('/templates/'+id, { method:'DELETE' }); load()
  }

  if (err) return <Alert variant="error">{err}</Alert>
  if (!items) return <Spinner />

  return (
    <div className="space-y-4 max-w-7xl">
      <div className="flex justify-end"><Button onClick={openNew}><Icon name="plus" className="w-4 h-4" stroke /> {t('Neues Template')}</Button></div>
      <Card className="p-0">
        {items.length === 0 ? (
          <EmptyState icon="templates" title={t('Keine Templates')} description={t('Templates definieren Standard-Einstellungen für Sites.')} action={<Button onClick={openNew}>{t('Neues Template')}</Button>} />
        ) : (
          <Table columns={[t('Name'),t('Tenant'),t('Upstream'),'HTTP/2',t('GeoIP'),'']} rows={items} renderRow={tpl=>(
            <tr key={tpl.id} className="border-b border-slate-100 hover:bg-slate-50">
              <td className="px-4 py-3"><div className="font-medium text-slate-800">{tpl.name}</div>{tpl.description && <div className="text-xs text-slate-400">{tpl.description}</div>}</td>
              <td className="px-4 py-3 text-sm text-slate-600">{tenants.find(x=>x.id===tpl.tenant_id)?.name || '—'}</td>
              <td className="px-4 py-3 text-xs text-slate-500">{tpl.upstream_url || '—'}</td>
              <td className="px-4 py-3 text-xs">{tpl.http2_enabled===null?'—':tpl.http2_enabled?t('an'):t('aus')}</td>
              <td className="px-4 py-3 text-xs">{tpl.geoip_enabled?t('an'):t('aus')}</td>
              <td className="px-4 py-3 text-right whitespace-nowrap">
                <button onClick={()=>copy(tpl.id)} className="p-1.5 text-slate-400 hover:text-indigo-600" title={t('Template kopieren')}><Icon name="copy" className="w-4 h-4" stroke /></button>
                <button onClick={()=>openEdit(tpl)} className="p-1.5 text-slate-400 hover:text-indigo-600" title={t('Template bearbeiten')}><Icon name="edit" className="w-4 h-4" stroke /></button>
                <button onClick={()=>del(tpl.id)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Template löschen')}><Icon name="trash" className="w-4 h-4" stroke /></button>
              </td>
            </tr>
          )} />
        )}
      </Card>

      <Modal open={open} onClose={()=>setOpen(false)} title={editing?t('Template bearbeiten'):t('Neues Template')} size="lg"
        footer={<><Button variant="secondary" onClick={()=>setOpen(false)}>{t('Abbrechen')}</Button><Button onClick={save}>{t('Speichern')}</Button></>}>
        <div className="flex flex-wrap gap-1 border-b border-slate-200 mb-5">
          {TABS.map(x => (
            <button key={x.id} type="button" onClick={()=>setTab(x.id)}
              className={`px-3 py-2 text-sm font-medium border-b-2 -mb-px transition-colors ${tab===x.id?'border-indigo-600 text-indigo-600':'border-transparent text-slate-500 hover:text-slate-700'}`}>
              {x.label}
            </button>
          ))}
        </div>

        {tab === 'general' && (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label={t('Name')}><Input value={form.name} onChange={e=>setForm({...form,name:e.target.value})} /></Field>
            <Field label={t('Tenant')}>
              {isSuper ? (
                <Select value={form.tenant_id} onChange={e=>setForm({...form,tenant_id:e.target.value})}><option value="">—</option>{tenants.map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
              ) : (
                <Select value={myTenantId} disabled>{tenants.filter(tn=>tn.id===myTenantId).map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
              )}
            </Field>
            <Field label={t('Beschreibung')} className="sm:col-span-2"><Input value={form.description} onChange={e=>setForm({...form,description:e.target.value})} /></Field>
          </div>
        )}

        {tab === 'upstream' && (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label={t('Upstream URL')} className="sm:col-span-2"><Input value={form.upstream_url} onChange={e=>setForm({...form,upstream_url:e.target.value})} placeholder="http://backend:8080" /></Field>
            <Field label={t('Upstream Host / Name (Host-Header)')} className="sm:col-span-2"><Input value={form.upstream_host} onChange={e=>setForm({...form,upstream_host:e.target.value})} placeholder={t('z.B. backend.internal (leer = Original-Host)')} /></Field>
            <Field label={t('Upstream-Protokoll automatisch (HTTP/HTTPS)')} className="sm:col-span-2" hint={t('Automatisches Upstream-Protokoll: Bei HTTP-Anfragen wird http://, bei HTTPS-Anfragen https:// zum Backend verwendet. Host, Port und Pfad bleiben aus der Upstream-URL erhalten.')}>
              <div className="pt-2"><Toggle checked={form.upstream_auto_scheme} onChange={v=>setForm({...form,upstream_auto_scheme:v})} label={form.upstream_auto_scheme?t('an'):t('aus')} /></div>
            </Field>
            <Field label={t('SNI = aufgerufene Domain')} className="sm:col-span-2" hint={t('Nur für HTTPS-Upstreams. Bei mehreren Domains wird automatisch die jeweils aufgerufene Domain als TLS-SNI verwendet.')}>
              <div className="pt-2"><Toggle checked={form.upstream_sni_from_host} onChange={v=>setForm({...form,upstream_sni_from_host:v})} label={form.upstream_sni_from_host?t('an'):t('aus')} /></div>
            </Field>
            <Field label={t('Upstream TLS ignorieren')} className="sm:col-span-2" hint={t('Nur für selbstsignierte Backends verwenden.')}>
              <div className="pt-2"><Toggle checked={form.upstream_insecure_skip_verify} onChange={v=>setForm({...form,upstream_insecure_skip_verify:v})} label={form.upstream_insecure_skip_verify?t('an'):t('aus')} /></div>
            </Field>
          </div>
        )}

        {tab === 'http' && (
          <div className="space-y-4">
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
              <Toggle checked={form.http2_enabled} onChange={v=>setForm({...form,http2_enabled:v})} label="HTTP/2" />
              <Toggle checked={form.http3_enabled} onChange={v=>setForm({...form,http3_enabled:v})} label="HTTP/3" />
              <Toggle checked={form.force_https} onChange={v=>setForm({...form,force_https:v})} label="Force HTTPS" />
              <Toggle checked={form.hsts_enabled} onChange={v=>setForm({...form,hsts_enabled:v})} label="HSTS" />
              <Toggle checked={form.websocket_enabled} onChange={v=>setForm({...form,websocket_enabled:v})} label="WebSocket" />
              <Toggle checked={form.compression_enabled} onChange={v=>setForm({...form,compression_enabled:v})} label={t('Compression')} />
            </div>
            <div className="text-xs text-slate-400">{t('Force HTTPS leitet nur Domains mit vorhandenem Zertifikat auf HTTPS um; Domains ohne Zertifikat bleiben per HTTP erreichbar.')}</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <Field label={t('HSTS Max Age')}><Input type="number" value={form.hsts_max_age} onChange={e=>setForm({...form,hsts_max_age:Number(e.target.value)})} /></Field>
              <Field label={t('Rate Limit RPS')}><Input type="number" value={form.rate_limit_rps} onChange={e=>setForm({...form,rate_limit_rps:Number(e.target.value)})} /></Field>
              <Field label={t('Rate Limit Burst')}><Input type="number" value={form.rate_limit_burst} onChange={e=>setForm({...form,rate_limit_burst:Number(e.target.value)})} /></Field>
              <Field label={t('Max Body Size (MB)')}><Input type="number" value={form.max_body_size_mb} onChange={e=>setForm({...form,max_body_size_mb:Number(e.target.value)})} /></Field>
            </div>
            <MethodsEditor
              mode={form.methods_mode}
              methods={form.allowed_methods}
              allowInherit={false}
              onChange={({ mode, methods }) => setForm({ ...form, methods_mode: mode, allowed_methods: methods })}
            />
          </div>
        )}

        {tab === 'geoip' && (
          <div className="space-y-4">
            <Toggle checked={form.geoip_enabled} onChange={v=>setForm({...form,geoip_enabled:v})} label="GeoIP" />
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <Field label={t('GeoIP Modus')}><Select value={form.geoip_mode} onChange={e=>setForm({...form,geoip_mode:e.target.value})}><option value="block">{t('Block (ausgewählte sperren)')}</option><option value="allow">{t('Allow (nur ausgewählte erlauben)')}</option></Select></Field>
              <Field label={t('Länder')} className="sm:col-span-2">
                <MultiSelect options={countries} value={form.geoip_countries} onChange={v=>setForm({...form,geoip_countries:v})} placeholder={t('Länder auswählen...')} />
              </Field>
            </div>
          </div>
        )}

        {tab === 'cache' && (
          <div className="space-y-4">
            <Toggle checked={form.cache_enabled===true} onChange={v=>setForm({...form,cache_enabled:v})} label={t('Cache aktiv')} />
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <Field label={t('Cache TTL (s)')}><Input type="number" value={form.cache_ttl??''} onChange={e=>setForm({...form,cache_ttl:e.target.value===''?null:Number(e.target.value)})} /></Field>
              <Field label={t('Cache max. Objekt (KB)')}><Input type="number" value={form.cache_max_object_kb??''} onChange={e=>setForm({...form,cache_max_object_kb:e.target.value===''?null:Number(e.target.value)})} /></Field>
            </div>
            <div className="flex flex-wrap gap-4">
              <Toggle checked={form.cache_force} onChange={v=>setForm({...form,cache_force:v})} label={t('Cache-Regeln ignorieren')} />
              <Toggle checked={form.cache_allow_cookie} onChange={v=>setForm({...form,cache_allow_cookie:v})} label={t('Cookies cachen')} />
            </div>
          </div>
        )}

        {tab === 'security' && (
          <div className="space-y-5">
            <Field label={t('WAF (XSS/SQLi)')} hint={t('Prüft Query, Header und Request-Body auf häufige XSS-/SQLi-Muster. „Nur loggen“ blockiert nicht.')}>
              <Select value={form.waf_mode||'off'} onChange={e=>setForm({...form,waf_mode:e.target.value})}>
                <option value="off">{t('Aus')}</option>
                <option value="audit">{t('Nur loggen')}</option>
                <option value="block">{t('Blockieren')}</option>
              </Select>
            </Field>
            <Toggle checked={form.auth_enabled===true} onChange={v=>setForm({...form,auth_enabled:v})} label={t('Auth (Basic)')} />
          </div>
        )}

        {tab === 'filters' && (
          <div className="space-y-4">
            <Alert variant="info">{t('Benutzerdefinierte Filter ersetzen die Filter des Templates, sobald eigene Regeln gesetzt sind. Die globale Allowlist hat weiterhin Vorrang.')}</Alert>
            <FilterEditor rules={form.custom_filters} onChange={v=>setForm({...form,custom_filters:v})} />
          </div>
        )}

        {tab === 'bots' && (
          <BotEditor
            bots={bots}
            mode={form.bot_mode}
            allow={form.bot_allow}
            block={form.bot_block}
            verify={form.bot_verify}
            exempt={form.bot_exempt}
            geoExempt={form.bot_geo_exempt}
            customBotsMode={form.custom_bots_mode}
            customBots={form.custom_bots}
            allowInherit={false}
            onChange={({ mode, allow, block, verify, exempt, geoExempt, customBotsMode, customBots }) => setForm({
              ...form, bot_mode: mode, bot_allow: allow, bot_block: block,
              bot_verify: verify, bot_exempt: exempt, bot_geo_exempt: geoExempt,
              custom_bots_mode: customBotsMode, custom_bots: customBots,
            })}
          />
        )}

        {tab === 'advanced' && (
          <Field label={t('Eigene Response-Header (JSON)')} hint={t('JSON-Objekt, z. B. {"X-Robots-Tag": "noindex"}; leer = keine Header.')}>
            <Textarea value={customHeadersText} onChange={e=>setCustomHeadersText(e.target.value)} rows={6} placeholder='{"X-Robots-Tag":"noindex"}' />
          </Field>
        )}
      </Modal>
    </div>
  )
}
