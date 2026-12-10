import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type Updates = components['schemas']['Updates']
export type AppUpdate = components['schemas']['Update']
export type Rollback = components['schemas']['Rollback']

const key = ['updates'] as const

/** Newer versions from the last check, and updates that can be rolled back. */
export function useUpdates() {
  return useQuery({ queryKey: key, queryFn: () => unwrap(api.GET('/api/updates')) })
}

export function useRefreshUpdates() {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: key })
}

/** Looks for newer versions now. */
export function useCheckUpdates() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/updates/check')),
    onSuccess: (data) => qc.setQueryData(key, data),
  })
}

/** Starts updating an app to a tag the check found; resolves to the task ID. */
export function useUpdateApp() {
  return useMutation({
    mutationFn: ({ app, tag }: { app: string; tag: string }) =>
      unwrap(api.POST('/api/updates/{id}/update', { params: { path: { id: app } }, body: { tag } })).then(
        (r) => r.taskId,
      ),
  })
}

/** Starts undoing an app's last update; resolves to the task ID. */
export function useRollbackApp() {
  return useMutation({
    mutationFn: (app: string) =>
      unwrap(api.POST('/api/updates/{id}/rollback', { params: { path: { id: app } } })).then((r) => r.taskId),
  })
}

/** Starts updating dockarr itself to the release the check found; resolves to the task ID. */
export function useUpdateDockarr() {
  return useMutation({
    mutationFn: (tag: string) => unwrap(api.POST('/api/updates/self', { body: { tag } })).then((r) => r.taskId),
  })
}

/** Starts updating every app the check found newer; resolves to the task ID. */
export function useUpdateAll() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/updates/all')).then((r) => r.taskId),
  })
}
