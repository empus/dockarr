import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { appUrl } from '../lib/appUrl'
import { api, unwrap } from './client'
import { domainKey } from './setup'
import type { components } from './schema'

export type StackView = components['schemas']['StackOutputBody']
export type ServiceView = components['schemas']['ServiceView']
export type SettingView = components['schemas']['SettingView']
export type Plan = components['schemas']['PlanView']
export type TaskInfo = components['schemas']['Info']

const keys = {
  stack: ['stack'] as const,
  plan: ['stack', 'plan'] as const,
  containers: ['containers'] as const,
}

export function useStack() {
  return useQuery({ queryKey: keys.stack, queryFn: () => unwrap(api.GET('/api/stack')) })
}

export function usePlan() {
  return useQuery({ queryKey: keys.plan, queryFn: () => unwrap(api.GET('/api/stack/plan')) })
}

/** Published host port of each running-capable service's web UI, by service ID (its container name). */
export function useAppPorts(): Record<string, string> {
  const { data } = useStack()
  const ports: Record<string, string> = {}
  for (const svc of data?.services ?? []) {
    const port = svc.webPort && svc.settings.find((s) => s.key === `port_${svc.webPort}`)?.value
    if (svc.enabled && port) ports[svc.id] = port
  }
  return ports
}

export type AppRoute = components['schemas']['AppRoute']

/** Each app's addresses on the domain (on the LAN, and public through the tunnel), by service ID. */
export function useAppRoutes(): Record<string, AppRoute[]> {
  const { data = [] } = useQuery({ queryKey: [...keys.stack, 'routes'], queryFn: () => unwrap(api.GET('/api/routes')) })
  const out: Record<string, AppRoute[]> = {}
  for (const r of data) (out[r.id] ??= []).push(r)
  return out
}

/** Where the browser opens each app: its HTTPS name on your network when it
 *  has one, else its port on this server. Undefined for an app that's off. */
export function useAppAddress(): (id: string) => string | undefined {
  const ports = useAppPorts()
  const routes = useAppRoutes()
  return (id) => {
    const lan = routes[id]?.find((r) => !r.public)
    if (lan) return lan.url.replace(/\/$/, '')
    return ports[id] ? appUrl(ports[id]) : undefined
  }
}

/** Refreshes everything a stack or container change can affect, including
 *  the DNS records the apps' names need. */
export function useRefreshStack() {
  const qc = useQueryClient()
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: keys.stack }),
      qc.invalidateQueries({ queryKey: keys.containers }),
      qc.invalidateQueries({ queryKey: domainKey }),
    ])
}

export function useSaveService() {
  const refresh = useRefreshStack()
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; enabled?: boolean; values?: Record<string, string> }) =>
      unwrap(api.PUT('/api/stack/services/{id}', { params: { path: { id } }, body })),
    onSuccess: refresh,
  })
}

export function useSaveGlobal() {
  const refresh = useRefreshStack()
  return useMutation({
    mutationFn: (values: Record<string, string>) => unwrap(api.PUT('/api/stack/global', { body: { values } })),
    onSuccess: refresh,
  })
}

/** Starts an apply of all pending changes, or only some services, then
 *  (with dns) brings Cloudflare's DNS in step. Resolves to the task ID. */
export function useApply() {
  return useMutation({
    mutationFn: ({ services, dns }: { services?: string[]; dns?: boolean } = {}) =>
      unwrap(api.POST('/api/stack/apply', { body: { services, dns } })).then((r) => r.taskId),
  })
}

/** Sends the current settings to the running apps, restarting nothing. Resolves to the task ID. */
export function useConnect() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/stack/connect')).then((r) => r.taskId),
  })
}

export function useContainerAction() {
  const refresh = useRefreshStack()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: 'start' | 'stop' | 'restart' }) =>
      unwrap(api.POST('/api/containers/{id}/{action}', { params: { path: { id, action } } })),
    onSettled: refresh,
  })
}

/** Pulls a stack service's image and recreates it. Resolves to the task ID. */
export function useUpdateContainer() {
  return useMutation({
    mutationFn: (id: string) =>
      unwrap(api.POST('/api/containers/{id}/update', { params: { path: { id } } })).then((r) => r.taskId),
  })
}
