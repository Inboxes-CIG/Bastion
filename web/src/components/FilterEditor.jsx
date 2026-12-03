import { Button, Input, Select, Toggle } from './UI.jsx'
import Icon from './Icon.jsx'
import { t } from '../i18n.js'

const emptyRule = () => ({
  name: '',
  enabled: true,
  action: 'block',
  user_agent_match: 'contains',
  user_agent_value: '',
  path_match: 'contains',
  path_value: '',
  method: '',
})

export default function FilterEditor({ rules = [], onChange, readOnly = false }) {
  const list = Array.isArray(rules) ? rules : []
  const update = (i, patch) => onChange(list.map((r, idx) => idx === i ? { ...r, ...patch } : r))
  const remove = (i) => onChange(list.filter((_, idx) => idx !== i))
  const add = () => onChange([...list, emptyRule()])

  return (
    <div className="space-y-3">
      <div className="text-xs text-slate-500">
        {t('Alle gesetzten Bedingungen müssen zutreffen. Mehrere Regeln werden der Reihe nach geprüft; die erste passende Regel gewinnt.')}
      </div>
      {list.length === 0 && (
        <div className="text-sm text-slate-400 py-3">{t('Noch keine Filter.')}</div>
      )}
      {list.map((r, i) => (
        <div key={i} className="rounded-lg border border-slate-200 p-4 space-y-3">
          <div className="flex items-center gap-2">
            <Input value={r.name || ''} onChange={e => update(i, { name: e.target.value })} placeholder={t('Name der Regel')} disabled={readOnly} />
            <Toggle checked={!!r.enabled} onChange={v => update(i, { enabled: v })} label={r.enabled ? t('an') : t('aus')} disabled={readOnly} />
            {!readOnly && (
              <button type="button" onClick={() => remove(i)} className="p-1.5 text-slate-400 hover:text-red-600" title={t('Filter löschen')}>
                <Icon name="trash" className="w-4 h-4" stroke />
              </button>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="text-xs text-slate-500 block mb-1">{t('Aktion')}</label>
              <Select value={r.action || 'block'} onChange={e => update(i, { action: e.target.value })} disabled={readOnly}>
                <option value="block">{t('Blockieren (444)')}</option>
                <option value="log">{t('Nur loggen')}</option>
              </Select>
            </div>
            <div>
              <label className="text-xs text-slate-500 block mb-1">{t('Methode (optional)')}</label>
              <Input value={r.method || ''} onChange={e => update(i, { method: e.target.value.toUpperCase() })} placeholder="GET" disabled={readOnly} />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 items-end">
            <div>
              <label className="text-xs text-slate-500 block mb-1">{t('User-Agent')}</label>
              <Select value={r.user_agent_match || 'contains'} onChange={e => update(i, { user_agent_match: e.target.value })} disabled={readOnly}>
                <option value="contains">{t('enthält')}</option>
                <option value="regex">{t('Regex')}</option>
              </Select>
            </div>
            <div className="sm:col-span-2">
              <Input value={r.user_agent_value || ''} onChange={e => update(i, { user_agent_value: e.target.value })} placeholder={t('z. B. xyz oder (?i)bot')} disabled={readOnly} />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 items-end">
            <div>
              <label className="text-xs text-slate-500 block mb-1">{t('Pfad')}</label>
              <Select value={r.path_match || 'contains'} onChange={e => update(i, { path_match: e.target.value })} disabled={readOnly}>
                <option value="contains">{t('enthält')}</option>
                <option value="prefix">{t('Präfix')}</option>
                <option value="regex">{t('Regex')}</option>
              </Select>
            </div>
            <div className="sm:col-span-2">
              <Input value={r.path_value || ''} onChange={e => update(i, { path_value: e.target.value })} placeholder={t('z. B. /berichte/')} disabled={readOnly} />
            </div>
          </div>
        </div>
      ))}
      {!readOnly && (
        <Button variant="secondary" onClick={add}>
          <Icon name="plus" className="w-4 h-4" stroke /> {t('Filter hinzufügen')}
        </Button>
      )}
    </div>
  )
}
