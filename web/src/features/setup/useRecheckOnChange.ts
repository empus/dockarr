import { useEffect, useRef } from 'react'

/**
 * Calls onChange when a live reading (sig) changes while nothing else is
 * running, so the step's checks follow it. The first reading, and anything
 * seen during an action (which ends with its own checks), count as checked.
 */
export function useRecheckOnChange(sig: string | null, busy: boolean, onChange: () => void) {
  const checked = useRef<string | null>(null)
  useEffect(() => {
    if (!sig) return
    if (checked.current === null || busy) checked.current = sig
    else if (sig !== checked.current) {
      checked.current = sig
      onChange()
    }
  }, [sig, busy, onChange])
}
