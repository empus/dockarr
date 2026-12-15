import type { Download } from '../../api/downloads'
import type { Tone } from '../../components/ui/Led'

export const clientName = { qbittorrent: 'qBittorrent', sabnzbd: 'SABnzbd' } as const
export const appName = { sonarr: 'Sonarr', radarr: 'Radarr' } as const

const states: Record<Download['state'], string> = {
  downloading: 'Downloading',
  stalled: 'Stalled: no peers are sending',
  queued: 'Queued',
  paused: 'Paused',
  checking: 'Checking',
  processing: 'Unpacking',
  seeding: 'Seeding',
  done: 'Finished',
  failed: 'Failed',
}

// Sonarr's and Radarr's tracked states, once the client has finished.
const imports: Record<string, string> = {
  importPending: 'Waiting to import',
  importBlocked: 'Needs import: check the match',
  importing: 'Importing',
  failedPending: 'Failed: will search for another',
  failed: 'Failed',
}

const tones: Record<Download['state'], Tone> = {
  downloading: 'ok',
  processing: 'ok',
  stalled: 'warn',
  failed: 'err',
  paused: 'off',
  queued: 'off',
  done: 'off',
  checking: 'info',
  seeding: 'info',
}

/** What a download is doing, in words, and its light's tone. Once the
 *  client has finished, that's what Sonarr or Radarr is doing with it. */
export function stateOf(d: Download): { label: string; tone: Tone } {
  const m = d.media
  if (m && d.progress >= 1 && imports[m.state]) {
    const bad = m.state.startsWith('failed') || m.health === 'error'
    return { label: imports[m.state], tone: bad ? 'err' : m.health === 'warning' ? 'warn' : 'info' }
  }
  if (lost(d)) return { label: 'Files missing', tone: 'err' }
  return { label: d.state === 'processing' ? d.status || states.processing : states[d.state], tone: tones[d.state] }
}

/** qBittorrent can't find a torrent's files: they were moved or deleted outside it. */
export const lost = (d: Download) => d.client === 'qbittorrent' && d.live && d.status === 'missingFiles'

/** A failed torrent can have its files checked again, e.g. once they're put back. */
export const recheckable = (d: Download) => d.client === 'qbittorrent' && d.live && d.state === 'failed'

/** A download can be paused or resumed while it's in its client's queue. */
export const pausable = (d: Download) =>
  d.live && ['downloading', 'stalled', 'queued', 'paused', 'checking'].includes(d.state)

/** dockarr removes only downloads still in progress, or failed ones: finished files are the user's. */
export const removable = (d: Download) =>
  d.live && (d.state === 'failed' || (d.progress < 1 && !['seeding', 'done', 'processing'].includes(d.state)))

/** Sonarr or Radarr holds it until you import it or reject the release. */
export const needsImport = (d: Download) => d.media?.state === 'importBlocked'

/** A download in trouble: stalled, failed, or held by Sonarr or Radarr. */
export const needsLook = (d: Download) => ['warn', 'err'].includes(stateOf(d).tone)
