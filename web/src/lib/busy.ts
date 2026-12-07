import { useRef } from 'react'
import { useStack } from '../api/stack'

/** How busy a value is against the busy-warning levels: amber, red, or neither. */
export type Busy = 'warn' | 'err' | undefined

/** How long a value has to stay high before it shows as busy, so short spikes don't flash. */
export const busyAfterMs = 30_000

/** The levels from the usage_warn_pct and usage_crit_pct settings (80 and 95 until loaded). */
export function useBusyLevels() {
  const global = useStack().data?.global
  const level = (key: string, fallback: number) => Number(global?.find((s) => s.key === key)?.value) || fallback
  return { warn: level('usage_warn_pct', 80), crit: level('usage_crit_pct', 95) }
}

function level(pct: number, warn: number, crit: number): Busy {
  return pct >= crit ? 'err' : pct >= warn ? 'warn' : undefined
}

/** The level every sample (percentages, taken every few seconds) in the last 30 seconds reached. */
export function sustainedLevel(pcts: number[], everyMs: number, warn: number, crit: number): Busy {
  const n = Math.ceil(busyAfterMs / everyMs)
  if (pcts.length < n) return undefined
  return level(Math.min(...pcts.slice(-n)), warn, crit)
}

/** The level pct has stayed at or above for 30 seconds; it drops as soon as pct does. */
export function useSustained(pct: number | undefined, warn: number, crit: number): Busy {
  const since = useRef<{ warn?: number; err?: number }>({})
  const now = Date.now()
  const s = since.current
  const at = pct == null ? undefined : level(pct, warn, crit)
  s.warn = at ? (s.warn ?? now) : undefined
  s.err = at === 'err' ? (s.err ?? now) : undefined
  if (s.err != null && now - s.err >= busyAfterMs) return 'err'
  if (s.warn != null && now - s.warn >= busyAfterMs) return 'warn'
  return undefined
}
