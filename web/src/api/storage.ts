import { useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type Storage = components['schemas']['Storage']
export type Disk = components['schemas']['Disk']
export type UsagePoint = components['schemas']['UsagePoint']

/** The data share and scratch disk, as read by the self-heal job each minute. */
export function useStorage() {
  return useQuery({ queryKey: ['storage'], queryFn: () => unwrap(api.GET('/api/storage')), refetchInterval: 30_000 })
}

/** How full a disk is, as df's Use%. */
export const usedPct = (d: Disk) => (d.used + d.free > 0 ? (d.used * 100) / (d.used + d.free) : 0)

/** A disk's tone against the warning and full levels. */
export function diskTone(pct: number, warn: number, full: number): 'ok' | 'warn' | 'err' {
  return pct >= full ? 'err' : pct >= warn ? 'warn' : 'ok'
}
