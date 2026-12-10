import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'
import type { Role } from './useRole'

export type Account = components['schemas']['AccountView']

const key = ['users'] as const

/** Every account (admins only). */
export function useUsers(enabled: boolean) {
  return useQuery({ queryKey: key, queryFn: () => unwrap(api.GET('/api/users')).then((r) => r.users), enabled })
}

/** Adds an account; resolves to it and its one-time password. */
export function useAddUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { username: string; role: Role }) => unwrap(api.POST('/api/users', { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })
}

/** Changes an account's role; the server signs it out everywhere. */
export function useSetUserRole() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, role }: { id: number; role: Role }) =>
      unwrap(api.PUT('/api/users/{id}/role', { params: { path: { id } }, body: { role } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })
}

/** Gives an account a new one-time password and signs it out everywhere. */
export function useResetUserPassword() {
  return useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/api/users/{id}/password', { params: { path: { id } } })),
  })
}

/** Removes an account with its sessions and passkeys. */
export function useRemoveUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/users/{id}', { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })
}
