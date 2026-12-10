import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type StackEvent = components['schemas']['EventView']
export type EventList = 'open' | 'all' | 'actions'

const key = ['events'] as const
const pageSize = 50

/** Unseen problems, for the bell, and which apps have open ones. */
export function useEventStatus() {
  return useQuery({
    queryKey: [...key, 'status'],
    queryFn: () => unwrap(api.GET('/api/events/status')),
    refetchInterval: 30_000,
  })
}

/** The event log, newest first, a page at a time. */
export function useEvents(view: EventList, app = '', enabled = true) {
  return useInfiniteQuery({
    queryKey: [...key, view, app],
    enabled,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET('/api/events', { params: { query: { view, app, before: pageParam, limit: pageSize } } })),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.length < pageSize ? undefined : new Date(last[last.length - 1].time).getTime()),
    refetchInterval: 30_000,
  })
}

/** Marks the events up to id as seen, which clears the bell. */
export function useSeeEvents() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/api/events/seen', { body: { id } })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...key, 'status'] }),
  })
}

/** Dismisses an open problem or warning until it's reported again. */
export function useDismissEvent() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/api/events/{id}/dismiss', { params: { path: { id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  })
}

/** Open problems and warnings by service ID, for badges on the Apps and Stack pages. */
export function useOpenByApp() {
  const open = useEventStatus().data?.open ?? []
  return Object.fromEntries(open.filter((o) => o.id).map((o) => [o.id!, o]))
}
