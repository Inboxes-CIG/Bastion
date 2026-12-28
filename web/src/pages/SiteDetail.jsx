import { useEffect, useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { api, getUser, getToken } from '../api.js'
import { Button, Input, Select, Field, Card, Toggle, Spinner, Alert, Badge, MultiSelect, Modal, Textarea } from '../components/UI.jsx'
import Icon from '../components/Icon.jsx'
import FilterEditor from '../components/FilterEditor.jsx'
import MethodsEditor from '../components/MethodsEditor.jsx'
import RedirectEditor from '../components/RedirectEditor.jsx'
import BotEditor from '../components/BotEditor.jsx'
import { t } from '../i18n.js'

const DEFAULT_MAINTENANCE_PAGE = `<!doctype html>
<html lang="de">
<meta charset="utf-8">
<title>Wartungsarbeiten</title>
<body style="font-family:system-ui,sans-serif;background:#f8fafc;color:#1e293b;padding:3rem;text-align:center">
<h1 style="font-size:1.4rem">Wartungsarbeiten</h1>
<p style="color:#64748b">{{site}} ist vorübergehend nicht erreichbar. Bitte versuche es in {{retry_after}} Sekunden erneut.</p>
</body>
</html>`

function emptyForm() {
  return {
    domain: '', extra_domains: '', notes: '', tenant_id: '', template_id: '', cert_id: '', cert_mode: 'combined', enabled: true,
    upstream_url: null, upstream_host: null, upstream_auto_scheme: null, upstream_sni_from_host: null, upstream_insecure_skip_verify: null, geoip_enabled: null, geoip_mode: null, geoip_countries: null,
    http2_enabled: null, http3_enabled: null, force_https: null, hsts_enabled: null, hsts_max_age: null,
    websocket_enabled: null, compression_enabled: null,
    rate_limit_rps: null, rate_limit_burst: null, max_body_size_mb: null,
    cache_enabled: null, cache_ttl: null, cache_max_object_kb: null,
    cache_force: null, cache_allow_cookie: null, auth_enabled: null, waf_mode: null, waf_engine: 'inherit',
    methods_mode: 'inherit', allowed_methods: [], redirects: [],
    bot_mode: 'inherit', bot_allow: [], bot_block: [], bot_verify: null, bot_exempt: null, bot_geo_exempt: null,
    custom_bots_mode: 'inherit', custom_bots: [],
    maintenance_enabled: false, maintenance_page: '', maintenance_retry_after: 3600,
    custom_filters: null, custom_headers: null,
  }
}

function emptyLocation() {
  return {
    id: null, path_prefix: '/', enabled: true,
    upstream_url: null, upstream_host: null, upstream_auto_scheme: null, upstream_sni_from_host: null, upstream_insecure_skip_verify: null,
    auth_enabled: null, waf_mode: null, waf_engine: 'inherit', custom_filters: null, auth_users_mode: 'inherit', ip_rules_mode: 'inherit',
    cache_enabled: null, cache_ttl: null, cache_max_object_kb: null,
    rate_limit_rps: null, rate_limit_burst: null,
    geoip_enabled: null, geoip_mode: null, geoip_countries: null,
    http3_enabled: null,
    methods_mode: 'inherit', allowed_methods: [], redirects: null,
    bot_mode: 'inherit', bot_allow: [], bot_block: [], bot_verify: null, bot_exempt: null, bot_geo_exempt: null,
    custom_bots_mode: 'inherit', custom_bots: [],
  }
}

const TABS = [
  { id: 'general', label: t('Allgemein') },
  { id: 'domains', label: t('Domains') },
  { id: 'locations', label: t('Locations') },
  { id: 'tls', label: t('TLS & Zertifikat') },
  { id: 'http', label: t('HTTP') },
  { id: 'redirects', label: t('Weiterleitungen') },
  { id: 'maintenance', label: t('Wartung') },
  { id: 'geoip', label: t('GeoIP') },
  { id: 'cache', label: t('Cache') },
  { id: 'access', label: t('Zugriff') },
  { id: 'filters', label: t('Filter') },
  { id: 'bots', label: t('Bots') },
  { id: 'advanced', label: t('Erweitert') },
]

const SITE_DEFAULTS = {
  upstream_auto_scheme: false,
  upstream_sni_from_host: false,
  upstream_insecure_skip_verify: false,
  geoip_enabled: false,
  geoip_mode: 'block',
  http2_enabled: true,
  http3_enabled: false,
  force_https: true,
  hsts_enabled: false,
  hsts_max_age: 31536000,
  websocket_enabled: true,
  compression_enabled: false,
  max_body_size_mb: 0,
  rate_limit_rps: 0,
  rate_limit_burst: 0,
  cache_enabled: true,
  cache_ttl: 60,
  cache_max_object_kb: 256,
  cache_force: false,
  cache_allow_cookie: false,
  auth_enabled: false,
  waf_mode: 'off',
  waf_engine: 'regex',
  bot_mode: 'off',
  bot_verify: true,
  bot_exempt: true,
  bot_geo_exempt: false,
  custom_bots_mode: 'own',
}

function wafEngineLabel(v) {
  return v === 'coraza' ? 'Coraza + OWASP CRS' : 'Regex-WAF'
}

function wafModeLabel(v) {
  if (v === 'audit') return t('Nur loggen')
  if (v === 'block') return t('Blockieren')
  return t('Aus')
}

function positiveOr(v, fallback) {
  return (typeof v === 'number' && v > 0) ? v : fallback
}

function Tri({ label, value, onChange, inheritLabel = t('vom Template'), effectiveValue }) {
  const inherited = value === null || value === undefined
  const hasEff = effectiveValue !== undefined && effectiveValue !== null
  return (
    <div className="flex items-center justify-between py-2">
      <div>
        <div className="text-sm text-slate-700">{label}</div>
        {inherited && hasEff && (
          <div className="text-xs text-slate-400">{inheritLabel}: {effectiveValue ? t('an') : t('aus')}</div>
        )}
      </div>
      <select value={inherited?'inherit':value?'on':'off'}
        onChange={e=>{const v=e.target.value; onChange(v==='inherit'?null:v==='on')}}
        className="rounded-lg border border-slate-300 px-2 py-1.5 text-sm bg-white focus:outline-none focus:ring-2 focus:ring-indigo-500/30">
        <option value="inherit">{t('Inherit')}{hasEff ? ` (${effectiveValue ? t('an') : t('aus')})` : ''}</option>
        <option value="on">{t('On')}</option>
        <option value="off">{t('Off')}</option>
      </select>
    </div>
  )
}

function InheritNumber({ label, value, onChange, effectiveValue }) {
  const inherited = value === null || value === undefined
  return (
    <div>
      <div className="flex items-center justify-between mb-1">
        <label className="text-sm text-slate-700">{label}</label>
        <label className="flex items-center gap-1 text-xs text-slate-500">
          <input type="checkbox" checked={inherited} onChange={e=>onChange(e.target.checked?null:0)} /> {t('inherit')}
        </label>
      </div>
      {inherited
        ? <div className="text-sm text-slate-400 px-1 py-1.5">{effectiveValue ?? '—'}</div>
        : <Input type="number" value={value} onChange={e=>onChange(e.target.value===''?0:Number(e.target.value))} />}
    </div>
  )
}

function InheritText({ label, value, onChange, effectiveValue, placeholder }) {
  const inherited = value === null || value === undefined
  const shown = (effectiveValue === null || effectiveValue === undefined || effectiveValue === '') ? '—' : effectiveValue
  return (
    <div>
      <div className="flex items-center justify-between mb-1">
        <label className="text-sm text-slate-700">{label}</label>
        <label className="flex items-center gap-1 text-xs text-slate-500">
          <input type="checkbox" checked={inherited} onChange={e=>onChange(e.target.checked?null:'')} /> {t('inherit')}
        </label>
      </div>
      {inherited
        ? <div className="text-sm text-slate-400 px-1 py-1.5">{shown}</div>
        : <Input value={value||''} placeholder={placeholder} onChange={e=>onChange(e.target.value)} />}
    </div>
  )
}

function isLocalDomain(d) {
  const x = (d||'').toLowerCase()
  return x.endsWith('.local') || x.endsWith('.test') || x.endsWith('.localhost') || x === 'localhost' || /^[0-9.]+$/.test(x) || x.includes(':')
}

function splitDomainList(value) {
  const seen = new Set()
  const out = []
  for (const raw of String(value || '').split(/[\s,;]+/)) {
    const d = raw.trim()
    if (!d) continue
    const key = d.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    out.push(d)
  }
  return out
}

function extractDomainsFromConfig(text) {
  const out = []
  const seen = new Set()
  const add = (raw) => {
    let s = String(raw || '').trim().replace(/^["']+|["']+$/g, '')
    if (!s) return
    s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//i, '').split(/[/?#]/)[0]
    if (s.startsWith('[')) {
      const end = s.indexOf(']')
      if (end > 0) s = s.slice(1, end)
    } else if ((s.match(/:/g) || []).length === 1) {
      s = s.split(':')[0]
    }
    s = s.trim().toLowerCase().replace(/^\.+/, '').replace(/\.+$/, '')
    if (!s || /\s/.test(s)) return
    const isHostname = /^(\*\.)?([a-z0-9]([a-z0-9-]*[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/.test(s)
    const isIPv4 = /^\d{1,3}(\.\d{1,3}){3}$/.test(s)
    if (s !== 'localhost' && !isHostname && !isIPv4) return
    if (seen.has(s)) return
    seen.add(s)
    out.push(s)
  }
  const lines = String(text || '').split(/\r?\n/)
  const clean = lines.map(line => line.replace(/#.*$/, '')).join('\n')
  // Apache / LiteSpeed Enterprise: ServerName / ServerAlias
  // OpenLiteSpeed: vhDomain / vhAliases
  for (const line of lines) {
    const stripped = line.replace(/#.*$/, '').trim()
    const m = stripped.match(/^(ServerName|ServerAlias|vhDomain|vhAliases)\s+(.+)$/i)
    if (!m) continue
    for (const v of m[2].split(/[\s,;]+/)) add(v)
  }
  // nginx: server_name a.example.com b.example.com; (may span lines)
  for (const m of clean.matchAll(/\bserver_name\s+([^;]+);/gi)) {
    for (const v of m[1].split(/[\s,;]+/)) add(v)
  }
  return out
}

export default function SiteDetail() {
  const { id } = useParams()
  const nav = useNavigate()
  const isNew = id === 'new'
  const [form, setForm] = useState(emptyForm)
  const cu = getUser()
  const isSuper = cu?.role === 'superadmin'
  const myTenantId = isSuper ? '' : (cu?.tenant_id || '')
  const [tab, setTab] = useState('general')
  const [templates, setTemplates] = useState([])
  const [tenants, setTenants] = useState([])
  const [certs, setCerts] = useState([])
  const [acmeProviders, setAcmeProviders] = useState([])
  const [acmeProvider, setAcmeProvider] = useState('letsencrypt')
  const [groupProviders, setGroupProviders] = useState({})
  const [certPickerGroup, setCertPickerGroup] = useState(null)
  const [apacheConfigText, setApacheConfigText] = useState('')
  const [apacheMsg, setApacheMsg] = useState('')
  const [bots, setBots] = useState([])
  const [countries, setCountries] = useState([])
  const [loading, setLoading] = useState(!isNew)
  const [err, setErr] = useState('')
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [leEmail, setLeEmail] = useState('')
  const [leMsg, setLeMsg] = useState('')
  const [leBusy, setLeBusy] = useState(false)
  const [selfBusy, setSelfBusy] = useState(false)
  const [selfMsg, setSelfMsg] = useState('')
  const [cacheBusy, setCacheBusy] = useState(false)
  const [cacheMsg, setCacheMsg] = useState('')
  const [siteUsers, setSiteUsers] = useState([])
  const [siteRules, setSiteRules] = useState([])
  const [accessScope, setAccessScope] = useState('site')
  const [locations, setLocations] = useState([])
  const [locForm, setLocForm] = useState(null)
  const [locErr, setLocErr] = useState('')
  const [locBusy, setLocBusy] = useState(false)
  const [userForm, setUserForm] = useState({ username:'', password:'', active:true })
  const [userEditing, setUserEditing] = useState(null)
  const [userErr, setUserErr] = useState('')
  const [ruleForm, setRuleForm] = useState({ kind:'allow', value:'', note:'' })
  const [ruleEditing, setRuleEditing] = useState(null)
  const [ruleErr, setRuleErr] = useState('')
  const [customHeadersText, setCustomHeadersText] = useState('{}')
  const [cacheCfg, setCacheCfg] = useState(null)
  const [globalWafEngine, setGlobalWafEngine] = useState('regex')

  const applySite = (s) => {
    setForm({
      domain: s.domain, extra_domains: (s.extra_domains||[]).join(', '), notes: s.notes || '', tenant_id: s.tenant_id,
      template_id: s.template_id||'', cert_id: s.cert_id||'', cert_mode: s.cert_mode === 'per_domain' ? 'per_domain' : 'combined', enabled: s.enabled,
      upstream_url: s.upstream_url, upstream_host: s.upstream_host, upstream_auto_scheme: s.upstream_auto_scheme, upstream_sni_from_host: s.upstream_sni_from_host, upstream_insecure_skip_verify: s.upstream_insecure_skip_verify, geoip_enabled: s.geoip_enabled, geoip_mode: s.geoip_mode, geoip_countries: s.geoip_countries,
      http2_enabled: s.http2_enabled, http3_enabled: s.http3_enabled, force_https: s.force_https,
      hsts_enabled: s.hsts_enabled, hsts_max_age: s.hsts_max_age, websocket_enabled: s.websocket_enabled,
      compression_enabled: s.compression_enabled, rate_limit_rps: s.rate_limit_rps, rate_limit_burst: s.rate_limit_burst,
      max_body_size_mb: s.max_body_size_mb,
      cache_enabled: s.cache_enabled, cache_ttl: s.cache_ttl, cache_max_object_kb: s.cache_max_object_kb,
      cache_force: s.cache_force, cache_allow_cookie: s.cache_allow_cookie, auth_enabled: s.auth_enabled, waf_mode: s.waf_mode, waf_engine: s.waf_engine || 'inherit',
      methods_mode: s.methods_mode || 'inherit', allowed_methods: s.allowed_methods || [], redirects: s.redirects || [],
      bot_mode: s.bot_mode || 'inherit', bot_allow: s.bot_allow || [], bot_block: s.bot_block || [], bot_verify: s.bot_verify ?? null, bot_exempt: s.bot_exempt ?? null, bot_geo_exempt: s.bot_geo_exempt ?? null,
      custom_bots_mode: s.custom_bots_mode || 'inherit', custom_bots: s.custom_bots || [],
      maintenance_enabled: !!s.maintenance_enabled, maintenance_page: s.maintenance_page || '', maintenance_retry_after: s.maintenance_retry_after || 3600,
      custom_filters: s.custom_filters ?? null, custom_headers: s.custom_headers ?? null,
    })
    setCustomHeadersText(JSON.stringify(s.custom_headers || {}, null, 2))
    setGroupProviders({ ...(s.cert_group_configs || {}) })
    setCertPickerGroup(null)
    setApacheConfigText('')
    setApacheMsg('')
  }

  const loadSite = () => {
    if (isNew) { setLoading(false); return }
    api('/sites/'+id).then(d => { applySite(d.data); setLoading(false) }).catch(e => { setErr(e.message); setLoading(false) })
  }

  const loadCerts = () => api('/certificates').then(d=>setCerts(d.data||[])).catch(()=>{})
  const accessBase = () => accessScope === 'site' ? '/sites/'+id : '/sites/'+id+'/locations/'+accessScope
  const loadAccess = () => {
    if (isNew) return
    const base = accessBase()
    api(base+'/users').then(d=>setSiteUsers(d.data||[])).catch(()=>{})
    api(base+'/ip-rules').then(d=>setSiteRules(d.data||[])).catch(()=>{})
  }
  const loadLocations = () => {
    if (isNew) return
    api('/sites/'+id+'/locations').then(d=>setLocations(d.data||[])).catch(()=>{})
  }

  useEffect(() => {
    api('/templates').then(d=>setTemplates(d.data||[])).catch(()=>{})
    api('/tenants').then(d=>setTenants(d.data||[])).catch(()=>{})
    api('/geoip/countries').then(d=>setCountries(d.data||[])).catch(()=>{})
    api('/bots').then(d=>setBots(d.data||[])).catch(()=>{})
    api('/acme/providers').then(d=>setAcmeProviders(d.data||[])).catch(()=>{})
    loadCerts()
    loadSite()
    loadLocations()
  }, [id])

  useEffect(() => {
    loadAccess()
  }, [id, accessScope])

  useEffect(() => {
    api('/cache').then(d => { if (d.data?.config) setCacheCfg(d.data.config) }).catch(()=>{})
    api('/waf/settings').then(d => { if (d.data?.engine) setGlobalWafEngine(d.data.engine) }).catch(()=>{})
  }, [])

  useEffect(() => {
    if (accessScope !== 'site' && !locations.find(l => l.id === accessScope)) {
      setAccessScope('site')
    }
  }, [locations])

  useEffect(() => {
    if (!leEmail && form.cert_id) {
      const c = certs.find(x => x.id === form.cert_id)
      if (c?.email) setLeEmail(c.email)
    }
  }, [form.cert_id, certs])

  const tmpl = templates.find(t => t.id === form.template_id) || null
  const globalCache = {
    enabled: cacheCfg ? !!cacheCfg.enabled : true,
    ttl_seconds: positiveOr(cacheCfg?.ttl_seconds, 60),
    max_object_kb: positiveOr(cacheCfg?.max_object_kb, 256),
  }
  const siteDefaults = {
    ...SITE_DEFAULTS,
    cache_enabled: globalCache.enabled,
    cache_ttl: globalCache.ttl_seconds,
    cache_max_object_kb: globalCache.max_object_kb,
    waf_engine: globalWafEngine || 'regex',
  }
  // Value a site inherits from its template, falling back to the effective default.
  const siteInherited = (k) => {
    const tv = tmpl ? tmpl[k] : undefined
    return (tv !== null && tv !== undefined) ? tv : siteDefaults[k]
  }
  // Effective value of the site including overrides (what a location inherits).
  const siteEffective = (k) => {
    const sv = form[k]
    return (sv !== null && sv !== undefined) ? sv : siteInherited(k)
  }
  const siteWafEngine = (form.waf_engine && form.waf_engine !== 'inherit') ? form.waf_engine : (globalWafEngine || 'regex')
  const siteWafMode = siteEffective('waf_mode')
  const siteGeoIPMode = siteEffective('geoip_mode')
  const siteGeoIPCountries = siteEffective('geoip_countries') || []
  const siteCacheTTL = positiveOr(siteEffective('cache_ttl'), globalCache.ttl_seconds)
  const siteCacheMaxObjectKB = positiveOr(siteEffective('cache_max_object_kb'), globalCache.max_object_kb)
  const siteHSTSMaxAge = positiveOr(siteEffective('hsts_max_age'), SITE_DEFAULTS.hsts_max_age)
  const inheritedCacheTTL = positiveOr(siteInherited('cache_ttl'), globalCache.ttl_seconds)
  const inheritedCacheMaxObjectKB = positiveOr(siteInherited('cache_max_object_kb'), globalCache.max_object_kb)
  const inheritedHSTSMaxAge = positiveOr(siteInherited('hsts_max_age'), SITE_DEFAULTS.hsts_max_age)
  const resolveMethods = (mode, methods, tplMode, tplMethods) => {
    if (mode && mode !== 'inherit') return { mode, methods: methods || [] }
    if (tplMode && tplMode !== 'inherit') {
      return tplMode === 'custom' ? { mode: 'custom', methods: tplMethods || [] } : { mode: tplMode, methods: [] }
    }
    return { mode: 'all', methods: [] }
  }
  const siteMethodsInherited = resolveMethods('inherit', [], tmpl?.methods_mode, tmpl?.allowed_methods)
  const siteMethods = (form.methods_mode && form.methods_mode !== 'inherit')
    ? { mode: form.methods_mode, methods: form.allowed_methods || [] }
    : siteMethodsInherited
  const certMode = form.cert_mode === 'per_domain' ? 'per_domain' : 'combined'
  const currentCert = form.cert_id ? certs.find(c => c.id === form.cert_id) : null
  const isACMECert = (c) => c && (c.source === 'letsencrypt' || c.source === 'acme')
  const certProviderLabel = (c) => {
    if (!c) return '—'
    if (c.source === 'letsencrypt') return "Let's Encrypt"
    if (c.source === 'acme') return acmeProviders.find(p => p.id === c.acme_provider_id)?.name || t('Unbekannt')
    if (c.source === 'manual') return t('Manuell')
    if (c.source === 'selfsigned') return 'Self-Signed'
    return c.issuer || '—'
  }
  const certHeading = currentCert && currentCert.source !== 'letsencrypt' ? t('TLS-Zertifikat') : "Let's Encrypt"
  const issueDomains = splitDomainList(`${form.domain || ''},${form.extra_domains || ''}`)
  const hasLocal = issueDomains.some(isLocalDomain)
  const activeACMEProviders = acmeProviders.filter(p => p.enabled !== false)
  const siteDomainGroups = (() => {
    const hosts = [...new Set(issueDomains.map(d => d.trim().toLowerCase().replace(/\.$/, '')).filter(Boolean))]
    const set = new Set(hosts)
    const seen = new Set()
    const groups = []
    for (const host of hosts) {
      if (seen.has(host)) continue
      if (host.startsWith('www.')) {
        const base = host.slice(4)
        if (base && set.has(base)) {
          seen.add(base); seen.add(host)
          groups.push({ key: base, domains: [base, host] })
          continue
        }
      } else if (set.has('www.' + host)) {
        seen.add(host); seen.add('www.' + host)
        groups.push({ key: host, domains: [host, 'www.' + host] })
        continue
      }
      seen.add(host)
      groups.push({ key: host, domains: [host] })
    }
    return groups
  })()
  const tenantCerts = certs
    .filter(c => (c.source === 'manual' || c.source === 'selfsigned') && c.tenant_id === form.tenant_id)
    .slice()
    .sort((a, b) => String(a.domain || '').localeCompare(String(b.domain || '')) || String(a.id || '').localeCompare(String(b.id || '')))
  const certNameCoversHost = (name, host) => {
    const n = String(name || '').trim().toLowerCase().replace(/\.$/, '')
    const h = String(host || '').trim().toLowerCase().replace(/\.$/, '')
    if (!n || !h) return false
    if (n === h) return true
    if (n.startsWith('*.')) {
      const suffix = n.slice(1)
      return h.endsWith(suffix) && h.length > suffix.length && !h.slice(0, h.length - suffix.length).includes('.')
    }
    return false
  }
  const certCoversDomains = (c, domains) => {
    const names = (c.domains && c.domains.length ? c.domains : [c.domain])
    return domains.every(d => names.some(n => certNameCoversHost(n, d)))
  }
  const matchingManualCert = (domains) => {
    const now = Date.now()
    const timeVal = (c) => c.not_after ? (new Date(c.not_after).getTime() || 0) : 0
    const candidates = tenantCerts.filter(c => {
      if (c.not_after && timeVal(c) <= now) return false
      return certCoversDomains(c, domains)
    })
    candidates.sort((a, b) => {
      const av = a.source === 'manual' ? 0 : 1
      const bv = b.source === 'manual' ? 0 : 1
      if (av !== bv) return av - bv
      return timeVal(b) - timeVal(a)
    })
    return candidates[0] || null
  }
  const groupSelection = (key) => {
    if (groupProviders[key]) return groupProviders[key]
    const existing = certs.find(c => c.site_id === id && c.acme_group_key === key && isACMECert(c))
    if (existing) return existing.source === 'letsencrypt' ? 'letsencrypt' : (existing.acme_provider_id || 'letsencrypt')
    return 'letsencrypt'
  }
  const certForGroup = (key) => {
    const sel = groupSelection(key)
    if (sel === 'none' || sel === 'manual') return null
    if (sel.startsWith('manual:')) return certs.find(c => c.id === sel.slice(7)) || null
    return certs.find(c => c.site_id === id && c.acme_group_key === key && isACMECert(c)) || null
  }
  const groupProviderValue = groupSelection
  const perDomainHasCustomChoice = siteDomainGroups.some(g => {
    const sel = groupSelection(g.key)
    return sel === 'none' || sel === 'manual' || sel.startsWith('manual:')
  })

  const clearSiteCache = async () => {
    setCacheMsg(''); setCacheBusy(true)
    try {
      await api('/cache/clear', { method: 'POST', body: JSON.stringify({ site_id: id }) })
      setCacheMsg('Cache dieser Site geleert.')
    } catch (e) { setCacheMsg('Fehler: ' + e.message) } finally { setCacheBusy(false) }
  }

  const saveUser = async (e) => {
    e.preventDefault(); setUserErr('')
    try {
      const base = accessBase()
      if (userEditing) {
        const payload = { username: userForm.username, active: userForm.active }
        if (userForm.password) payload.password = userForm.password
        await api(base+'/users/'+userEditing, { method:'PUT', body: JSON.stringify(payload) })
      } else {
        await api(base+'/users', { method:'POST', body: JSON.stringify(userForm) })
      }
      setUserForm({ username:'', password:'', active:true }); setUserEditing(null); loadAccess()
    } catch(e) { setUserErr(e.message) }
  }
  const editUser = (u) => { setUserEditing(u.id); setUserForm({ username:u.username, password:'', active:u.active }); setUserErr('') }
  const delUser = async (uid) => { if (!confirm('Benutzer löschen?')) return; await api(accessBase()+'/users/'+uid, { method:'DELETE' }); loadAccess() }

  const saveRule = async (e) => {
    e.preventDefault(); setRuleErr('')
    try {
      const base = accessBase()
      if (ruleEditing) await api(base+'/ip-rules/'+ruleEditing, { method:'PUT', body: JSON.stringify(ruleForm) })
      else await api(base+'/ip-rules', { method:'POST', body: JSON.stringify(ruleForm) })
      setRuleForm({ kind:'allow', value:'', note:'' }); setRuleEditing(null); loadAccess()
    } catch(e) { setRuleErr(e.message) }
  }
  const editRule = (r) => { setRuleEditing(r.id); setRuleForm({ kind:r.kind, value:r.value, note:r.note||'' }); setRuleErr('') }
  const delRule = async (rid) => { if (!confirm('Regel löschen?')) return; await api(accessBase()+'/ip-rules/'+rid, { method:'DELETE' }); loadAccess() }

  const saveLocation = async () => {
    if (!locForm) return
    setLocErr(''); setLocBusy(true)
    try {
      const payload = {
        path_prefix: locForm.path_prefix,
        enabled: locForm.enabled,
        upstream_url: locForm.upstream_url || null,
        upstream_host: locForm.upstream_host || null,
        upstream_auto_scheme: locForm.upstream_auto_scheme,
        upstream_sni_from_host: locForm.upstream_sni_from_host,
        upstream_insecure_skip_verify: locForm.upstream_insecure_skip_verify,
        auth_enabled: locForm.auth_enabled,
        waf_mode: locForm.waf_mode,
        waf_engine: locForm.waf_engine || 'inherit',
        custom_filters: locForm.custom_filters,
        auth_users_mode: locForm.auth_users_mode || 'inherit',
        ip_rules_mode: locForm.ip_rules_mode || 'inherit',
        cache_enabled: locForm.cache_enabled,
        cache_ttl: locForm.cache_ttl,
        cache_max_object_kb: locForm.cache_max_object_kb,
        rate_limit_rps: locForm.rate_limit_rps,
        rate_limit_burst: locForm.rate_limit_burst,
        geoip_enabled: locForm.geoip_enabled,
        geoip_mode: locForm.geoip_mode || null,
        geoip_countries: locForm.geoip_countries,
        http3_enabled: locForm.http3_enabled,
        methods_mode: locForm.methods_mode || 'inherit',
        allowed_methods: locForm.allowed_methods || [],
        bot_mode: locForm.bot_mode || 'inherit',
        bot_allow: locForm.bot_allow || [],
        bot_block: locForm.bot_block || [],
        bot_verify: locForm.bot_verify,
        bot_exempt: locForm.bot_exempt,
        bot_geo_exempt: locForm.bot_geo_exempt,
        custom_bots_mode: locForm.custom_bots_mode || 'inherit',
        custom_bots: locForm.custom_bots || [],
        redirects: locForm.redirects,
      }
      if (locForm.id) await api('/sites/'+id+'/locations/'+locForm.id, { method:'PUT', body: JSON.stringify(payload) })
      else await api('/sites/'+id+'/locations', { method:'POST', body: JSON.stringify(payload) })
      setLocForm(null); loadLocations()
    } catch(e) { setLocErr(e.message) } finally { setLocBusy(false) }
  }
  const delLocation = async (lid) => {
    if (!confirm('Location löschen?')) return
    try { await api('/sites/'+id+'/locations/'+lid, { method:'DELETE' }); loadLocations() }
    catch(e) { setLocErr(e.message) }
  }
  const inherited = (k) => (form[k] !== null && form[k] !== undefined) ? form[k] : (tmpl ? tmpl[k] : null)
  const siteBotMode = (form.bot_mode && form.bot_mode !== 'inherit') ? form.bot_mode : (tmpl?.bot_mode || 'off')
  const siteBotAllow = (form.bot_mode && form.bot_mode !== 'inherit') ? (form.bot_allow || []) : (tmpl?.bot_allow || [])
  const siteBotBlock = (form.bot_mode && form.bot_mode !== 'inherit') ? (form.bot_block || []) : (tmpl?.bot_block || [])
  const siteBotVerify = form.bot_verify ?? tmpl?.bot_verify ?? true
  const siteBotExempt = form.bot_exempt ?? tmpl?.bot_exempt ?? true
  const siteBotGeoExempt = form.bot_geo_exempt ?? tmpl?.bot_geo_exempt ?? false
  const siteCustomBotsMode = (form.custom_bots_mode && form.custom_bots_mode !== 'inherit') ? form.custom_bots_mode : (tmpl?.custom_bots_mode || 'own')
  const siteCustomBots = (form.custom_bots_mode && form.custom_bots_mode !== 'inherit') ? (form.custom_bots || []) : (tmpl?.custom_bots || [])

  const save = async () => {
    setErr(''); setSaving(true)
    try {
      let customHeaders = null
      if (form.custom_headers !== null) {
        try {
          customHeaders = JSON.parse(customHeadersText || '{}')
        } catch {
          setErr(t('Ungültiges JSON für Custom Headers')); setSaving(false); return
        }
        if (customHeaders === null || typeof customHeaders !== 'object' || Array.isArray(customHeaders) ||
            Object.values(customHeaders).some(v => typeof v !== 'string')) {
          setErr(t('Custom Headers müssen ein JSON-Objekt mit String-Werten sein')); setSaving(false); return
        }
      }
      const extraDomains = splitDomainList(form.extra_domains)
      setForm(prev => ({ ...prev, extra_domains: extraDomains.join(', ') }))
      const payload = {
        ...form,
        custom_headers: customHeaders,
        extra_domains: extraDomains,
        template_id: form.template_id || null,
        cert_id: form.cert_id || null,
        tenant_id: isSuper ? form.tenant_id : myTenantId,
      }
      if (!payload.tenant_id) { setErr('Tenant erforderlich'); setSaving(false); return }
      if (isNew) {
        const d = await api('/sites', { method:'POST', body: JSON.stringify(payload) })
        nav('/sites/'+d.data.id)
      } else {
        await api('/sites/'+id, { method:'PUT', body: JSON.stringify(payload) })
        setSaved(true); setTimeout(()=>setSaved(false), 2000)
      }
    } catch(e) { setErr(e.message) } finally { setSaving(false) }
  }

  const applyApacheDomains = () => {
    const found = extractDomainsFromConfig(apacheConfigText)
    if (found.length === 0) {
      setApacheMsg(t('Keine Domains in der Konfiguration gefunden.'))
      return
    }
    const primary = String(form.domain || '').trim().toLowerCase()
    const current = splitDomainList(form.extra_domains)
    const existing = new Set(current.map(d => d.toLowerCase()))
    const additions = found.filter(d => d.toLowerCase() !== primary && !existing.has(d.toLowerCase()))
    if (additions.length === 0) {
      setApacheMsg(t('Keine neuen Domains gefunden.'))
      return
    }
    setForm(prev => ({ ...prev, extra_domains: [...current, ...additions].join(', ') }))
    setApacheMsg(t('{count} Domains übernommen.', { count: additions.length }))
  }

  const issueLE = async () => {
    setLeMsg(''); setLeBusy(true)
    try {
      let resolvedGroupProviders = groupProviders
      if (certMode === 'per_domain') {
        resolvedGroupProviders = { ...groupProviders }
        for (const g of siteDomainGroups) {
          const sel = groupSelection(g.key)
          if (sel === 'manual') {
            const match = matchingManualCert(g.domains)
            resolvedGroupProviders[g.key] = match ? 'manual:' + match.id : 'manual'
          } else if (sel) {
            resolvedGroupProviders[g.key] = sel
          }
        }
        setGroupProviders(resolvedGroupProviders)
        const pendingManual = siteDomainGroups.find(g => {
          const sel = resolvedGroupProviders[g.key]
          return sel === 'manual' || (sel.startsWith('manual:') && !certs.some(c => c.id === sel.slice(7)))
        })
        if (pendingManual) {
          setLeMsg('Fehler: ' + t('Bitte für alle Manuell-Gruppen ein Zertifikat auswählen.'))
          return
        }
      }
      const body = {
        site_id: id,
        email: leEmail,
        acme_provider_id: acmeProvider || 'letsencrypt',
        mode: certMode,
      }
      if (certMode === 'per_domain') body.group_providers = resolvedGroupProviders
      const r = await api('/certificates/issue', { method:'POST', body: JSON.stringify(body) })
      if (certMode === 'per_domain' && r.data?.results) {
        const results = r.data.results || []
        const ok = results.filter(x => x.ok).length
        const errs = results.filter(x => !x.ok).map(x => `${x.domains.join(', ')}: ${x.error}`)
        if (r.data.status === 'issued') {
          setLeMsg(t('Einzelzertifikate angewendet: {count} Gruppen.', { count: ok }))
        } else if (r.data.status === 'partial') {
          setLeMsg('Fehler: ' + t('Teilweise ausgestellt: {ok} von {total} Gruppen.', { ok, total: results.length }) + (errs.length ? ' – ' + errs.join('; ') : '') + ' – ' + t('Einstellungen wurden gespeichert.'))
        } else {
          setLeMsg('Fehler: ' + (errs.join('; ') || t('Ausstellung fehlgeschlagen.')) + ' – ' + t('Einstellungen wurden gespeichert.'))
        }
      } else {
        setLeMsg('Zertifikat ausgestellt für: ' + (r.data.domains || []).join(', ') + ((r.data.excluded && r.data.excluded.length) ? ' (ausgeschlossen: ' + r.data.excluded.join(', ') + ')' : ''))
      }
      const d = await api('/sites/'+id); applySite(d.data)
      loadCerts()
    } catch(e) { setLeMsg('Fehler: ' + e.message) } finally { setLeBusy(false) }
  }

  const createSelfSigned = async () => {
    setSelfMsg(''); setSelfBusy(true)
    try {
      const r = await api('/certificates/self-signed', { method:'POST', body: JSON.stringify({ site_id: id, validity_days: 365, key_type: 'ec256' }) })
      setSelfMsg(t('Selbstsigniertes Zertifikat erstellt: {domain}', { domain: r.data.domain }))
      const d = await api('/sites/'+id); applySite(d.data)
      loadCerts()
    } catch(e) { setSelfMsg('Fehler: ' + e.message) } finally { setSelfBusy(false) }
  }

  const del = async () => {
    if (!confirm('Site wirklich löschen?')) return
    await api('/sites/'+id, { method:'DELETE' })
    nav('/sites')
  }

  const exportMd = async () => {
    try {
      const token = getToken()
      const res = await fetch('/api/v1/sites/' + id + '/export', {
        headers: token ? { Authorization: 'Bearer ' + token } : {},
      })
      if (!res.ok) throw new Error(res.statusText || 'Export fehlgeschlagen')
      const blob = await res.blob()
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'site-' + (form.domain || 'site') + '.md'
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    } catch (e) { setErr('Export: ' + e.message) }
  }

  if (loading) return <Spinner />

  return (
    <div className="max-w-5xl space-y-4">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <button onClick={()=>nav('/sites')} className="p-2 rounded-lg hover:bg-slate-200 text-slate-500"><Icon name="chevron" className="w-5 h-5" stroke /></button>
          <div>
            <h2 className="text-xl font-bold text-slate-800">{isNew ? t('Neue Site') : form.domain}</h2>
            {!isNew && <div className="text-sm text-slate-500">{t('Site-Konfiguration')}</div>}
          </div>
        </div>
        <div className="flex gap-2">
          {!isNew && <Button variant="secondary" onClick={exportMd}><Icon name="download" className="w-4 h-4" stroke /> {t('Markdown exportieren')}</Button>}
          {!isNew && <Button variant="danger" onClick={del}><Icon name="trash" className="w-4 h-4" stroke /> {t('Löschen')}</Button>}
          <Button onClick={save} disabled={saving}>{saving?t('Speichern...'):(isNew?t('Erstellen'):t('Speichern'))}</Button>
        </div>
      </div>

      {err && <Alert variant="error">{err}</Alert>}
      {saved && <Alert variant="success">{t('Gespeichert.')}</Alert>}

      <div className="bg-white rounded-xl border border-slate-200 shadow-sm">
        <div className="flex flex-wrap gap-1 px-2 border-b border-slate-100">
          {TABS.map(t => (
            <button key={t.id} onClick={()=>setTab(t.id)}
              className={`px-3 py-2.5 text-sm font-medium whitespace-nowrap border-b-2 ${tab===t.id?'border-indigo-600 text-indigo-600':'border-transparent text-slate-500 hover:text-slate-700'}`}>
              {t.label}
            </button>
          ))}
        </div>

        <div className="p-6 space-y-5">
          {tab === 'general' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
              <Field label={t('Primary Domain')}><Input value={form.domain} onChange={e=>setForm({...form,domain:e.target.value})} placeholder="example.com" /></Field>
              <Field label="Tenant">
                {isSuper ? (
                  <Select value={form.tenant_id} onChange={e=>setForm({...form,tenant_id:e.target.value})}>
                    <option value="">{t('— wählen —')}</option>
                    {tenants.map(t=><option key={t.id} value={t.id}>{t.name}</option>)}
                  </Select>
                ) : (
                  <Select value={myTenantId} disabled>{tenants.filter(tn=>tn.id===myTenantId).map(tn=><option key={tn.id} value={tn.id}>{tn.name}</option>)}</Select>
                )}
              </Field>
              <Field label="Template">
                <Select value={form.template_id} onChange={e=>setForm({...form,template_id:e.target.value})}>
                  <option value="">{t('Kein Template')}</option>
                  {templates.map(t=><option key={t.id} value={t.id}>{t.name}</option>)}
                </Select>
              </Field>
              <Field label="Status">
                <div className="pt-2"><Toggle checked={form.enabled} onChange={v=>setForm({...form,enabled:v})} label={form.enabled?t('Aktiv'):t('Deaktiviert')} /></div>
              </Field>
              <Field label={t('Bemerkung')} className="sm:col-span-2">
                <Textarea value={form.notes} onChange={e=>setForm({...form,notes:e.target.value})} rows={3} placeholder={t('Optionale Notiz zur Site...')} />
              </Field>
            </div>
          )}

          {tab === 'domains' && (
            <div className="space-y-5">
              <Field label={t('Primary Domain')} hint={t('Die Haupt-Domain dieser Site.')}><Input value={form.domain} onChange={e=>setForm({...form,domain:e.target.value})} /></Field>
              <Field label={t('Alias-Domains')} hint={t('Komma-, Leerzeichen- oder zeilengetrennt, z.B. www.example.com shop.example.com')}><Input value={form.extra_domains} onChange={e=>setForm({...form,extra_domains:e.target.value})} onBlur={()=>setForm(prev=>({...prev, extra_domains: splitDomainList(prev.extra_domains).join(', ')}))} placeholder="www.example.com, api.example.com" /></Field>
              <Field label={t('Webserver-Konfiguration (Snippet)')} hint={t('Apache-, nginx- oder LiteSpeed-Konfiguration einfügen (ServerName/ServerAlias, server_name, vhDomain/vhAliases); die Domains werden in die Alias-Domains übernommen.')}>
                <Textarea value={apacheConfigText} onChange={e=>{ setApacheConfigText(e.target.value); setApacheMsg('') }} rows={5}
                  placeholder={'<VirtualHost *:443>\n  ServerName example.com\n  ServerAlias www.example.com shop.example.com\n</VirtualHost>\n\nserver {\n  server_name example.com www.example.com;\n}'} />
              </Field>
              <div className="flex flex-wrap items-center gap-2 -mt-3">
                <Button type="button" variant="secondary" size="sm" onClick={applyApacheDomains} disabled={!apacheConfigText.trim()}>
                  <Icon name="download" className="w-4 h-4" stroke /> {t('Domains übernehmen')}
                </Button>
                {apacheMsg && <span className="text-xs text-slate-500">{apacheMsg}</span>}
              </div>
              <Alert variant="info">{t('Nach Änderung der Domains speichern und im Tab „TLS & Zertifikat" neu ausstellen, damit die neuen Domains im Zertifikat enthalten sind.')}</Alert>
            </div>
          )}

          {tab === 'locations' && (
            <div className="space-y-4">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="font-semibold text-slate-800">{t('Pfad-Locations')}</div>
                  <div className="text-sm text-slate-500">{t('Eigene Konfiguration für Unterpfade. Längster passender Prefix gewinnt.')}</div>
                </div>
                <Button onClick={()=>{ setLocErr(''); setLocForm(emptyLocation()) }} disabled={isNew}>{t('Location hinzufügen')}</Button>
              </div>

              {isNew ? <Alert variant="info">{t('Site zuerst speichern, dann Locations anlegen.')}</Alert> : locations.length === 0 ? (
                <div className="text-sm text-slate-400 rounded-lg border border-dashed border-slate-200 p-6 text-center">{t('Noch keine Locations. Ohne Location gilt die Site-Konfiguration für alle Pfade.')}</div>
              ) : (
                <div className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                  {locations.map(l => (
                    <div key={l.id} className="p-4 flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="font-mono text-sm font-semibold text-slate-800">{l.path_prefix}</span>
                          {!l.enabled && <Badge variant="slate">{t('deaktiviert')}</Badge>}
                          {l.auth_enabled !== null && <Badge variant={l.auth_enabled?'green':'slate'}>Auth {l.auth_enabled?'an':'aus'}</Badge>}
                          {l.cache_enabled !== null && <Badge variant={l.cache_enabled?'blue':'slate'}>Cache {l.cache_enabled?'an':'aus'}</Badge>}
                          {l.geoip_enabled !== null && <Badge variant={l.geoip_enabled?'amber':'slate'}>GeoIP {l.geoip_enabled?'an':'aus'}</Badge>}
                          {l.rate_limit_rps !== null && <Badge variant="indigo">Limit {l.rate_limit_rps} rps</Badge>}
                          {l.auth_users_mode === 'own' && <Badge variant="blue">{t('eigene Benutzer')}</Badge>}
                          {l.ip_rules_mode === 'own' && <Badge variant="blue">{t('eigene IP-Regeln')}</Badge>}
                        </div>
                        <div className="text-xs text-slate-500 mt-1 truncate">
                          Upstream: {l.upstream_url || 'von der Site'} {l.upstream_host ? '· Host: ' + l.upstream_host : ''}
                        </div>
                      </div>
                      <div className="flex items-center shrink-0">
                        <button onClick={()=>{ setLocErr(''); setLocForm({ ...emptyLocation(), ...l }) }} className="p-1.5 text-slate-400 hover:text-indigo-600"><Icon name="edit" className="w-4 h-4" stroke /></button>
                        <button onClick={()=>delLocation(l.id)} className="p-1.5 text-slate-400 hover:text-red-600"><Icon name="trash" className="w-4 h-4" stroke /></button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
              {locErr && !locForm && <div className="text-sm text-red-600">{locErr}</div>}
              <Alert variant="info">{t('Locations erben nicht gesetzte Werte von der Site bzw. dem Template. Der längste Prefix gewinnt: /api matcht /api und /api/v1, aber nicht /apix.')}</Alert>
            </div>
          )}

          {tab === 'tls' && (
            <div className="space-y-6">
              <div className="rounded-lg border border-slate-200 p-4">
                <div className="flex items-center justify-between mb-2">
                  <h4 className="font-semibold text-slate-800">{certHeading}</h4>
                  {currentCert ? <Badge variant="green">{t('Zertifikat aktiv')}</Badge> : <Badge variant="slate">{t('kein Zertifikat')}</Badge>}
                </div>
                {currentCert && (
                  <div className="text-sm text-slate-600 mb-3">
                    {currentCert.domain} · {certProviderLabel(currentCert)} · {t('gültig bis')} {currentCert.not_after ? new Date(currentCert.not_after).toLocaleDateString() : '—'} · {currentCert.issuer}
                  </div>
                )}
                <div className="text-sm text-slate-600 mb-1">{t('Site-Domains und Alias-Domains:')}</div>
                <div className="flex flex-wrap gap-1 mb-3">
                  {issueDomains.length === 0 && <span className="text-sm text-slate-400">—</span>}
                  {issueDomains.map(d => (
                    <Badge key={d} variant={isLocalDomain(d)?'amber':'indigo'}>{d}</Badge>
                  ))}
                </div>
                {hasLocal && (
                  <div className="mb-3"><Alert variant="warn">{t('Lokale/Test-Domains (z.B. .local) werden von ACME-Anbietern nicht validiert und bei der Ausstellung ausgeschlossen.')}</Alert></div>
                )}
                {isNew ? (
                  <Alert variant="info">{t('Site zuerst speichern, dann Zertifikat ausstellen.')}</Alert>
                ) : (
                  <>
                    <div className="flex flex-wrap items-end gap-2">
                      <div className="flex-1 min-w-[220px]">
                        <label className="text-sm text-slate-600 mb-1 block">{t('E-Mail für ACME (optional)')}</label>
                        <Input value={leEmail} onChange={e=>setLeEmail(e.target.value)} placeholder={t('leer lassen ist erlaubt')} />
                      </div>
                      <Field label={t('Zertifikatstyp')}>
                        <Select value={certMode} onChange={e=>setForm({...form, cert_mode: e.target.value})}>
                          <option value="combined">{t('Gemeinsam (alle Domains)')}</option>
                          <option value="per_domain">{t('Einzelzertifikate pro Domain')}</option>
                        </Select>
                      </Field>
                      {certMode === 'combined' && (
                        <Field label={t('ACME-Anbieter')}>
                          <Select value={acmeProvider} onChange={e=>setAcmeProvider(e.target.value)}>
                            <option value="letsencrypt">Let's Encrypt</option>
                            {activeACMEProviders.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
                          </Select>
                        </Field>
                      )}
                      {certMode === 'combined' && (
                        <Button variant="success" onClick={issueLE} disabled={leBusy || issueDomains.length === 0}>
                          <Icon name="certs" className="w-4 h-4" /> {leBusy ? t('Stelle aus...') : (currentCert ? t('Neu ausstellen') : t('Ausstellen'))}
                        </Button>
                      )}
                    </div>
                    {certMode === 'per_domain' && (
                      <div className="mt-4 space-y-3">
                        <div className="text-xs text-slate-500">{t('Pro Domain-Gruppe wird ein eigenes Zertifikat ausgestellt. Domain und www werden nur gemeinsam gruppiert, wenn www als Alias eingetragen ist; es werden keine Namen automatisch ergänzt. Wildcards benötigen DNS-01 und werden noch nicht unterstützt.')}</div>
                        <div className="text-xs text-slate-500">{t('Pro Gruppe kann zusätzlich „Manuell“ gewählt werden: über „Zertifikat zuweisen“ wird ein manuelles oder selbstsigniertes Zertifikat des Tenants ausgewählt (ohne Domain-Filter). „Kein Zertifikat“ überspringt die Gruppe.')}</div>
                        {siteDomainGroups.length === 0 ? (
                          <div className="text-sm text-slate-400">{t('Keine Domains konfiguriert.')}</div>
                        ) : siteDomainGroups.map(g => {
                          const gc = certForGroup(g.key)
                          const sel = groupProviderValue(g.key)
                          const modeSel = sel.startsWith('manual:') ? 'manual' : sel
                          const manualStatus = sel.startsWith('manual:') && !gc
                            ? t('Zertifikat nicht gefunden')
                            : (modeSel === 'manual' ? t('Noch kein Zertifikat zugewiesen') : '')
                          return (
                            <div key={g.key} className="rounded-lg border border-slate-200 p-3 flex flex-col sm:flex-row sm:items-center gap-3">
                              <div className="flex-1 min-w-0">
                                <div className="flex flex-wrap gap-1">
                                  {g.domains.map(d => <Badge key={d} variant={isLocalDomain(d)?'amber':'indigo'}>{d}</Badge>)}
                                </div>
                                <div className="text-xs text-slate-500 mt-1">
                                  {sel === 'none'
                                    ? t('Kein Zertifikat ausgewählt')
                                    : modeSel === 'manual'
                                      ? (gc
                                          ? `${certProviderLabel(gc)} · ${gc.issuer || '—'} · ${t('gültig bis')} ${gc.not_after ? new Date(gc.not_after).toLocaleDateString() : '—'}`
                                          : manualStatus)
                                      : gc
                                        ? `${certProviderLabel(gc)} · ${gc.issuer || '—'} · ${t('gültig bis')} ${gc.not_after ? new Date(gc.not_after).toLocaleDateString() : '—'}`
                                        : t('Noch kein Einzelzertifikat')}
                                </div>
                              </div>
                              <div className="sm:w-72 space-y-2">
                                <Select value={modeSel} onChange={e=>{
                                  const value = e.target.value
                                  if (value === 'manual') {
                                    const match = matchingManualCert(g.domains)
                                    setGroupProviders(prev => ({ ...prev, [g.key]: match ? 'manual:' + match.id : 'manual' }))
                                  } else {
                                    setGroupProviders(prev => ({ ...prev, [g.key]: value }))
                                  }
                                }}>
                                  <option value="letsencrypt">Let's Encrypt</option>
                                  {activeACMEProviders.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
                                  <option value="manual">{t('Manuell')}</option>
                                  <option value="none">{t('Kein Zertifikat')}</option>
                                </Select>
                                {modeSel === 'manual' && (
                                  <Button type="button" variant="secondary" size="sm" className="w-full" onClick={()=>setCertPickerGroup(g.key)}>
                                    <Icon name="certs" className="w-4 h-4" /> {gc ? t('Zertifikat ändern') : t('Zertifikat zuweisen')}
                                  </Button>
                                )}
                              </div>
                            </div>
                          )
                        })}
                        <Button variant="success" onClick={issueLE} disabled={leBusy || siteDomainGroups.length === 0}>
                          <Icon name="certs" className="w-4 h-4" /> {leBusy ? t('Stelle aus...') : (perDomainHasCustomChoice ? t('Einzelzertifikate anwenden') : t('Einzelzertifikate ausstellen'))}
                        </Button>
                      </div>
                    )}
                  </>
                )}
                {leMsg && <div className={`text-sm mt-2 ${leMsg.startsWith('Fehler')?'text-red-600':'text-emerald-600'}`}>{leMsg}</div>}
                {!isNew && (
                  <div className="mt-3 pt-3 border-t border-slate-100 flex flex-wrap items-center justify-between gap-2">
                    <div className="text-sm text-slate-600">{t('Self-Signed für diese Site erstellen (Domain + Aliasse).')}</div>
                    <Button variant="secondary" onClick={createSelfSigned} disabled={selfBusy}>
                      <Icon name="certs" className="w-4 h-4" /> {selfBusy ? t('Erstelle...') : t('Self-Signed erstellen')}
                    </Button>
                  </div>
                )}
                {selfMsg && <div className={`text-sm mt-2 ${selfMsg.startsWith('Fehler')?'text-red-600':'text-emerald-600'}`}>{selfMsg}</div>}
              </div>

              {certMode === 'combined' && (
                <Field label={t('Manuelles Zertifikat')}>
                  <Select value={form.cert_id||''} onChange={e=>setForm({...form,cert_id:e.target.value})}>
                    <option value="">{t('Kein Zertifikat')}</option>
                    {certs.map(c=><option key={c.id} value={c.id}>{c.domain} ({c.source})</option>)}
                  </Select>
                </Field>
              )}

              <div className="divide-y divide-slate-100">
                <div>
                  <Tri label="Force HTTPS" value={form.force_https} onChange={v=>setForm({...form,force_https:v})} effectiveValue={siteInherited('force_https')} />
                  <div className="text-xs text-slate-400 pb-2 -mt-1">{t('Force HTTPS leitet nur Domains mit vorhandenem Zertifikat auf HTTPS um; Domains ohne Zertifikat bleiben per HTTP erreichbar.')}</div>
                </div>
                <Tri label="HSTS" value={form.hsts_enabled} onChange={v=>setForm({...form,hsts_enabled:v})} effectiveValue={siteInherited('hsts_enabled')} />
                <div className="pt-3"><InheritNumber label={t('HSTS Max Age (s)')} value={form.hsts_max_age} onChange={v=>setForm({...form,hsts_max_age:v})} effectiveValue={inheritedHSTSMaxAge} /></div>
              </div>
            </div>
          )}

          {tab === 'http' && (
            <div className="space-y-2 divide-y divide-slate-100">
              <Tri label="HTTP/2" value={form.http2_enabled} onChange={v=>setForm({...form,http2_enabled:v})} effectiveValue={siteInherited('http2_enabled')} />
              <Tri label="HTTP/3 (QUIC)" value={form.http3_enabled} onChange={v=>setForm({...form,http3_enabled:v})} effectiveValue={siteInherited('http3_enabled')} />
              <Tri label="WebSocket" value={form.websocket_enabled} onChange={v=>setForm({...form,websocket_enabled:v})} effectiveValue={siteInherited('websocket_enabled')} />
              <Tri label="Compression" value={form.compression_enabled} onChange={v=>setForm({...form,compression_enabled:v})} effectiveValue={siteInherited('compression_enabled')} />
              <div className="pt-3">
                <MethodsEditor
                  mode={form.methods_mode}
                  methods={form.allowed_methods}
                  inherited={siteMethodsInherited}
                  onChange={({ mode, methods }) => setForm({ ...form, methods_mode: mode, allowed_methods: methods })}
                />
              </div>
            </div>
          )}

          {tab === 'redirects' && (
            <RedirectEditor
              rules={form.redirects || []}
              onChange={v => setForm({ ...form, redirects: v || [] })}
            />
          )}

          {tab === 'maintenance' && (
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <div className="text-sm font-medium text-slate-700">{t('Wartungsmodus')}</div>
                  <div className="text-xs text-slate-500">{t('Globale Allowlist und Site-IP-Allowlist bleiben erreichbar.')}</div>
                </div>
                <Toggle checked={!!form.maintenance_enabled} onChange={v => setForm({ ...form, maintenance_enabled: v })} label={form.maintenance_enabled ? t('an') : t('aus')} />
              </div>
              <Field label={t('Retry-After (Sekunden)')} hint={t('1 bis 86400. Wird als HTTP-Header gesendet.')}>
                <Input type="number" min="1" max="86400" value={form.maintenance_retry_after || 3600}
                  onChange={e => setForm({ ...form, maintenance_retry_after: Number(e.target.value) || 3600 })} />
              </Field>
              <Field label={t('Eigene Wartungsseite (HTML)')} hint={t('Leer = eingebaute Standardseite. Platzhalter: {{site}}, {{retry_after}}.')}>
                <Textarea value={form.maintenance_page || ''} onChange={e => setForm({ ...form, maintenance_page: e.target.value })} rows={10} />
              </Field>
              <Button variant="secondary" onClick={() => setForm({ ...form, maintenance_page: DEFAULT_MAINTENANCE_PAGE })}>
                {t('Standardseite einsetzen')}
              </Button>
            </div>
          )}

          {tab === 'geoip' && (
            <div className="space-y-5">
              <Tri label={t('GeoIP Filter')} value={form.geoip_enabled} onChange={v=>setForm({...form,geoip_enabled:v})} effectiveValue={siteInherited('geoip_enabled')} />
              <Field label={t('Modus')} hint={t('Block: ausgewählte Länder sperren · Allow: nur ausgewählte Länder erlauben')}>
                <Select value={form.geoip_mode||''} onChange={e=>setForm({...form,geoip_mode:e.target.value||null})}>
                  <option value="">{t('Inherit')} ({siteInherited('geoip_mode')})</option>
                  <option value="block">{t('Block (ausgewählte sperren)')}</option>
                  <option value="allow">{t('Allow (nur ausgewählte erlauben)')}</option>
                </Select>
              </Field>
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="text-sm font-medium text-slate-700">{t('Länder')}</label>
                  <label className="flex items-center gap-1 text-xs text-slate-500">
                    <input type="checkbox" checked={form.geoip_countries===null} onChange={e=>setForm({...form, geoip_countries: e.target.checked?null:[]})} />{t('vom Template erben')}</label>
                </div>
                {form.geoip_countries===null ? (
                  <div className="text-sm text-slate-400 px-3 py-2 border border-dashed border-slate-200 rounded-lg">
                    {(siteInherited('geoip_countries')||[]).length ? (siteInherited('geoip_countries')||[]).join(', ') : '— keine'}
                  </div>
                ) : (
                  <MultiSelect options={countries} value={form.geoip_countries} onChange={v=>setForm({...form,geoip_countries:v})} placeholder={t('Länder auswählen...')} />
                )}
                {form.geoip_countries!==null && form.geoip_countries.length>0 && (
                  <div className="text-xs text-slate-400 mt-1">{form.geoip_countries.length} Länder ausgewählt</div>
                )}
              </div>
              <Alert variant="info">{t('Bei Modus „Block" werden die ausgewählten Länder gesperrt. Bei „Allow" werden nur die ausgewählten Länder erlaubt.')}</Alert>
            </div>
          )}

          {tab === 'cache' && (
            <div className="space-y-5">
              <Tri label={t('Cache aktiv')} value={form.cache_enabled} onChange={v=>setForm({...form,cache_enabled:v})} effectiveValue={siteInherited('cache_enabled')} />
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
                <InheritNumber label={t('TTL (Sekunden, Fallback)')} value={form.cache_ttl} onChange={v=>setForm({...form,cache_ttl:v})} effectiveValue={inheritedCacheTTL} />
                <InheritNumber label={t('Max. Objektgröße (KB)')} value={form.cache_max_object_kb} onChange={v=>setForm({...form,cache_max_object_kb:v})} effectiveValue={inheritedCacheMaxObjectKB} />
              </div>
              <Tri label={t('Upstream-Cache-Regeln ignorieren (Force)')} value={form.cache_force} onChange={v=>setForm({...form,cache_force:v})} effectiveValue={siteInherited('cache_force')} />
              <Tri label={t('Requests mit Cookie cachen')} value={form.cache_allow_cookie} onChange={v=>setForm({...form,cache_allow_cookie:v})} effectiveValue={siteInherited('cache_allow_cookie')} />
              <Alert variant="warn">{t('Force ignoriert Cache-Control/Expires des Upstreams; Set-Cookie und Vary (außer Accept-Encoding) verhindern weiterhin das Cachen. Requests mit Cookie werden standardmäßig nicht gecacht.')}</Alert>
              <div className="rounded-lg border border-slate-200 p-4">
                <div className="text-sm text-slate-600 mb-2">{t('Zwischengespeicherte Antworten dieser Site sofort verwerfen:')}</div>
                {isNew ? <div className="text-sm text-slate-400">{t('Site zuerst speichern.')}</div> : (
                  <div className="flex items-center gap-3">
                    <Button variant="secondary" onClick={clearSiteCache} disabled={cacheBusy}>{cacheBusy ? '...' : t('Cache dieser Site leeren')}</Button>
                    {cacheMsg && <span className={`text-sm ${cacheMsg.startsWith('Fehler')?'text-red-600':'text-emerald-600'}`}>{cacheMsg}</span>}
                  </div>
                )}
              </div>
              <Alert variant="info">{t('Globaler Schalter und Standardwerte unter Settings → Response-Cache. Hier steuerst du Cache pro Site (Vererbung vom Template möglich). Ohne Force gilt die Upstream-Frische (s-maxage/max-age/Expires); no-store/no-cache/private verhindern das Cachen. Mit Force gilt die hier gesetzte TTL.')}</Alert>
            </div>
          )}

          {tab === 'access' && (
            <div className="space-y-6">
              {!isNew && locations.length > 0 && (
                <Field label={t('Zugriffsebene')} hint={t('Benutzer und IP-Regeln getrennt für die Site oder eine Location verwalten.')}>
                  <Select value={accessScope} onChange={e=>{ setAccessScope(e.target.value); setUserEditing(null); setUserForm({ username:'', password:'', active:true }); setRuleEditing(null); setRuleForm({ kind:'allow', value:'', note:'' }) }}>
                    <option value="site">{t('Site (Standard)')}</option>
                    {locations.map(l => <option key={l.id} value={l.id}>Location {l.path_prefix}{l.enabled ? '' : ' (deaktiviert)'}</option>)}
                  </Select>
                </Field>
              )}
              {accessScope !== 'site' && (() => {
                const l = locations.find(x=>x.id===accessScope)
                if (!l) return null
                return (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <Alert variant={l.auth_users_mode==='own' ? 'info' : 'warn'}>
                      Benutzer: {l.auth_users_mode==='own' ? 'eigene Liste dieser Location' : 'von der Site geerbt'}
                    </Alert>
                    <Alert variant={l.ip_rules_mode==='own' ? 'info' : 'warn'}>
                      IP-Regeln: {l.ip_rules_mode==='own' ? 'eigene Liste dieser Location' : 'von der Site geerbt'}
                    </Alert>
                  </div>
                )
              })()}
              {accessScope === 'site' ? (
                <Tri label={t('Authentifizierung (Basic Auth)')} value={form.auth_enabled} onChange={v=>setForm({...form,auth_enabled:v})} effectiveValue={siteInherited('auth_enabled')} />
              ) : (
                <Alert variant="info">Basic Auth sowie „eigene/geerbte Benutzer &amp; IP-Regeln" stellst du im Tab <b>Locations</b> ein. Hier verwaltest du die Einträge der gewählten Location.</Alert>
              )}
              {isNew ? <Alert variant="info">{t('Site zuerst speichern, dann Benutzer und IP-Regeln pflegen.')}</Alert> : (
                <>
                  <div className="rounded-lg border border-slate-200 p-4">
                    <h4 className="font-semibold text-slate-800 mb-2">{t('Site-Benutzer')}</h4>
                    <form onSubmit={saveUser} className="flex flex-col sm:flex-row gap-2 mb-3">
                      <Input value={userForm.username} onChange={e=>setUserForm({...userForm,username:e.target.value})} placeholder={t('Benutzername')} className="flex-1" required />
                      <Input type="password" value={userForm.password} onChange={e=>setUserForm({...userForm,password:e.target.value})} placeholder={userEditing ? 'Neues Passwort (optional)' : 'Passwort'} className="flex-1" required={!userEditing} />
                      <Toggle checked={userForm.active} onChange={v=>setUserForm({...userForm,active:v})} label={t('aktiv')} />
                      <Button type="submit" variant="success">{userEditing ? 'Speichern' : t('Hinzufügen')}</Button>
                      {userEditing && <Button type="button" variant="secondary" onClick={()=>{setUserEditing(null);setUserForm({username:'',password:'',active:true})}}>{t('Abbrechen')}</Button>}
                    </form>
                    {userErr && <div className="text-sm text-red-600 mb-2">{userErr}</div>}
                    {siteUsers.length === 0 ? <div className="text-sm text-slate-400">{t('Keine Benutzer.')}</div> : (
                      <div className="divide-y divide-slate-100">
                        {siteUsers.map(u => (
                          <div key={u.id} className="flex items-center justify-between py-2">
                            <div>
                              <div className="text-sm font-medium text-slate-800">{u.username}</div>
                              <div className="text-xs text-slate-400">{u.active ? 'aktiv' : 'inaktiv'}</div>
                            </div>
                            <div className="flex items-center">
                              <button onClick={()=>editUser(u)} className="p-1.5 text-slate-400 hover:text-indigo-600"><Icon name="edit" className="w-4 h-4" stroke /></button>
                              <button onClick={()=>delUser(u.id)} className="p-1.5 text-slate-400 hover:text-red-600"><Icon name="trash" className="w-4 h-4" stroke /></button>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="rounded-lg border border-slate-200 p-4">
                    <h4 className="font-semibold text-slate-800 mb-2">{t('IP-Regeln (Allow / Deny)')}</h4>
                    <form onSubmit={saveRule} className="flex flex-col sm:flex-row gap-2 mb-3">
                      <Select value={ruleForm.kind} onChange={e=>setRuleForm({...ruleForm,kind:e.target.value})}><option value="allow">Allow</option><option value="deny">Deny</option></Select>
                      <Input value={ruleForm.value} onChange={e=>setRuleForm({...ruleForm,value:e.target.value})} placeholder={t('IP oder CIDR')} className="flex-1" required />
                      <Input value={ruleForm.note} onChange={e=>setRuleForm({...ruleForm,note:e.target.value})} placeholder={t('Notiz')} className="sm:w-40" />
                      <Button type="submit" variant="success">{ruleEditing ? 'Speichern' : t('Hinzufügen')}</Button>
                      {ruleEditing && <Button type="button" variant="secondary" onClick={()=>{setRuleEditing(null);setRuleForm({kind:'allow',value:'',note:''})}}>{t('Abbrechen')}</Button>}
                    </form>
                    {ruleErr && <div className="text-sm text-red-600 mb-2">{ruleErr}</div>}
                    {siteRules.length === 0 ? <div className="text-sm text-slate-400">{t('Keine Regeln.')}</div> : (
                      <div className="divide-y divide-slate-100">
                        {siteRules.map(r => (
                          <div key={r.id} className="flex items-center justify-between py-2">
                            <div className="flex items-center gap-2">
                              <Badge variant={r.kind==='allow' ? 'green' : 'red'}>{r.kind}</Badge>
                              <span className="font-mono text-sm text-slate-800">{r.value}</span>
                              {r.note && <span className="text-xs text-slate-400">{r.note}</span>}
                            </div>
                            <div className="flex items-center">
                              <button onClick={()=>editRule(r)} className="p-1.5 text-slate-400 hover:text-indigo-600"><Icon name="edit" className="w-4 h-4" stroke /></button>
                              <button onClick={()=>delRule(r.id)} className="p-1.5 text-slate-400 hover:text-red-600"><Icon name="trash" className="w-4 h-4" stroke /></button>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <Alert variant="info">{t('Ist Auth aktiv und die IP in der Allow-Liste der gewählten Ebene (Site oder Location), ist kein Login nötig. Die globale IP-Whitelist hebt den Login NICHT auf. Nach 3 Fehlversuchen wird die IP 5 Minuten gesperrt (429).')}</Alert>
                </>
              )}
            </div>
          )}

          {tab === 'filters' && (
            <div className="space-y-4">
              <Alert variant="info">{t('Custom-Filter werden nach der globalen Allowlist geprüft. Eine allowlistete IP bleibt daher ausgenommen. Regeln ersetzen die Template-Regeln, sobald eigene Filter gesetzt sind.')}</Alert>
              {form.custom_filters === null ? (
                <div className="rounded-lg border border-slate-200 p-4 space-y-3">
                  <div className="text-sm text-slate-600">{t('Es gelten die Filter des Templates.')}</div>
                  <FilterEditor rules={tmpl?.custom_filters || []} readOnly />
                  <Button variant="secondary" onClick={() => setForm({ ...form, custom_filters: (tmpl?.custom_filters || []).map(r => ({ ...r })) })}>
                    {t('Eigene Filter verwenden')}
                  </Button>
                </div>
              ) : (
                <>
                  <FilterEditor rules={form.custom_filters} onChange={v => setForm({ ...form, custom_filters: v })} />
                  <Button variant="secondary" onClick={() => setForm({ ...form, custom_filters: null })}>
                    {t('Template-Filter erben')}
                  </Button>
                </>
              )}
            </div>
          )}

          {tab === 'bots' && (
            <BotEditor
              bots={bots}
              mode={form.bot_mode}
              allow={form.bot_allow}
              block={form.bot_block}
              verify={form.bot_verify ?? tmpl?.bot_verify ?? true}
              exempt={form.bot_exempt ?? tmpl?.bot_exempt ?? true}
              geoExempt={form.bot_geo_exempt ?? tmpl?.bot_geo_exempt ?? false}
              inherited={{ mode: tmpl?.bot_mode || 'off', allow: tmpl?.bot_allow || [], block: tmpl?.bot_block || [] }}
              customBotsMode={form.custom_bots_mode}
              customBots={form.custom_bots}
              inheritedCustomBots={tmpl?.custom_bots || []}
              onChange={({ mode, allow, block, verify, exempt, geoExempt, customBotsMode, customBots }) => setForm({
                ...form, bot_mode: mode, bot_allow: allow, bot_block: block,
                bot_verify: verify, bot_exempt: exempt, bot_geo_exempt: geoExempt,
                custom_bots_mode: customBotsMode, custom_bots: customBots,
              })}
            />
          )}

          {tab === 'advanced' && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
              <InheritText label="Upstream URL" value={form.upstream_url} onChange={v=>setForm({...form,upstream_url:v})} effectiveValue={siteInherited('upstream_url')} placeholder="http://backend:8080" />
              <InheritText label={t('Upstream Host / Name (Host-Header)')} value={form.upstream_host} onChange={v=>setForm({...form,upstream_host:v})} effectiveValue={siteInherited('upstream_host')} placeholder={t('z.B. backend.internal (leer = Original-Host)')} />
              <Tri label={t('Upstream-Protokoll automatisch (HTTP/HTTPS)')} value={form.upstream_auto_scheme} onChange={v=>setForm({...form,upstream_auto_scheme:v})} effectiveValue={siteInherited('upstream_auto_scheme')} />
              <Tri label={t('SNI = aufgerufene Domain')} value={form.upstream_sni_from_host} onChange={v=>setForm({...form,upstream_sni_from_host:v})} effectiveValue={siteInherited('upstream_sni_from_host')} />
              <div className="sm:col-span-2 text-xs text-slate-400">{t('Automatisches Upstream-Protokoll: Bei HTTP-Anfragen wird http://, bei HTTPS-Anfragen https:// zum Backend verwendet. Host, Port und Pfad bleiben aus der Upstream-URL erhalten.')}</div>
              <div className="sm:col-span-2 text-xs text-slate-400">{t('Nur für HTTPS-Upstreams. Bei mehreren Domains wird automatisch die jeweils aufgerufene Domain als TLS-SNI verwendet. Leer/Inherit = Host aus der Upstream-URL.')}</div>
              <Tri label={t('Upstream-TLS-Zertifikat ignorieren')} value={form.upstream_insecure_skip_verify} onChange={v=>setForm({...form,upstream_insecure_skip_verify:v})} effectiveValue={siteInherited('upstream_insecure_skip_verify')} />
              <div className="sm:col-span-2"><Alert variant="warn">{t('Nur für Upstreams mit selbstsigniertem Zertifikat. Deaktiviert die TLS-Zertifikatsprüfung zum Backend.')}</Alert></div>
              <InheritNumber label={t('Rate Limit RPS')} value={form.rate_limit_rps} onChange={v=>setForm({...form,rate_limit_rps:v})} effectiveValue={siteInherited('rate_limit_rps')} />
              <InheritNumber label={t('Rate Limit Burst')} value={form.rate_limit_burst} onChange={v=>setForm({...form,rate_limit_burst:v})} effectiveValue={siteInherited('rate_limit_burst')} />
              <InheritNumber label={t('Max Body Size (MB)')} value={form.max_body_size_mb} onChange={v=>setForm({...form,max_body_size_mb:v})} effectiveValue={siteInherited('max_body_size_mb')} />
              <div className="sm:col-span-2">
                <div className="flex items-center justify-between mb-1">
                  <label className="text-sm text-slate-700">{t('Eigene Response-Header (JSON)')}</label>
                  <select value={form.custom_headers === null ? 'inherit' : 'on'}
                    onChange={e => {
                      if (e.target.value === 'inherit') {
                        setForm({...form, custom_headers: null})
                      } else {
                        const start = form.custom_headers ?? tmpl?.custom_headers ?? {}
                        setForm({...form, custom_headers: start})
                        setCustomHeadersText(JSON.stringify(start, null, 2))
                      }
                    }}
                    className="rounded-lg border border-slate-300 px-2 py-1.5 text-sm bg-white focus:outline-none focus:ring-2 focus:ring-indigo-500/30">
                    <option value="inherit">{t('Inherit')}</option>
                    <option value="on">{t('On')}</option>
                  </select>
                </div>
                {form.custom_headers === null
                  ? <div className="text-sm text-slate-400 px-1 py-1.5">{tmpl?.custom_headers ? JSON.stringify(tmpl.custom_headers) : '—'}</div>
                  : <Textarea value={customHeadersText} onChange={e=>setCustomHeadersText(e.target.value)} rows={4} placeholder='{"X-Robots-Tag":"noindex"}' />}
                <div className="text-xs text-slate-400 mt-1">{t('JSON-Objekt, z. B. {"X-Robots-Tag": "noindex"}; leer = keine Header.')}</div>
              </div>
              <Field label={t('WAF (XSS/SQLi)')} hint={t('Prüft Query, Header und Request-Body auf häufige XSS-/SQLi-Muster. „Nur loggen“ blockiert nicht.')}>
                <Select value={form.waf_mode === null ? 'inherit' : form.waf_mode}
                  onChange={e=>setForm({...form,waf_mode:e.target.value === 'inherit' ? null : e.target.value})}>
                  <option value="inherit">{t('Inherit')} ({wafModeLabel(siteInherited('waf_mode'))})</option>
                  <option value="off">{t('Aus')}</option>
                  <option value="audit">{t('Nur loggen')}</option>
                  <option value="block">{t('Blockieren')}</option>
                </Select>
              </Field>
              <Field label={t('WAF-Engine')} hint={t('Inherit = globale Einstellung im Menü WAF.')}>
                <Select value={form.waf_engine || 'inherit'} onChange={e=>setForm({...form,waf_engine:e.target.value})}>
                  <option value="inherit">{t('Inherit')} ({wafEngineLabel(globalWafEngine)})</option>
                  <option value="regex">Regex-WAF</option>
                  <option value="coraza">Coraza + OWASP CRS</option>
                </Select>
              </Field>
            </div>
          )}
        </div>
      </div>

      <Modal
        open={!!locForm}
        onClose={()=>setLocForm(null)}
        title={locForm?.id ? 'Location bearbeiten' : 'Neue Location'}
        size="lg"
        footer={<>
          <Button variant="secondary" onClick={()=>setLocForm(null)}>{t('Abbrechen')}</Button>
          <Button onClick={saveLocation} disabled={locBusy || !locForm?.path_prefix}>{locBusy ? 'Speichern...' : 'Speichern'}</Button>
        </>}
      >
        {locForm && (
          <form onSubmit={(e)=>{ e.preventDefault(); saveLocation() }} className="space-y-5">
            {locErr && <Alert variant="error">{locErr}</Alert>}
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <Field label={t('Pfad-Prefix')} hint={t('Muss mit / beginnen, z. B. /api oder /static')}>
                <Input value={locForm.path_prefix} onChange={e=>setLocForm({...locForm,path_prefix:e.target.value})} placeholder="/api" required />
              </Field>
              <Field label="Status">
                <div className="pt-2"><Toggle checked={!!locForm.enabled} onChange={v=>setLocForm({...locForm,enabled:v})} label={locForm.enabled?'Aktiv':'Deaktiviert'} /></div>
              </Field>
              <InheritText label="Upstream URL" value={locForm.upstream_url} onChange={v=>setLocForm({...locForm,upstream_url:v})} effectiveValue={siteEffective('upstream_url')} placeholder="http://backend:8080" />
              <InheritText label={t('Upstream Host / Name')} value={locForm.upstream_host} onChange={v=>setLocForm({...locForm,upstream_host:v})} effectiveValue={siteEffective('upstream_host')} placeholder={t('leer = Site-Wert')} />
              <Tri label={t('Upstream-Protokoll automatisch (HTTP/HTTPS)')} value={locForm.upstream_auto_scheme} onChange={v=>setLocForm({...locForm,upstream_auto_scheme:v})} effectiveValue={siteEffective('upstream_auto_scheme')} inheritLabel="von der Site" />
              <Tri label={t('SNI = aufgerufene Domain')} value={locForm.upstream_sni_from_host} onChange={v=>setLocForm({...locForm,upstream_sni_from_host:v})} effectiveValue={siteEffective('upstream_sni_from_host')} inheritLabel="von der Site" />
              <div className="sm:col-span-2 text-xs text-slate-400">{t('Automatisches Upstream-Protokoll: Bei HTTP-Anfragen wird http://, bei HTTPS-Anfragen https:// zum Backend verwendet. Host, Port und Pfad bleiben aus der Upstream-URL erhalten.')}</div>
              <Tri label={t('Upstream-TLS-Zertifikat ignorieren')} value={locForm.upstream_insecure_skip_verify} onChange={v=>setLocForm({...locForm,upstream_insecure_skip_verify:v})} effectiveValue={siteEffective('upstream_insecure_skip_verify')} inheritLabel="von der Site" />
              <Field label={t('WAF (XSS/SQLi)')} hint={t('Prüft Query, Header und Request-Body auf häufige XSS-/SQLi-Muster. „Nur loggen“ blockiert nicht.')}>
                <Select value={locForm.waf_mode === null ? 'inherit' : locForm.waf_mode}
                  onChange={e=>setLocForm({...locForm,waf_mode:e.target.value === 'inherit' ? null : e.target.value})}>
                  <option value="inherit">{t('Inherit')} ({wafModeLabel(siteWafMode)})</option>
                  <option value="off">{t('Aus')}</option>
                  <option value="audit">{t('Nur loggen')}</option>
                  <option value="block">{t('Blockieren')}</option>
                </Select>
              </Field>
              <Field label={t('WAF-Engine')} hint={t('Inherit = Engine der Site bzw. global.')}>
                <Select value={locForm.waf_engine || 'inherit'} onChange={e=>setLocForm({...locForm,waf_engine:e.target.value})}>
                  <option value="inherit">{t('Inherit')} ({wafEngineLabel(siteWafEngine)})</option>
                  <option value="regex">Regex-WAF</option>
                  <option value="coraza">Coraza + OWASP CRS</option>
                </Select>
              </Field>
              <div className="sm:col-span-2 rounded-lg border border-slate-200 p-4 space-y-3">
                <div className="text-sm font-semibold text-slate-800">{t('Benutzerdefinierte Filter')}</div>
                {locForm.custom_filters === null ? (
                  <>
                    <div className="text-xs text-slate-500">{t('Es gelten die Filter der Site bzw. des Templates.')}</div>
                    <FilterEditor rules={inherited('custom_filters') || []} readOnly />
                    <Button variant="secondary" onClick={() => setLocForm({ ...locForm, custom_filters: (inherited('custom_filters') || []).map(r => ({ ...r })) })}>
                      {t('Eigene Filter verwenden')}
                    </Button>
                  </>
                ) : (
                  <>
                    <FilterEditor rules={locForm.custom_filters} onChange={v => setLocForm({ ...locForm, custom_filters: v })} />
                    <Button variant="secondary" onClick={() => setLocForm({ ...locForm, custom_filters: null })}>
                      {t('Site-/Template-Filter erben')}
                    </Button>
                  </>
                )}
              </div>
              <div className="sm:col-span-2 rounded-lg border border-slate-200 p-4">
                <div className="text-sm font-semibold text-slate-800 mb-3">{t('HTTP-Methoden')}</div>
                <MethodsEditor
                  mode={locForm.methods_mode}
                  methods={locForm.allowed_methods}
                  inherited={siteMethods}
                  onChange={({ mode, methods }) => setLocForm({ ...locForm, methods_mode: mode, allowed_methods: methods })}
                />
              </div>
              <div className="sm:col-span-2 rounded-lg border border-slate-200 p-4">
                <div className="text-sm font-semibold text-slate-800 mb-3">{t('Weiterleitungen')}</div>
                <RedirectEditor
                  rules={locForm.redirects}
                  onChange={v => setLocForm({ ...locForm, redirects: v })}
                  allowInherit
                  inheritedRules={form.redirects || []}
                />
              </div>
              <div className="sm:col-span-2 rounded-lg border border-slate-200 p-4">
                <div className="text-sm font-semibold text-slate-800 mb-3">{t('Bots')}</div>
                <BotEditor
                  bots={bots}
                  mode={locForm.bot_mode}
                  allow={locForm.bot_allow}
                  block={locForm.bot_block}
                  verify={locForm.bot_verify ?? siteBotVerify}
                  exempt={locForm.bot_exempt ?? siteBotExempt}
                  geoExempt={locForm.bot_geo_exempt ?? siteBotGeoExempt}
                  inherited={{ mode: siteBotMode, allow: siteBotAllow, block: siteBotBlock }}
                  customBotsMode={locForm.custom_bots_mode}
                  customBots={locForm.custom_bots}
                  inheritedCustomBots={siteCustomBots}
                  onChange={({ mode, allow, block, verify, exempt, geoExempt, customBotsMode, customBots }) => setLocForm({
                    ...locForm, bot_mode: mode, bot_allow: allow, bot_block: block,
                    bot_verify: verify, bot_exempt: exempt, bot_geo_exempt: geoExempt,
                    custom_bots_mode: customBotsMode, custom_bots: customBots,
                  })}
                />
              </div>
            </div>

            <div className="rounded-lg border border-slate-200 p-4 space-y-1">
              <div className="text-sm font-semibold text-slate-800 mb-1">{t('Zugriff & Limit')}</div>
              <Tri label="Basic Auth" value={locForm.auth_enabled} onChange={v=>setLocForm({...locForm,auth_enabled:v})} effectiveValue={siteEffective('auth_enabled')} inheritLabel="von der Site" />
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
                <Field label={t('Auth-Benutzer')} hint={t('Eigene Benutzer oder die der Site verwenden')}>
                  <Select value={locForm.auth_users_mode||'inherit'} onChange={e=>setLocForm({...locForm,auth_users_mode:e.target.value})}>
                    <option value="inherit">{t('Von der Site erben')}</option>
                    <option value="own">{t('Eigene Benutzer')}</option>
                  </Select>
                </Field>
                <Field label={t('IP-Regeln')} hint={t('Eigene Allow/Deny-Regeln oder die der Site')}>
                  <Select value={locForm.ip_rules_mode||'inherit'} onChange={e=>setLocForm({...locForm,ip_rules_mode:e.target.value})}>
                    <option value="inherit">{t('Von der Site erben')}</option>
                    <option value="own">{t('Eigene Regeln')}</option>
                  </Select>
                </Field>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
                <InheritNumber label={t('Rate Limit RPS')} value={locForm.rate_limit_rps} onChange={v=>setLocForm({...locForm,rate_limit_rps:v})} effectiveValue={siteEffective('rate_limit_rps')} />
                <InheritNumber label={t('Rate Limit Burst')} value={locForm.rate_limit_burst} onChange={v=>setLocForm({...locForm,rate_limit_burst:v})} effectiveValue={siteEffective('rate_limit_burst')} />
              </div>
            </div>

            <div className="rounded-lg border border-slate-200 p-4 space-y-1">
              <div className="text-sm font-semibold text-slate-800 mb-1">Cache</div>
              <Tri label={t('Cache aktiv')} value={locForm.cache_enabled} onChange={v=>setLocForm({...locForm,cache_enabled:v})} effectiveValue={siteEffective('cache_enabled')} inheritLabel="von der Site" />
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2">
                <InheritNumber label={t('TTL (Sekunden, Fallback)')} value={locForm.cache_ttl} onChange={v=>setLocForm({...locForm,cache_ttl:v})} effectiveValue={siteCacheTTL} />
                <InheritNumber label={t('Max. Objektgröße (KB)')} value={locForm.cache_max_object_kb} onChange={v=>setLocForm({...locForm,cache_max_object_kb:v})} effectiveValue={siteCacheMaxObjectKB} />
              </div>
            </div>

            <div className="rounded-lg border border-slate-200 p-4 space-y-3">
              <div className="text-sm font-semibold text-slate-800">{t('GeoIP & HTTP/3')}</div>
              <Tri label={t('GeoIP Filter')} value={locForm.geoip_enabled} onChange={v=>setLocForm({...locForm,geoip_enabled:v})} effectiveValue={siteEffective('geoip_enabled')} inheritLabel="von der Site" />
              <Field label={t('Modus')}>
                <Select value={locForm.geoip_mode||''} onChange={e=>setLocForm({...locForm,geoip_mode:e.target.value||null})}>
                  <option value="">{t('Inherit')} ({siteGeoIPMode})</option>
                  <option value="block">{t('Block (ausgewählte Länder sperren)')}</option>
                  <option value="allow">{t('Allow (nur ausgewählte Länder erlauben)')}</option>
                </Select>
              </Field>
              <div>
                <div className="flex items-center justify-between mb-1">
                  <label className="text-sm font-medium text-slate-700">{t('Länder')}</label>
                  <label className="flex items-center gap-1 text-xs text-slate-500">
                    <input type="checkbox" checked={locForm.geoip_countries===null} onChange={e=>setLocForm({...locForm, geoip_countries: e.target.checked?null:[]})} />{t('von der Site erben')}</label>
                </div>
                {locForm.geoip_countries===null ? (
                  <div className="text-sm text-slate-400 px-3 py-2 border border-dashed border-slate-200 rounded-lg">
                    {siteGeoIPCountries.length ? siteGeoIPCountries.join(', ') : '— keine'}
                  </div>
                ) : (
                  <MultiSelect options={countries} value={locForm.geoip_countries} onChange={v=>setLocForm({...locForm,geoip_countries:v})} placeholder={t('Länder auswählen...')} />
                )}
              </div>
              <Tri label="HTTP/3 (QUIC)" value={locForm.http3_enabled} onChange={v=>setLocForm({...locForm,http3_enabled:v})} effectiveValue={siteEffective('http3_enabled')} inheritLabel="von der Site" />
            </div>
          </form>
        )}
      </Modal>

      <Modal
        open={!!certPickerGroup}
        onClose={()=>setCertPickerGroup(null)}
        title={t('Zertifikat auswählen')}
        size="lg"
        footer={<Button variant="secondary" onClick={()=>setCertPickerGroup(null)}>{t('Abbrechen')}</Button>}
      >
        <div className="space-y-3">
          <div className="text-xs text-slate-500">{t('Manuelle und selbstsignierte Zertifikate des Tenants')}</div>
          {tenantCerts.length === 0 ? (
            <Alert variant="info">{t('Keine manuellen oder selbstsignierten Zertifikate für diesen Tenant vorhanden.')}</Alert>
          ) : (
            <div className="space-y-2 max-h-[28rem] overflow-y-auto">
              {tenantCerts.map(c => {
                const active = certPickerGroup && groupSelection(certPickerGroup) === 'manual:' + c.id
                return (
                  <button key={c.id} type="button"
                    onClick={()=>{
                      setGroupProviders(prev => ({ ...prev, [certPickerGroup]: 'manual:' + c.id }))
                      setCertPickerGroup(null)
                    }}
                    className={`w-full text-left rounded-lg border p-3 transition-colors ${active ? 'border-indigo-500 bg-indigo-50' : 'border-slate-200 hover:border-indigo-300 hover:bg-slate-50'}`}>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-slate-800">{c.domain}</span>
                      <Badge variant={c.source === 'selfsigned' ? 'amber' : 'slate'}>{c.source === 'selfsigned' ? 'Self-Signed' : t('Manuell')}</Badge>
                    </div>
                    <div className="text-xs text-slate-500 mt-1">{c.issuer || '—'} · {t('gültig bis')} {c.not_after ? new Date(c.not_after).toLocaleDateString() : '—'}</div>
                    {c.domains && c.domains.length > 0 && (
                      <div className="text-xs text-slate-400 mt-1 break-all">{c.domains.join(', ')}</div>
                    )}
                  </button>
                )
              })}
            </div>
          )}
        </div>
      </Modal>
    </div>
  )
}
