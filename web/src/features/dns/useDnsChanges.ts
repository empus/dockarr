import { useDomainRecords, type DnsRecord } from '../../api/setup'

export type DnsChange = { key: string; action: 'add' | 'update' | 'remove' | 'route'; name: string; detail: string }

/**
 * What syncing would change in Cloudflare, for every app or one (its
 * service ID): names to add or update, dockarr's records no app uses any
 * more, and the tunnel's routing. taken lists names whose records dockarr
 * didn't create, which it changes only when asked to replace them.
 */
export function useDnsChanges(app?: string) {
  const { data, error } = useDomainRecords()
  const records = (data?.records ?? []).filter((r) => !app || r.id === app)
  const changes: DnsChange[] = records.flatMap((r: DnsRecord): DnsChange[] => {
    switch (r.state) {
      case 'missing':
        return [{ key: r.host, action: 'add', name: r.host, detail: r.want }]
      case 'stale':
        return [{ key: r.host, action: 'update', name: r.host, detail: `${r.have.join(', ')} → ${r.want}` }]
      case 'unused':
        return [{ key: r.host, action: 'remove', name: r.host, detail: `${r.have.join(', ')} (no app uses it)` }]
      default:
        return []
    }
  })
  if (data?.tunnelOutdated && (!app || records.some((r) => r.public)))
    changes.push({ key: 'tunnel', action: 'route', name: 'Cloudflare tunnel', detail: 'route the public names' })
  return {
    changes,
    taken: records.filter((r) => r.state === 'taken'),
    /** The domain and token are in, so there are records to show. */
    ready: records.length > 0 || !!data?.error,
    error: error?.message ?? data?.error,
  }
}

/** A few words for a list of changes, e.g. "2 to add, 1 to remove". */
export function summarize(changes: DnsChange[]) {
  const count = (a: DnsChange['action']) => changes.filter((c) => c.action === a).length
  const words: [DnsChange['action'], string][] = [
    ['add', 'to add'],
    ['update', 'to update'],
    ['remove', 'to remove'],
  ]
  const parts = words.filter(([a]) => count(a) > 0).map(([a, w]) => `${count(a)} ${w}`)
  if (count('route')) parts.push('the tunnel to update')
  return parts.join(', ')
}
