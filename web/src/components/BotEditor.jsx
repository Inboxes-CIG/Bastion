import { useState } from 'react'
import { Input, Select, Toggle, Field, Alert, Badge, Button } from './UI.jsx'
import Icon from './Icon.jsx'
import { t } from '../i18n.js'

const CATEGORY_ORDER = ['search', 'ai', 'seo', 'social', 'feed', 'monitoring', 'security']
const CATEGORY_LABELS = {
  search: 'Suche',
  ai: 'KI',
  seo: 'SEO',
  social: 'Social',
  feed: 'Feeds',
  monitoring: 'Monitoring',
  security: 'Security',
}

function BotPicker({ bots, selected, onChange, label }) {
  const [q, setQ] = useState('')
  const set = new Set(selected || [])
  const needle = q.trim().toLowerCase()
  const filtered = (bots || []).filter(b =>
    !needle || b.name.toLowerCase().includes(needle) || b.id.includes(needle)
  )
  const groups = {}
  for (const b of filtered) {
    if (!groups[b.category]) groups[b.category] = []
    groups[b.category].push(b)
  }
  const toggle = (id) => {
    const next = new Set(set)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    onChange((bots || []).filter(b => next.has(b.id)).map(b => b.id))
  }
  return (
    <div>
      <div className="flex items-center justify-between mb-1">
        <label className="text-sm font-medium text-slate-700">{label}</label>
        <span className="text-xs text-slate-400">{set.size} {t('ausgewählt')}</span>
      </div>
      <Input value={q} onChange={e => setQ(e.target.value)} placeholder={t('Bots suchen...')} />
      <div className="mt-2 max-h-72 overflow-auto rounded-lg border border-slate-200 p-2 space-y-3">
        {CATEGORY_ORDER.filter(c => (groups[c] || []).length > 0).map(cat => (
          <div key={cat}>
            <div className="text-xs font-semibold text-slate-500 uppercase tracking-wide mb-1">{t(CATEGORY_LABELS[cat])}</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-1">
              {(groups[cat] || []).map(b => (
                <label key={b.id} className="flex items-center gap-2 text-sm text-slate-700 rounded px-2 py-1 hover:bg-slate-50">
                  <input type="checkbox" checked={set.has(b.id)} onChange={() => toggle(b.id)} />
                  <span className="truncate">{b.name}</span>
                  {b.verify && <Badge variant="indigo">rDNS</Badge>}
                </label>
              ))}
            </div>
          </div>
        ))}
        {filtered.length === 0 && <div className="text-sm text-slate-400">{t('Keine Bots gefunden.')}</div>}
      </div>
    </div>
  )
}

function CustomBotRules({ rules, onChange }) {
  const list = rules || []
  const update = (idx, next) => onChange(list.map((r, i) => i === idx ? next : r))
  const remove = (idx) => onChange(list.filter((_, i) => i !== idx))
  return (
    <div className="space-y-2">
      {list.length === 0 && <div className="text-sm text-slate-400">{t('Keine eigenen Bots.')}</div>}
      {list.map((r, i) => (
        <div key={i} className="rounded-lg border border-slate-200 p-3 space-y-2">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
            <label className="text-xs text-slate-500">
              {t('Name')}
              <Input value={r.name || ''} onChange={e => update(i, { ...r, name: e.target.value })} className="mt-1" placeholder={t('z. B. Mein Bot')} />
            </label>
            <label className="text-xs text-slate-500">
              {t('Aktion')}
              <Select value={r.action || 'allow'} onChange={e => update(i, { ...r, action: e.target.value })} className="mt-1">
                <option value="allow">{t('Erlauben')}</option>
                <option value="block">{t('Blockieren')}</option>
              </Select>
            </label>
          </div>
          <label className="text-xs text-slate-500 block">
            {t('Match (User-Agent enthält)')}
            <Input value={r.match || ''} onChange={e => update(i, { ...r, match: e.target.value })} className="mt-1" placeholder="MeinBot/1.0" />
          </label>
          <div className="flex items-center justify-between">
            <Toggle checked={!!r.enabled} onChange={v => update(i, { ...r, enabled: v })} label={r.enabled ? t('an') : t('aus')} />
            <button type="button" onClick={() => remove(i)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Regel löschen')}>
              <Icon name="trash" className="w-4 h-4" stroke />
            </button>
          </div>
        </div>
      ))}
      <Button variant="secondary" onClick={() => onChange([...list, { name: '', match: '', action: 'allow', enabled: true }])}>
        <Icon name="plus" className="w-4 h-4" stroke /> {t('Bot hinzufügen')}
      </Button>
    </div>
  )
}

export default function BotEditor({
  bots, mode, allow, block, verify, exempt, geoExempt, onChange,
  allowInherit = true, inherited,
  customBotsMode, customBots, inheritedCustomBots,
}) {
  const current = mode || (allowInherit ? 'inherit' : 'off')
  const selectedAllow = allow || []
  const selectedBlock = block || []
  const customMode = customBotsMode || (allowInherit ? 'inherit' : 'own')
  const customList = customBots || []
  const inheritedModeLabel = inherited
    ? (inherited.mode === 'allowlist' ? t('Allowlist') : inherited.mode === 'blocklist' ? t('Blocklist') : t('Aus'))
    : ''

  const emit = (patch) => onChange({
    mode: current, allow: selectedAllow, block: selectedBlock,
    verify: verify !== false, exempt: exempt !== false,
    geoExempt: geoExempt === true,
    customBotsMode: customMode, customBots: customList,
    ...patch,
  })

  const setMode = (v) => emit({ mode: v })
  const setAllow = (v) => emit({ allow: v })
  const setBlock = (v) => emit({ block: v })
  const setVerify = (v) => emit({ verify: v })
  const setExempt = (v) => emit({ exempt: v })
  const setGeoExempt = (v) => emit({ geoExempt: v })
  const setCustomMode = (v) => emit({ customBotsMode: v })
  const setCustomBots = (v) => emit({ customBots: v })

  return (
    <div className="space-y-4">
      <Field label={t('Bot-Modus')} hint={t('Allowlist: nur ausgewählte Bots erlauben. Blocklist: ausgewählte Bots blockieren.')}>
        <Select value={current} onChange={e => setMode(e.target.value)}>
          {allowInherit && <option value="inherit">{t('Inherit')}{inheritedModeLabel ? ` (${inheritedModeLabel})` : ''}</option>}
          <option value="off">{t('Aus')}</option>
          <option value="allowlist">{t('Allowlist (nur erlaubte Bots)')}</option>
          <option value="blocklist">{t('Blocklist (ausgewählte Bots blockieren)')}</option>
        </Select>
      </Field>

      {current === 'inherit' && inherited && (
        <div className="text-xs text-slate-500">
          {t('Geerbt:')} {inherited.mode === 'allowlist' ? t('Allowlist') : inherited.mode === 'blocklist' ? t('Blocklist') : t('Aus')}
          {inherited.mode === 'allowlist' && (inherited.allow || []).length > 0 && ' · ' + (inherited.allow || []).join(', ')}
          {inherited.mode === 'blocklist' && (inherited.block || []).length > 0 && ' · ' + (inherited.block || []).join(', ')}
        </div>
      )}

      {current === 'allowlist' && (
        <BotPicker bots={bots} selected={selectedAllow} onChange={setAllow} label={t('Erlaubte Bots')} />
      )}
      {current === 'blocklist' && (
        <BotPicker bots={bots} selected={selectedBlock} onChange={setBlock} label={t('Blockierte Bots')} />
      )}

      <div className="pt-3 border-t border-slate-100">
        <div className="flex items-center justify-between mb-1">
          <div>
            <div className="text-sm font-semibold text-slate-800">{t('Eigene Bots')}</div>
            <div className="text-xs text-slate-500">{t('Match ist eine case-insensitive Teilzeichenkette des User-Agents.')}</div>
          </div>
          {allowInherit && customMode === 'own' && (
            <Button variant="secondary" onClick={() => setCustomMode('inherit')}>{t('Bot-Regeln erben')}</Button>
          )}
        </div>
        {allowInherit && customMode === 'inherit' ? (
          <div className="space-y-2">
            <div className="text-sm text-slate-600">{t('Es gelten die Bot-Regeln der Site bzw. des Templates.')}</div>
            {(inheritedCustomBots || []).length === 0 ? (
              <div className="text-sm text-slate-400">{t('Keine eigenen Bots.')}</div>
            ) : (
              <div className="space-y-1 text-xs text-slate-500">
                {(inheritedCustomBots || []).map((r, i) => (
                  <div key={i} className="font-mono">{r.name || r.match} · {r.match} · {r.action === 'block' ? t('Blockieren') : t('Erlauben')}</div>
                ))}
              </div>
            )}
            <Button variant="secondary" onClick={() => emit({ customBotsMode: 'own', customBots: (inheritedCustomBots || []).map(r => ({ ...r })) })}>
              {t('Eigene Bot-Regeln verwenden')}
            </Button>
          </div>
        ) : (
          <CustomBotRules rules={customList} onChange={setCustomBots} />
        )}
      </div>

      <div className="flex flex-wrap gap-6">
        <Toggle checked={verify !== false} onChange={setVerify} label={t('rDNS-Verifikation')} />
        <Toggle checked={exempt !== false} onChange={setExempt} label={t('Allowlistete Bots von Rate Limit und Bad Behavior ausnehmen')} />
        <Toggle checked={geoExempt === true} onChange={setGeoExempt} label={t('Allowlistete Bots von GeoIP ausnehmen')} />
      </div>
      <Alert variant="info">{t('Google, Bing, Apple und Amazon werden per Forward-Confirmed-rDNS geprüft. DNS-Fehler = fail open; Mismatch = bot_spoof.')}</Alert>
    </div>
  )
}
