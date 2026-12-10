import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type SeerrRequest = components['schemas']['Request']
export type RequestFilter = 'pending' | 'all' | 'processing' | 'available' | 'failed'

const key = ['requests'] as const

/** A page (from 1) of Seerr's requests, newest first. */
export function useRequests(filter: RequestFilter, page: number, enabled = true) {
  return useQuery({
    queryKey: [...key, filter, page],
    enabled,
    queryFn: () => unwrap(api.GET('/api/requests', { params: { query: { filter, page } } })),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
  })
}

/** Approves or declines a pending request, then reloads the list. */
export function useDecideRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, approve }: { id: number; approve: boolean }) =>
      unwrap(
        approve
          ? api.POST('/api/requests/{id}/approve', { params: { path: { id } } })
          : api.POST('/api/requests/{id}/decline', { params: { path: { id } } }),
      ),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  })
}

/** Sends a failed request to Sonarr or Radarr again, or removes it from Seerr. */
export function useFailedRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: number; action: 'retry' | 'delete' }) =>
      unwrap(
        action === 'retry'
          ? api.POST('/api/requests/{id}/retry', { params: { path: { id } } })
          : api.DELETE('/api/requests/{id}', { params: { path: { id } } }),
      ),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  })
}
