import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type SetupStep = components['schemas']['Step']
export type SetupCheck = components['schemas']['Check']
export type SetupInput = components['schemas']['Input']
export type SetupRunning = components['schemas']['Running']

const key = ['setup'] as const

export function useSetup() {
  return useQuery({
    queryKey: key,
    queryFn: () => unwrap(api.GET('/api/setup')),
    // While a setup task runs, poll so the page notices when it ends.
    refetchInterval: (q) => (q.state.data?.running ? 2000 : false),
  })
}

export function useRefreshSetup() {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: key })
}

/** Runs a step's checks (action "check") or an action. Resolves to the task ID. */
export function useSetupAction() {
  return useMutation({
    mutationFn: ({ step, action, input }: { step: string; action: string; input?: SetupInput }) =>
      unwrap(
        api.POST('/api/setup/steps/{id}/{action}', { params: { path: { id: step, action } }, body: input ?? {} }),
      ).then((r) => r.taskId),
  })
}

export function useSetStepDone() {
  const refresh = useRefreshSetup()
  return useMutation({
    mutationFn: ({ step, done }: { step: string; done: boolean }) =>
      unwrap(api.PUT('/api/setup/steps/{id}', { params: { path: { id: step } }, body: { done } })),
    onSuccess: refresh,
  })
}

export function useNfsExports() {
  return useMutation({
    mutationFn: (server: string) =>
      unwrap(api.GET('/api/setup/nas/exports', { params: { query: { server } } })).then((r) => r.exports),
  })
}

export type VpnStatus = components['schemas']['VPNStatus']

/** gluetun's state, refreshed every few seconds while shown. */
export function useVpnStatus() {
  return useQuery({
    queryKey: [...key, 'vpn'],
    queryFn: () => unwrap(api.GET('/api/setup/vpn')),
    refetchInterval: 5000,
  })
}
