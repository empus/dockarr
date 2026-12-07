import { useStack, type ServiceView } from '../../api/stack'
import { DnsPanel } from '../dns/DnsPanel'
import { StepTools } from '../setup/StepTools'

/** Traefik and cloudflared serve every app's name, so they show all of them. */
const servesAll = ['traefik', 'cloudflared']

/**
 * What can be done for a service besides its settings, on the Stack page
 * and its own page: its Settings section's actions and checks, and its names in
 * Cloudflare.
 */
export function ServiceTools({ svc }: { svc: ServiceView }) {
  const { data: stack } = useStack()
  if (!stack || !svc.enabled) return null
  const all = servesAll.includes(svc.id)
  const named = svc.settings.some((s) => s.key === 'subdomain')
  return (
    <>
      <StepTools svc={svc} stack={stack} />
      {(all || named) && (
        <DnsPanel
          title={all ? 'Names on your domain' : `${svc.name}'s names`}
          app={all ? undefined : svc.id}
          tunnel={svc.id === 'cloudflared' || svc.id === 'seerr'}
        />
      )}
    </>
  )
}
