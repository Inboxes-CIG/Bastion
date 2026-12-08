// Theme preference: "system" | "light" | "dark".
// Stored per browser in localStorage (like the language setting) so the
// default can be chosen in Settings without a server round-trip.

const KEY = 'bastion_theme'
const EVENT = 'bastion-theme'

export const THEMES = ['system', 'light', 'dark']

export function getThemePref() {
  try {
    const value = localStorage.getItem(KEY)
    return THEMES.includes(value) ? value : 'system'
  } catch {
    return 'system'
  }
}

export function systemTheme() {
  try {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  } catch {
    return 'light'
  }
}

export function resolvedTheme(pref = getThemePref()) {
  return pref === 'system' ? systemTheme() : pref
}

export function applyTheme(pref = getThemePref()) {
  const resolved = resolvedTheme(pref)
  const root = document.documentElement
  root.classList.toggle('dark', resolved === 'dark')
  root.style.colorScheme = resolved
}

function notify(pref) {
  try {
    window.dispatchEvent(new CustomEvent(EVENT, { detail: pref }))
  } catch {
    // ignore
  }
}

export function setThemePref(pref) {
  const value = THEMES.includes(pref) ? pref : 'system'
  try {
    localStorage.setItem(KEY, value)
  } catch {
    // localStorage can be unavailable (private mode); apply anyway.
  }
  applyTheme(value)
  notify(value)
}

export function initTheme() {
  applyTheme()
  try {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    mq.addEventListener('change', () => {
      if (getThemePref() === 'system') {
        applyTheme('system')
        notify('system')
      }
    })
  } catch {
    // matchMedia unavailable
  }
  // Keep tabs in sync when the preference is changed in another tab.
  try {
    window.addEventListener('storage', (e) => {
      if (e.key === KEY) {
        applyTheme()
        notify(getThemePref())
      }
    })
  } catch {
    // ignore
  }
}

export const THEME_EVENT = EVENT
