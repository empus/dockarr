import { useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'
import type { components } from './schema'

export type HealEvent = components['schemas']['Event']

/** What the self-heal job did recently. */
export function useHeal() {
  return useQuery({
    queryKey: ['heal'],
    queryFn: () => unwrap(api.GET('/api/heal')),
    refetchInterval: 30000,
  })
}
