import { useSyncExternalStore } from 'react'

/**
 * A per-browser preference stored in localStorage. Storage can be unavailable
 * (private mode), so reads fall back to the default and writes still update
 * the current session.
 */
export function createPref<T extends string>(
  key: string,
  fallback: T,
  allowed: readonly T[],
  onChange?: (v: T) => void,
) {
  const listeners = new Set<() => void>()
  let memory: T | null = null

  const read = (): T => {
    if (memory) return memory
    try {
      const v = localStorage.getItem(key) as T | null
      return v && allowed.includes(v) ? v : fallback
    } catch {
      return fallback
    }
  }

  const write = (v: T) => {
    memory = v
    try {
      localStorage.setItem(key, v)
    } catch {
      /* keep the in-memory value */
    }
    onChange?.(v)
    listeners.forEach((l) => l())
  }

  onChange?.(read())

  const subscribe = (cb: () => void) => {
    listeners.add(cb)
    return () => listeners.delete(cb)
  }

  return {
    get: read,
    set: write,
    subscribe,
    use: (): [T, (v: T) => void] => [useSyncExternalStore(subscribe, read), write],
  }
}

export type Density = 'comfortable' | 'compact'

export const densityPref = createPref<Density>('dockarr.density', 'comfortable', ['comfortable', 'compact'], (d) => {
  document.documentElement.dataset.density = d
})

export const sidebarPref = createPref<'open' | 'collapsed'>('dockarr.sidebar', 'open', ['open', 'collapsed'])

export const toggleSidebar = () => sidebarPref.set(sidebarPref.get() === 'open' ? 'collapsed' : 'open')

/** How the Apps page lists containers. */
export const appsViewPref = createPref<'table' | 'cards'>('dockarr.apps.view', 'table', ['table', 'cards'])

/** How the Downloads page shows its tabs, and whether with posters. */
export const downloadsViewPref = createPref<'list' | 'cards'>('dockarr.downloads.view', 'list', ['list', 'cards'])
export const postersPref = createPref<'on' | 'off'>('dockarr.downloads.posters', 'on', ['on', 'off'])
