import { useEffect, useRef, type RefObject } from 'react'

/**
 * Closes a popover while it's open: a click outside box closes it where it
 * is, Escape closes it and asks for focus to go back to its button.
 */
export function useDismiss(open: boolean, box: RefObject<HTMLElement | null>, close: (refocus: boolean) => void) {
  const latest = useRef(close)
  latest.current = close
  useEffect(() => {
    if (!open) return
    const outside = (e: MouseEvent) => !box.current?.contains(e.target as Node) && latest.current(false)
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && latest.current(true)
    document.addEventListener('mousedown', outside)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('keydown', esc)
    }
  }, [open, box])
}
