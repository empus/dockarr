import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useEventSource } from '../lib/useEventSource'
import { api, unwrap } from './client'
import type { components } from './schema'

export type BotConfig = components['schemas']['BotConfig']
export type ChannelConfig = components['schemas']['ChannelConfig']
export type ServerConfig = components['schemas']['ServerConfig']
export type BotView = components['schemas']['BotView']
export type BotStatus = components['schemas']['BotStatus']
export type ConnStatus = components['schemas']['Status']
export type CheckResult = components['schemas']['CheckResult']
export type Preset = components['schemas']['Preset']
export type BotUser = components['schemas']['BotUser']
export type UserView = components['schemas']['UserView']
export type SeerrUser = components['schemas']['SeerrUser']
export type CommandInfo = components['schemas']['CommandInfo']
export type RawLine = components['schemas']['RawLine']
export type AuditEntry = components['schemas']['AuditEntry']
/** Secrets to change: a value sets one, null clears it, a missing key keeps it. */
export type SecretChanges = Record<string, string | null>
export type BotInput = { name: string; enabled: boolean; config: BotConfig; secrets?: SecretChanges }
export type UserInput = Omit<BotUser, 'id' | '$schema'>

const key = ['irc'] as const

export function useBots() {
  return useQuery({ queryKey: [...key, 'bots'], queryFn: () => unwrap(api.GET('/api/chat/bots')) })
}

export function usePresets() {
  return useQuery({
    queryKey: [...key, 'presets'],
    queryFn: () => unwrap(api.GET('/api/chat/presets')),
    staleTime: Infinity,
  })
}

export function useCommands() {
  return useQuery({
    queryKey: [...key, 'commands'],
    queryFn: () => unwrap(api.GET('/api/chat/commands')),
    staleTime: Infinity,
  })
}

/** Every bot's live state, kept current over the chat stream. */
export function useBotStatuses(enabled = true) {
  const [statuses, setStatuses] = useState<BotStatus[] | null>(null)
  useEventSource(enabled ? '/api/stream/chat' : null, { chat: (d) => setStatuses(d as BotStatus[]) })
  return statuses
}

export function useSaveBot() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id?: number; body: BotInput }) =>
      id
        ? unwrap(api.PUT('/api/chat/bots/{id}', { params: { path: { id } }, body }))
        : unwrap(api.POST('/api/chat/bots', { body })).then((bot) => ({ bot, outcome: 'started' as const })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...key, 'bots'] }),
  })
}

export function useDeleteBot() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/api/chat/bots/{id}', { params: { path: { id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  })
}

export function useCopyBot() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/api/chat/bots/{id}/copy', { params: { path: { id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...key, 'bots'] }),
  })
}

/** Tests a connection with unsaved settings; id lends a saved bot's secrets. */
export function useCheckBot() {
  return useMutation({
    mutationFn: (body: { id?: number; config: BotConfig; secrets?: SecretChanges }) =>
      unwrap(api.POST('/api/chat/check', { body })),
  })
}

/** Reconnects a bot: to the named server, or the next one. */
export function useJump() {
  return useMutation({
    mutationFn: ({ id, server }: { id: number; server?: string }) =>
      unwrap(api.POST('/api/chat/bots/{id}/jump', { params: { path: { id } }, body: { server } })),
  })
}

export function useRawLog(id: number, live: boolean) {
  return useQuery({
    queryKey: [...key, 'raw', id],
    queryFn: () => unwrap(api.GET('/api/chat/bots/{id}/raw', { params: { path: { id } } })),
    refetchInterval: live ? 1000 : false,
  })
}

export function useAudit(id: number) {
  return useQuery({
    queryKey: [...key, 'audit', id],
    queryFn: () => unwrap(api.GET('/api/chat/bots/{id}/audit', { params: { path: { id }, query: { limit: 200 } } })),
    refetchInterval: 15_000,
  })
}

/** Whether bots can connect through Gluetun's proxy, and if not, why. */
export function useVpnProxy(enabled = true) {
  return useQuery({
    queryKey: [...key, 'vpn-proxy'],
    enabled,
    queryFn: () => unwrap(api.GET('/api/chat/vpn-proxy')),
    refetchInterval: 10_000,
  })
}

export function useSeerrUsers(enabled = true) {
  return useQuery({
    queryKey: [...key, 'seerr-users'],
    enabled,
    queryFn: () => unwrap(api.GET('/api/chat/seerr-users')),
    staleTime: 60_000,
  })
}

export function useBotUsers(id: number) {
  return useQuery({
    queryKey: [...key, 'users', id],
    queryFn: () => unwrap(api.GET('/api/chat/bots/{id}/users', { params: { path: { id } } })),
  })
}

export function useSaveUser(bot: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id?: number; body: UserInput }) =>
      id
        ? unwrap(api.PUT('/api/chat/bots/{id}/users/{user}', { params: { path: { id: bot, user: id } }, body }))
        : unwrap(api.POST('/api/chat/bots/{id}/users', { params: { path: { id: bot } }, body })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...key, 'users', bot] }),
  })
}

export function useDeleteUser(bot: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) =>
      unwrap(api.DELETE('/api/chat/bots/{id}/users/{user}', { params: { path: { id: bot, user: id } } })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...key, 'users', bot] }),
  })
}

/** The alert categories, in the order the routing grid shows them, with what each covers. */
export const categories: { id: string; label: string; help: string }[] = [
  { id: 'apps', label: 'Apps', help: 'An app stopped working, or works again' },
  { id: 'vpn', label: 'VPN', help: 'The VPN dropped, moved server or came back' },
  { id: 'storage', label: 'Storage', help: 'The share, scratch disk or NAS' },
  { id: 'backups', label: 'Backups', help: 'A backup failed' },
  { id: 'repairs', label: 'Repairs', help: 'Self-heal fixed something by itself' },
  { id: 'updates', label: 'Updates', help: 'New versions of apps' },
  { id: 'downloads', label: 'Held downloads', help: 'A download needs a manual import' },
  { id: 'imports', label: 'Imports', help: 'Episodes and films imported' },
  { id: 'requests', label: 'New requests', help: 'Requests waiting for approval' },
  { id: 'available', label: 'Available', help: 'A request is ready to watch' },
]

/** Category presets for a channel. */
export const alertPresets = {
  ops: ['apps', 'vpn', 'storage', 'backups', 'repairs', 'updates', 'downloads', 'requests'],
  media: ['imports', 'available'],
}
