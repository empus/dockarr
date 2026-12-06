import { useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type SystemView = components['schemas']['SystemOutputBody']

/** The whole machine's CPU and memory use, and the Docker host's size, refreshed every few seconds. */
export function useSystem() {
  return useQuery({ queryKey: ['system'], queryFn: () => unwrap(api.GET('/api/system')), refetchInterval: 3000 })
}
