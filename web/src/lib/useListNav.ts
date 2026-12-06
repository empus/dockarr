import { useRef } from 'react'
import { useHotkeys } from './hotkeys'

/**
 * j/k (and ↓/↑) move focus between items matching `selector` inside the
 * returned ref's element. Enter on a focused link or button activates it natively.
 */
export function useListNav<T extends HTMLElement>(selector = '[data-nav-item]') {
  const ref = useRef<T>(null)

  const move = (delta: number) => {
    const items = [...(ref.current?.querySelectorAll<HTMLElement>(selector) ?? [])]
    if (!items.length) return
    const i = items.indexOf(document.activeElement as HTMLElement)
    const next = i < 0 ? (delta > 0 ? 0 : items.length - 1) : Math.min(items.length - 1, Math.max(0, i + delta))
    items[next].focus()
    items[next].scrollIntoView({ block: 'nearest' })
  }

  useHotkeys([
    { keys: 'j', label: 'Next item', group: 'Lists', run: () => move(1) },
    { keys: 'k', label: 'Previous item', group: 'Lists', run: () => move(-1) },
    { keys: 'ArrowDown', label: 'Next item', group: 'Lists', run: () => move(1) },
    { keys: 'ArrowUp', label: 'Previous item', group: 'Lists', run: () => move(-1) },
  ])

  return ref
}
