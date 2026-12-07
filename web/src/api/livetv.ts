import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type IptvSource = components['schemas']['IPTVSource']
export type NewIptvSource = components['schemas']['NewIPTVSource']
export type StreamSetup = components['schemas']['StreamSetup']
export type SourceKind = IptvSource['kind']

const sourcesKey = ['livetv', 'sources'] as const

/** Dispatcharr's playlists and guides. Refetched while one is still being read. */
export function useIptvSources() {
  return useQuery({
    queryKey: sourcesKey,
    queryFn: () => unwrap(api.GET('/api/livetv/sources')),
    refetchInterval: (q) => (q.state.data?.some((s) => busy(s.status)) ? 3000 : false),
  })
}

/** Dispatcharr is still fetching or reading a source. */
export const busy = (status: string) => ['pending_setup', 'fetching', 'parsing', 'processing'].includes(status)

export function useAddIptvSource() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: NewIptvSource) => unwrap(api.POST('/api/livetv/sources', { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: sourcesKey }),
  })
}

export function useRemoveIptvSource() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ kind, id }: { kind: SourceKind; id: number }) =>
      unwrap(api.DELETE('/api/livetv/sources/{kind}/{id}', { params: { path: { kind, id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: sourcesKey }),
  })
}

/** MediaMTX's streams, which are live, and where OBS sends them. */
export function useLiveStreams() {
  return useQuery({
    queryKey: ['livetv', 'streams'],
    queryFn: () => unwrap(api.GET('/api/livetv/streams')),
    refetchInterval: 10_000,
  })
}
