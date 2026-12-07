import { useSyncExternalStore } from 'react'
import { createPref } from './prefs'

/** A theme's colours for one mode: token name (without --) → CSS value. */
export type Palette = Record<string, string>
export type Mode = 'dark' | 'light'
export type Theme = { id: string; name: string; description: string; dark: Palette; light: Palette }

// Each file in src/themes is a theme, named after the file. Colours a theme
// leaves out come from dockarr's own.
const files = import.meta.glob<Omit<Theme, 'id'>>('../themes/*.json', { eager: true, import: 'default' })
const base = files['../themes/dockarr.json']

/** Every theme: dockarr's first, then the rest by name. */
export const themes: Theme[] = Object.entries(files)
  .map(([path, t]) => ({
    ...t,
    id: path.replace(/^.*\/(.+)\.json$/, '$1'),
    dark: { ...base.dark, ...t.dark },
    light: { ...base.light, ...t.light },
  }))
  .sort((a, b) => Number(b.id === 'dockarr') - Number(a.id === 'dockarr') || a.name.localeCompare(b.name))

export const themePref = createPref(
  'dockarr.theme',
  'dockarr',
  themes.map((t) => t.id),
)
export const modePref = createPref<'system' | Mode>('dockarr.mode', 'dark', ['system', 'dark', 'light'])

const system = window.matchMedia('(prefers-color-scheme: light)')

/** The mode in use: the chosen one, or the system's. */
export function currentMode(): Mode {
  const m = modePref.get()
  return m === 'system' ? (system.matches ? 'light' : 'dark') : m
}

const subscribe = (cb: () => void) => {
  const off = modePref.subscribe(cb)
  system.addEventListener('change', cb)
  return () => {
    off()
    system.removeEventListener('change', cb)
  }
}

/** The mode in use, kept current when the system's changes. */
export const useMode = () => useSyncExternalStore(subscribe, currentMode)

/** Switches between dark and light, leaving "system" for a fixed mode. */
export const toggleMode = () => modePref.set(currentMode() === 'dark' ? 'light' : 'dark')

function apply() {
  const theme = themes.find((t) => t.id === themePref.get()) ?? themes[0]
  const mode = currentMode()
  const root = document.documentElement
  for (const [k, v] of Object.entries(theme[mode])) root.style.setProperty(`--${k}`, v)
  root.style.colorScheme = mode
  root.dataset.mode = mode
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme[mode].bg)
}

themePref.subscribe(apply)
subscribe(apply)
apply()
