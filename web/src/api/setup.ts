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
export function useVpnStatus(enabled = true) {
  return useQuery({
    queryKey: [...key, 'vpn'],
    queryFn: () => unwrap(api.GET('/api/setup/vpn')),
    refetchInterval: 5000,
    enabled,
  })
}

export type PlexState = components['schemas']['PlexState']

/** The signed-in Plex account and its servers. */
export function usePlex() {
  return useQuery({ queryKey: [...key, 'plex'], queryFn: () => unwrap(api.GET('/api/setup/plex')) })
}

/** Starts a Plex sign-in; resolves to the PIN and the plex.tv page that approves it. */
export function usePlexPin() {
  return useMutation({ mutationFn: () => unwrap(api.POST('/api/setup/plex/pin')) })
}

export type DnsRecord = components['schemas']['DNSRecord']

export const domainKey = [...key, 'domain'] as const

/** Each app's name on the domain, the record it needs and any records in its
 *  way, and dockarr's records no app uses any more. It reads Cloudflare, so
 *  it isn't refetched more than once a minute unless something changes. */
export function useDomainRecords() {
  return useQuery({
    queryKey: domainKey,
    queryFn: () => unwrap(api.GET('/api/setup/domain')),
    staleTime: 60_000,
  })
}

export type TunnelState = components['schemas']['TunnelState']

/** The Cloudflare tunnel's live status, refreshed every few seconds while shown. */
export function useTunnel(enabled = true) {
  return useQuery({
    queryKey: [...key, 'tunnel'],
    queryFn: () => unwrap(api.GET('/api/tunnel')),
    refetchInterval: 5000,
    enabled,
  })
}
