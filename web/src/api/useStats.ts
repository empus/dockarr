import { useSyncExternalStore } from 'react'
import type { Stats } from './client'

/** A container's latest sample plus recent CPU and memory history and network rate. */
export type LiveStats = Stats & { cpuHistory: number[]; memHistory: number[]; rxRate: number; txRate: number }

const HISTORY = 40
const INTERVAL_S = 3 // matches the server's collector interval

let state: Record<string, LiveStats> = {}
let source: EventSource | null = null
const listeners = new Set<() => void>()

function ingest(samples: Stats[]) {
  const next: Record<string, LiveStats> = {}
  for (const s of samples) {
    const prev = state[s.id]
    next[s.id] = {
      ...s,
      cpuHistory: [...(prev?.cpuHistory ?? []), s.cpu].slice(-HISTORY),
      memHistory: [...(prev?.memHistory ?? []), s.memUsed].slice(-HISTORY),
      rxRate: prev ? Math.max(0, s.netRx - prev.netRx) / INTERVAL_S : 0,
      txRate: prev ? Math.max(0, s.netTx - prev.netTx) / INTERVAL_S : 0,
    }
  }
  state = next
  listeners.forEach((l) => l())
}

function subscribe(cb: () => void) {
  listeners.add(cb)
  if (!source) {
    source = new EventSource('/api/stream/stats')
    source.addEventListener('stats', (e) => ingest(JSON.parse((e as MessageEvent<string>).data) ?? []))
  }
  return () => {
    listeners.delete(cb)
    if (listeners.size === 0) {
      source?.close()
      source = null
    }
  }
}

/** Live stats for dockarr's running containers, keyed by container ID. One shared stream. */
export function useStats(): Record<string, LiveStats> {
  return useSyncExternalStore(subscribe, () => state)
}
