import type { SetupStep } from '../../api/setup'

/** How the Settings page groups its sections once setup is complete. */
const headings: { heading: string; ids: string[] }[] = [
  { heading: 'This machine', ids: ['services', 'host', 'scratch', 'nas'] },
  { heading: 'Downloads', ids: ['vpn', 'downloads', 'usenet', 'indexers'] },
  { heading: 'Library', ids: ['apps', 'plex', 'livetv', 'requests'] },
  { heading: 'Access & alerts', ids: ['domain', 'notify', 'backups'] },
]

/** The steps under their headings, in order; any step not listed goes under Other. */
export function sectionsOf(steps: SetupStep[]) {
  const out = headings
    .map((h) => ({ heading: h.heading, steps: h.ids.flatMap((id) => steps.filter((s) => s.id === id)) }))
    .filter((h) => h.steps.length > 0)
  const rest = steps.filter((s) => !headings.some((h) => h.ids.includes(s.id)))
  return rest.length ? [...out, { heading: 'Other', steps: rest }] : out
}
