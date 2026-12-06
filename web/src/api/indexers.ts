import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type Indexer = components['schemas']['Indexer']
export type IndexerDef = components['schemas']['IndexerDef']
export type IndexerForm = components['schemas']['IndexerForm']
export type IndexerField = components['schemas']['IndexerField']

const key = ['indexers'] as const

/** Prowlarr's indexers. */
export function useIndexers() {
  return useQuery({ queryKey: key, queryFn: () => unwrap(api.GET('/api/indexers')) })
}

/** Private trackers Prowlarr can add; fetched only while picking one. */
export function useIndexerDefs(enabled: boolean) {
  return useQuery({
    queryKey: [...key, 'definitions'],
    queryFn: () => unwrap(api.GET('/api/indexers/definitions')),
    enabled,
    staleTime: 60 * 60 * 1000,
  })
}

export function useIndexerForm(id: string | null) {
  return useQuery({
    queryKey: [...key, 'definitions', id],
    queryFn: () => unwrap(api.GET('/api/indexers/definitions/{id}', { params: { path: { id: id ?? '' } } })),
    enabled: !!id,
  })
}

export function useAddIndexer() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { definition: string; values: Record<string, unknown> }) =>
      unwrap(api.POST('/api/indexers', { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key, exact: true }),
  })
}

export function useTestIndexer() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/api/indexers/{id}/test', { params: { path: { id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: key, exact: true }),
  })
}
