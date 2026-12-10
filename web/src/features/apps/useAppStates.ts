import { stackProject } from '../../api/client'
import { useContainers } from '../../api/queries'
import { useStack } from '../../api/stack'

/**
 * off: turned off in Settings → Services. pending: on, but its container
 * doesn't exist yet (setup or the Stack page hasn't deployed it). stopped:
 * the container exists but isn't running.
 */
export type AppState = 'off' | 'pending' | 'stopped' | 'running'

export type AppStatus = { id: string; name: string; state: AppState }

/** Each app's state, from the stack settings and the containers; undefined
 *  until both have loaded. */
export function useAppStates(ids: readonly string[]): AppStatus[] | undefined {
  const services = useStack().data?.services
  const containers = useContainers().data
  if (!services || !containers) return undefined
  return ids.map((id) => {
    const svc = services.find((s) => s.id === id)
    const c = containers.find((c) => c.project === stackProject && c.service === id)
    const state: AppState = !svc?.enabled ? 'off' : !c ? 'pending' : c.state === 'running' ? 'running' : 'stopped'
    return { id, name: svc?.name ?? id, state }
  })
}

/** The apps that are turned on but not running. */
export const notRunning = (apps: AppStatus[] | undefined) =>
  (apps ?? []).filter((a) => a.state === 'pending' || a.state === 'stopped')
