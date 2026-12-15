import { lookup, monitored, profiles } from './add.ts'
import { calendar } from './calendar.ts'
import { containerDetail, containers } from './containers.ts'
import { recent, wantedPage } from './downloads.ts'
import { events, eventStatus } from './events.ts'
import * as misc from './misc.ts'
import { activity, history, plexMedia, plexUsers, summary } from './plex.ts'
import { domain, indexers, plex, setup, tunnel, vpn } from './setup.ts'
import { stack } from './stack.ts'
import type { Fixtures } from './types.ts'

/** The demo's answer to every GET the UI makes, by OpenAPI path. */
export const fixtures: Fixtures = {
  '/api/auth/status': misc.signedIn,
  '/api/containers': { items: containers },
  '/api/containers/{id}': (_, p) => containerDetail(p.id),
  '/api/stack': stack,
  '/api/stack/plan': misc.plan,
  '/api/routes': misc.routes,
  '/api/system': misc.system,
  '/api/setup': setup,
  '/api/setup/vpn': vpn,
  '/api/setup/plex': plex,
  '/api/setup/domain': domain,
  '/api/tunnel': tunnel,
  '/api/indexers': indexers,
  '/api/storage': misc.storage,
  '/api/heal': misc.heal,
  '/api/updates': misc.updates,
  '/api/backups': misc.backups,
  '/api/requests': (q) => misc.requests(q),
  '/api/passkeys': misc.passkeys,
  '/api/users': misc.users,
  '/api/downloads/wanted': (q) => wantedPage(q),
  '/api/downloads/recent': recent,
  '/api/downloads/calendar': calendar,
  '/api/downloads/lookup': (q) => lookup(q),
  '/api/downloads/profiles': profiles,
  '/api/downloads/monitored': (q) => monitored(q),
  '/api/stats/summary': (q) => summary(q),
  '/api/stats/users': plexUsers,
  '/api/stats/media': plexMedia,
  '/api/stats/history': (q) => history(q),
  '/api/stats/activity': activity,
  '/api/livetv/sources': [],
  '/api/events': (q) => events(q),
  '/api/events/status': eventStatus,
}

export { misc }
export { snapshot } from './downloads.ts'
export { logLines, statsSamples } from './containers.ts'
