import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type Backup = components['schemas']['Backup']

const key = ['backups'] as const

/** The backups on this server, newest first. */
export function useBackups() {
  return useQuery({ queryKey: key, queryFn: () => unwrap(api.GET('/api/backups')).then((r) => r.backups) })
}

export function useRefreshBackups() {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: key })
}

/** Starts a backup of everything (or some apps); resolves to the task ID. */
export function useRunBackup() {
  return useMutation({
    mutationFn: (apps?: string[]) =>
      unwrap(api.POST('/api/backups/run', { body: apps ? { apps } : {} })).then((r) => r.taskId),
  })
}

/** Starts restoring an app from one of its backups; resolves to the task ID. */
export function useRestoreBackup() {
  return useMutation({
    mutationFn: (b: { app: string; file: string }) =>
      unwrap(api.POST('/api/backups/restore', { body: b })).then((r) => r.taskId),
  })
}
