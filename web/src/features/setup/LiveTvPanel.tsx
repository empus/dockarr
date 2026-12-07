import type { StackView } from '../../api/stack'
import { IptvPanel } from './IptvPanel'
import { StreamsPanel } from './StreamsPanel'

/** The Live TV step's panel: Dispatcharr's IPTV sources and MediaMTX's
 *  streams, for whichever is on. only shows one app's part. */
export function LiveTvPanel({
  stack,
  onChange,
  only,
  hotkeys = true,
}: {
  stack: StackView
  onChange: () => void
  only?: string
  hotkeys?: boolean
}) {
  const on = (id: string) => (!only || only === id) && !!stack.services.find((s) => s.id === id)?.enabled
  return (
    <>
      {on('dispatcharr') && <IptvPanel onChange={onChange} hotkeys={hotkeys} />}
      {on('mediamtx') && <StreamsPanel />}
      {!only && !on('dispatcharr') && !on('mediamtx') && (
        <p className="muted">
          Tunarr's channels are made in Tunarr: open it below, then register in Plex again to add new ones.
        </p>
      )}
    </>
  )
}
