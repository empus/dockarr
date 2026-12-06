import { useEffect, useRef } from 'react'

/**
 * Keyboard shortcuts. `keys` is one chord or a two-step sequence:
 *   'r'  'R' (shift+r)  '?'  'Escape'  'mod+k' (⌘ on macOS, Ctrl elsewhere)  'g o'
 * Shortcuts are ignored while typing in a field unless `global` is set.
 * Page shortcuts take precedence over shell-level ones registered with
 * `{ fallback: true }`; otherwise the most recently mounted wins.
 */
export type Hotkey = {
  keys: string
  label: string
  group: string
  run: (e: KeyboardEvent) => void
  global?: boolean
}

const registry = new Map<symbol, { get: () => Hotkey[]; fallback: boolean }>()
let buffer: string[] = []
let bufferTimer: number | undefined

export const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)

/** All currently registered shortcuts (for the help overlay). */
export function allHotkeys(): Hotkey[] {
  return [...registry.values()].flatMap((r) => r.get())
}

/** Candidates in match order: page shortcuts (newest first), then fallbacks. */
function ordered(): Hotkey[] {
  const entries = [...registry.values()].reverse()
  return [...entries.filter((r) => !r.fallback), ...entries.filter((r) => r.fallback)].flatMap((r) => r.get())
}

/** Human-readable key label, e.g. 'mod+k' → '⌘K', 'g o' → 'g o'. */
export function displayKeys(keys: string): string {
  return keys
    .split(' ')
    .map((k) =>
      k
        .replace('mod+', isMac ? '⌘' : 'Ctrl+')
        .replace('shift+', '⇧')
        .replace('Enter', '↵')
        .replace('Escape', 'esc')
        .replace('ArrowDown', '↓')
        .replace('ArrowUp', '↑')
        .replace(/^(⌘|Ctrl\+)(\w)$/, (_, m, c: string) => m + c.toUpperCase()),
    )
    .join(' ')
}

function keyName(e: KeyboardEvent): string {
  const mod = isMac ? e.metaKey : e.ctrlKey
  if (mod) return `mod+${e.key.toLowerCase()}`
  if (e.shiftKey && e.key.length > 1) return `shift+${e.key}`
  return e.key
}

function isTyping(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null
  return !!el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))
}

function onKeyDown(e: KeyboardEvent) {
  if (e.isComposing || e.repeat) return
  const name = keyName(e)
  if (['Shift', 'Meta', 'Control', 'Alt'].includes(e.key)) return
  buffer = [...buffer.slice(-1), name]
  window.clearTimeout(bufferTimer)
  bufferTimer = window.setTimeout(() => (buffer = []), 1000)

  const typing = isTyping(e.target)
  const seq = buffer.join(' ')
  const list = ordered()
  const hit = list.find((h) => h.keys === seq) ?? list.find((h) => h.keys === name)
  if (!hit || (typing && !hit.global)) return
  e.preventDefault()
  buffer = []
  hit.run(e)
}

if (typeof window !== 'undefined') window.addEventListener('keydown', onKeyDown)

/** Registers shortcuts while the calling component is mounted. */
export function useHotkeys(list: Hotkey[], { fallback = false } = {}) {
  const ref = useRef(list)
  ref.current = list
  const signature = list.map((h) => h.keys + h.label).join('|')
  useEffect(() => {
    const id = Symbol()
    registry.set(id, { get: () => ref.current, fallback })
    return () => {
      registry.delete(id)
    }
  }, [signature, fallback])
}
