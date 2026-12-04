import { Button, Input, Select, Toggle } from './UI.jsx'
import Icon from './Icon.jsx'
import { t } from '../i18n.js'

function newRule() {
  return {
    enabled: true,
    match: 'prefix',
    from: '/',
    to: '',
    status: 301,
    preserve_path: true,
    keep_query: true,
  }
}

function RuleRow({ rule, index, onChange, onRemove }) {
  const set = (k, v) => onChange(index, { ...rule, [k]: v })
  return (
    <div className="rounded-lg border border-slate-200 p-3 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
          <input type="checkbox" checked={!!rule.enabled} onChange={e => set('enabled', e.target.checked)} />
          {t('Regel {n} aktiv', { n: index + 1 })}
        </label>
        <button type="button" onClick={() => onRemove(index)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Regel löschen')}>
          <Icon name="trash" className="w-4 h-4" stroke />
        </button>
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <label className="text-xs text-slate-500">
          {t('Übereinstimmung')}
          <Select value={rule.match || 'prefix'} onChange={e => set('match', e.target.value)} className="mt-1">
            <option value="prefix">{t('Prefix')}</option>
            <option value="exact">{t('Exakt')}</option>
          </Select>
        </label>
        <label className="text-xs text-slate-500">
          {t('Von (Pfad)')}
          <Input value={rule.from || ''} onChange={e => set('from', e.target.value)} placeholder="/alt" className="mt-1" />
        </label>
        <label className="text-xs text-slate-500">
          {t('Status')}
          <Select value={String(rule.status || 301)} onChange={e => set('status', Number(e.target.value))} className="mt-1">
            <option value="301">301 (permanent)</option>
            <option value="302">302 (temporär)</option>
            <option value="307">307 (temporär, Methode)</option>
            <option value="308">308 (permanent, Methode)</option>
          </Select>
        </label>
      </div>
      <label className="text-xs text-slate-500 block">
        {t('Nach (Ziel-URL oder Pfad)')}
        <Input value={rule.to || ''} onChange={e => set('to', e.target.value)} placeholder="https://neu.example.com oder /neu" className="mt-1" />
      </label>
      <div className="flex flex-wrap gap-4">
        <Toggle checked={!!rule.preserve_path} onChange={v => set('preserve_path', v)} label={t('Pfad beibehalten')} />
        <Toggle checked={!!rule.keep_query} onChange={v => set('keep_query', v)} label={t('Query beibehalten')} />
      </div>
    </div>
  )
}

export default function RedirectEditor({ rules, onChange, allowInherit = false, inheritedRules }) {
  if (allowInherit && rules === null) {
    return (
      <div className="space-y-3">
        <div className="text-sm text-slate-600">{t('Es gelten die Weiterleitungen der Site.')}</div>
        {(inheritedRules || []).length === 0 ? (
          <div className="text-sm text-slate-400">{t('Keine Weiterleitungen.')}</div>
        ) : (
          <div className="space-y-1 text-xs text-slate-500">
            {(inheritedRules || []).map((r, i) => (
              <div key={i} className="font-mono">{r.from} → {r.to} [{r.status}]</div>
            ))}
          </div>
        )}
        <Button variant="secondary" onClick={() => onChange((inheritedRules || []).map(r => ({ ...r })))}>
          {t('Eigene Weiterleitungen verwenden')}
        </Button>
      </div>
    )
  }

  const list = rules || []
  const update = (idx, next) => onChange(list.map((r, i) => i === idx ? next : r))
  const remove = (idx) => onChange(list.filter((_, i) => i !== idx))

  return (
    <div className="space-y-3">
      {list.length === 0 && <div className="text-sm text-slate-400">{t('Keine Weiterleitungen.')}</div>}
      {list.map((rule, i) => (
        <RuleRow key={i} rule={rule} index={i} onChange={update} onRemove={remove} />
      ))}
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => onChange([...list, newRule()])}>
          <Icon name="plus" className="w-4 h-4" stroke /> {t('Weiterleitung hinzufügen')}
        </Button>
        {allowInherit && (
          <Button variant="secondary" onClick={() => onChange(null)}>
            {t('Site-Weiterleitungen erben')}
          </Button>
        )}
      </div>
    </div>
  )
}
