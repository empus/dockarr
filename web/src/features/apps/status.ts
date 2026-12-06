import type { Container } from '../../api/client'
import type { Tone } from '../../components/ui/Led'

/** Maps container state and health to a status light tone and label. */
export function containerStatus(c: Pick<Container, 'state' | 'health'>): { tone: Tone; label: string } {
  if (c.health === 'unhealthy') return { tone: 'err', label: 'unhealthy' }
  if (c.state === 'restarting' || c.state === 'dead') return { tone: 'err', label: c.state }
  if (c.health === 'starting') return { tone: 'info', label: 'starting' }
  if (c.state === 'running') return { tone: 'ok', label: c.health === 'healthy' ? 'healthy' : 'running' }
  if (c.state === 'paused') return { tone: 'warn', label: 'paused' }
  return { tone: 'off', label: c.state }
}

/** True when a container needs attention on the dashboard. */
export function needsAttention(c: Container): boolean {
  return containerStatus(c).tone === 'err'
}
