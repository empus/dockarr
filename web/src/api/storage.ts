import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type Storage = components['schemas']['Storage']
export type Space = components['schemas']['Space']
export type UsagePoint = components['schemas']['UsagePoint']
export type SystemDisk = components['schemas']['SystemDisk']
export type NasStatus = components['schemas']['NASStatus']
export type NasReading = components['schemas']['Reading']
export type NasPool = components['schemas']['Pool']
export type NasDisk = components['schemas']['Disk']

/** The data share, scratch disk and system disk, as read by the self-heal job. */
export function useStorage() {
  return useQuery({ queryKey: ['storage'], queryFn: () => unwrap(api.GET('/api/storage')), refetchInterval: 30_000 })
}

export function useRefreshStorage() {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: ['storage'] })
}

/** Starts removing old versions of the apps' images; resolves to the task ID. */
export function useFreeSpace() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/storage/free-space')).then((r) => r.taskId),
  })
}

/** How full a disk is, as df's Use%. */
export const usedPct = (d: Space) => (d.used + d.free > 0 ? (d.used * 100) / (d.used + d.free) : 0)

/** A disk's tone against the warning and full levels. */
export function diskTone(pct: number, warn: number, full: number): 'ok' | 'warn' | 'err' {
  return pct >= full ? 'err' : pct >= warn ? 'warn' : 'ok'
}

/** The NAS's worst state: its pools' and disks', or an error when it can't be read. */
export function nasTone(n: NasStatus): 'ok' | 'warn' | 'err' {
  const r = n.reading
  if (!r) return n.error ? 'err' : 'warn'
  if (r.pools.some((p) => p.state === 'failed') || r.disks.some((d) => !d.ok)) return 'err'
  if (n.error || r.pools.some((p) => p.state === 'degraded') || r.disks.some((d) => (d.health ?? 5) < 5)) return 'warn'
  return 'ok'
}

/** The NAS's state in a few words. */
export function nasSummary(n: NasStatus): string {
  const r = n.reading
  if (!r) return n.error ? "can't be read" : 'not read yet'
  const bad = r.pools.filter((p) => p.state === 'failed' || p.state === 'degraded')
  if (bad.length) return bad.map((p) => `${p.name} ${p.status.toLowerCase()}`).join(', ')
  const disks = r.disks.filter((d) => !d.ok)
  if (disks.length) return disks.map((d) => `disk ${d.slot} ${d.status.toLowerCase()}`).join(', ')
  const busy = r.pools.find((p) => p.state === 'busy')
  if (busy) return `${busy.name} ${busy.status.toLowerCase()}${busy.progress != null ? ` ${busy.progress}%` : ''}`
  return n.error ? 'last reading failed' : 'healthy'
}

/** The hottest disk's temperature, if any is known. */
export function hottest(disks: NasDisk[]): number | undefined {
  const t = disks.flatMap((d) => (d.temp != null ? [d.temp] : []))
  return t.length ? Math.max(...t) : undefined
}
