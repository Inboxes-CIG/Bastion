import { Select, Field } from './UI.jsx'
import { t } from '../i18n.js'

export const ALL_METHODS = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS']

export default function MethodsEditor({ mode, methods, onChange, allowInherit = true, inherited }) {
  const current = mode || (allowInherit ? 'inherit' : 'all')
  const list = methods || []
  const inheritedLabel = inherited
    ? (inherited.mode === 'custom' ? (inherited.methods || []).join(', ') : t('Alle Methoden'))
    : ''

  const setMode = (v) => {
    if (v === 'custom') onChange({ mode: v, methods: list.length ? list : ALL_METHODS })
    else onChange({ mode: v, methods: [] })
  }
  const toggle = (m) => {
    const set = new Set(list)
    if (set.has(m)) set.delete(m)
    else set.add(m)
    onChange({ mode: 'custom', methods: ALL_METHODS.filter(x => set.has(x)) })
  }

  return (
    <div className="space-y-3">
      <Field label={t('HTTP-Methoden')} hint={t('Alle Methoden erlauben oder nur eine feste Liste zulassen. HEAD folgt automatisch GET.')}>
        <Select value={current} onChange={e => setMode(e.target.value)}>
          {allowInherit && <option value="inherit">{t('Inherit')}{inheritedLabel ? ` (${inheritedLabel})` : ''}</option>}
          <option value="all">{t('Alle Methoden')}</option>
          <option value="custom">{t('Nur ausgewählte Methoden')}</option>
        </Select>
      </Field>
      {current === 'inherit' && inherited && (
        <div className="text-xs text-slate-500">
          {t('Geerbt:')} {inherited.mode === 'custom' ? (inherited.methods || []).join(', ') : t('Alle Methoden')}
        </div>
      )}
      {current === 'custom' && (
        <div>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
            {ALL_METHODS.map(m => (
              <label key={m} className="flex items-center gap-2 text-sm text-slate-700 rounded-lg border border-slate-200 px-3 py-2">
                <input type="checkbox" checked={list.includes(m)} onChange={() => toggle(m)} />
                {m}
              </label>
            ))}
          </div>
          {list.length === 0 && <div className="text-xs text-red-600 mt-1">{t('Mindestens eine Methode auswählen.')}</div>}
        </div>
      )}
    </div>
  )
}
