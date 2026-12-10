import { QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createPasskey, getPasskey } from '../lib/passkey'
import { ApiError, api, unwrap } from './client'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (count, err) => !(err instanceof ApiError && err.status < 500) && count < 2,
    },
  },
})

const keys = {
  auth: ['auth'] as const,
  containers: ['containers'] as const,
  container: (id: string) => ['containers', id] as const,
  passkeys: ['passkeys'] as const,
}

export function useAuthStatus() {
  return useQuery({ queryKey: keys.auth, queryFn: () => unwrap(api.GET('/api/auth/status')) })
}

export function useContainers() {
  return useQuery({
    queryKey: keys.containers,
    queryFn: () => unwrap(api.GET('/api/containers')).then((r) => r.items),
    refetchInterval: 5000,
  })
}

export function useContainer(id: string) {
  return useQuery({
    queryKey: keys.container(id),
    queryFn: () => unwrap(api.GET('/api/containers/{id}', { params: { path: { id } } })),
    refetchInterval: 10000,
  })
}

type Credentials = { username: string; password: string; setupCode?: string }

/** Sign in, or create the first admin (with the setup code) when `setup` is true. */
export function useSignIn(setup: boolean) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ setupCode = '', ...body }: Credentials) =>
      unwrap(
        setup ? api.POST('/api/auth/setup', { body: { ...body, setupCode } }) : api.POST('/api/auth/login', { body }),
      ),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.auth }),
  })
}

export function useSignOut() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/auth/logout')),
    onSuccess: () => qc.resetQueries(),
  })
}

/** Usernameless sign-in with a passkey on this device or a nearby phone. */
export function usePasskeySignIn() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async () => {
      const { options } = await unwrap(api.POST('/api/auth/passkey/begin'))
      const credential = await getPasskey(options)
      return unwrap(api.POST('/api/auth/passkey/finish', { body: { credential } }))
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.auth }),
  })
}

export function usePasskeys() {
  return useQuery({
    queryKey: keys.passkeys,
    queryFn: () => unwrap(api.GET('/api/passkeys')).then((r) => r.items),
  })
}

export function useAddPasskey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (name: string) => {
      const { options } = await unwrap(api.POST('/api/passkeys/begin'))
      const credential = await createPasskey(options)
      return unwrap(api.POST('/api/passkeys', { body: { name, credential } }))
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.passkeys }),
  })
}

export function useRemovePasskey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE('/api/passkeys/{id}', { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.passkeys }),
  })
}

/** Change the password; the server signs out every other session. */
export function useChangePassword() {
  return useMutation({
    mutationFn: (body: { current: string; new: string }) => unwrap(api.PUT('/api/auth/password', { body })),
  })
}

/** Sign out every other session of the signed-in user. */
export function useSignOutOthers() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/auth/signout-others')).then((r) => r.removed),
  })
}
