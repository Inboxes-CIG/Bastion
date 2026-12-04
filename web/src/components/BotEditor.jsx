import { useState } from 'react'
import { Input, Select, Toggle, Field, Alert, Badge } from './UI.jsx'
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

export default function BotEditor({ bots, mode, allow, block, verify, exempt, onChange, allowInherit = true, inherited }) {
  const current = mode || (allowInherit ? 'inherit' : 'off')
  const selectedAllow = allow || []
  const selectedBlock = block || []
  const setMode = (v) => onChange({ mode: v, allow: selectedAllow, block: selectedBlock, verify: verify !== false, exempt: exempt !== false })
  const setAllow = (v) => onChange({ mode: current, allow: v, block: selectedBlock, verify: verify !== false, exempt: exempt !== false })
  const setBlock = (v) => onChange({ mode: current, allow: selectedAllow, block: v, verify: verify !== false, exempt: exempt !== false })
  const setVerify = (v) => onChange({ mode: current, allow: selectedAllow, block: selectedBlock, verify: v, exempt: exempt !== false })
  const setExempt = (v) => onChange({ mode: current, allow: selectedAllow, block: selectedBlock, verify: verify !== false, exempt: v })

  return (
    <div className="space-y-4">
      <Field label={t('Bot-Modus')} hint={t('Allowlist: nur ausgewählte Bots erlauben. Blocklist: ausgewählte Bots blockieren.')}>
        <Select value={current} onChange={e => setMode(e.target.value)}>
          {allowInherit && <option value="inherit">{t('Inherit')}</option>}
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

      <div className="flex flex-wrap gap-6">
        <Toggle checked={verify !== false} onChange={setVerify} label={t('rDNS-Verifikation')} />
        <Toggle checked={exempt !== false} onChange={setExempt} label={t('Allowlistete Bots von Rate Limit und Bad Behavior ausnehmen')} />
      </div>
      <Alert variant="info">{t('Google, Bing, Apple und Amazon werden per Forward-Confirmed-rDNS geprüft. DNS-Fehler = fail open; Mismatch = bot_spoof.')}</Alert>
    </div>
  )
}
