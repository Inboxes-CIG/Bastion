import { useEffect, useState } from 'react'
import Icon from './Icon.jsx'
import { t } from '../i18n.js'
import { getThemePref, resolvedTheme, setThemePref, THEME_EVENT } from '../theme.js'

export default function ThemeToggle() {
  const [dark, setDark] = useState(() => resolvedTheme() === 'dark')

  useEffect(() => {
    const sync = () => setDark(resolvedTheme() === 'dark')
    window.addEventListener(THEME_EVENT, sync)
    return () => window.removeEventListener(THEME_EVENT, sync)
  }, [])

  const label = dark ? t('Hellmodus aktivieren') : t('Dunkelmodus aktivieren')

  return (
    <button
      type="button"
      onClick={() => {
        const current = resolvedTheme(getThemePref())
        // Use the last explicitly chosen value if the preference is still
        // "system": switch to the opposite of what is currently shown.
        setThemePref(current === 'dark' ? 'light' : 'dark')
      }}
      title={label}
      aria-label={label}
      className="theme-toggle w-9 h-9 rounded-full border border-slate-200 bg-white text-slate-500 hover:text-indigo-600 hover:bg-slate-50 flex items-center justify-center transition-colors"
    >
      <Icon name={dark ? 'sun' : 'moon'} className="w-4 h-4" />
    </button>
  )
}
