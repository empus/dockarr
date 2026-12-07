import type { ReactNode } from 'react'
import type { MediaDetails } from '../../api/media'
import type { components } from '../../api/schema'
import { Progress } from '../../components/ui/Progress'
import { formatAgo, formatBytes, formatCount, formatDate, formatDuration } from '../../lib/format'
import styles from './MediaPanel.module.css'

type File = components['schemas']['File']
type Grab = components['schemas']['Grab']

const movieStatus: Record<string, string> = { announced: 'Announced', inCinemas: 'In cinemas', released: 'Released' }
const seriesStatus: Record<string, string> = { continuing: 'Continuing', ended: 'Ended', upcoming: 'Upcoming' }

/** A file in one line, e.g. WEBDL-1080p · HEVC · EAC3 5.1 · 1.4G. */
function fileLine(f: File) {
  return [
    f.quality,
    f.quality?.includes(f.resolution ?? '') ? '' : f.resolution,
    f.video,
    f.audio,
    f.size ? formatBytes(f.size) : '',
    f.bitrate ? `${(f.bitrate / 1000).toFixed(1)} Mbit/s` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

const grabLine = (g: Grab) => `${formatDate(g.date)}${g.indexer ? ` from ${g.indexer}` : ''}`
const unixDate = (t: number) => formatDate(new Date(t * 1000).toISOString())

function Section({ title, note, children }: { title: string; note?: string; children: ReactNode }) {
  return (
    <section className={styles.section}>
      <h3 className={styles.sectionTitle}>
        {title}
        {note && <span>{note}</span>}
      </h3>
      {children}
    </section>
  )
}

/** Label and value rows; rows whose value is empty are left out. */
function Facts({ rows }: { rows: [string, ReactNode][] }) {
  const shown = rows.filter(([, v]) => v !== '' && v !== undefined && v !== null && v !== false)
  if (shown.length === 0) return null
  return (
    <dl className={styles.rows}>
      {shown.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  )
}

/** The panel's sections: the episode, the library, Sonarr or Radarr, and
 *  the request, each only when an app had it. */
export function MediaSections({ d }: { d: MediaDetails }) {
  const e = d.episode
  const p = d.plex
  const s = d.series
  const m = d.movie
  const r = d.request
  return (
    <>
      {e && (
        <Section
          title="This episode"
          note={`S${String(e.season).padStart(2, '0')}E${String(e.number).padStart(2, '0')}`}
        >
          <Facts
            rows={[
              ['Aired', e.aired ? formatDate(e.aired) : ''],
              ['File', e.file ? fileLine(e.file) : e.hasFile ? 'Downloaded' : 'Not downloaded yet'],
              ['Release group', e.file?.group],
              ['Grabbed', e.grabbed && <span title={e.grabbed.release}>{grabLine(e.grabbed)}</span>],
            ]}
          />
          {e.summary && <p className={`${styles.small} ${styles.clamp}`}>{e.summary}</p>}
        </Section>
      )}

      {p && (
        <Section title="In your library" note={['Plex', p.library].filter(Boolean).join(' · ')}>
          <Facts
            rows={[
              ['File', p.file ? fileLine(p.file) : ''],
              ['Episodes', p.episodes ? formatCount(p.episodes) : ''],
              ['Added', p.added ? unixDate(p.added) : ''],
              [
                'Watched',
                p.counted &&
                  (p.plays
                    ? `${formatCount(p.plays)} ${p.plays === 1 ? 'play' : 'plays'} · ${formatDuration(p.seconds)}` +
                      (p.last ? ` · last ${formatAgo(p.last)}` : '')
                    : 'Not yet'),
              ],
            ]}
          />
          {p.watchers.length > 0 && (
            <ul className={styles.watchers} aria-label="Who watched it">
              {p.watchers.slice(0, 12).map((w) => (
                <li key={w.name}>
                  {w.name} <span className="muted">×{w.plays}</span>
                </li>
              ))}
            </ul>
          )}
        </Section>
      )}

      {s && (
        <Section
          title="Sonarr"
          note={[seriesStatus[s.status] ?? s.status, s.monitored ? 'monitored' : 'not monitored'].join(' · ')}
        >
          <Facts
            rows={[
              ['Quality profile', s.profile],
              [
                'Next episode',
                s.next
                  ? `${formatDate(s.next)}, ${new Date(s.next).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`
                  : '',
              ],
              ['On disk', s.size ? formatBytes(s.size) : ''],
            ]}
          />
          {s.seasons.length > 0 && (
            <ul className={styles.seasons}>
              {s.seasons.map((sn) => (
                <li key={sn.number} className={sn.monitored ? '' : styles.unmonitored}>
                  <span>
                    {sn.number === 0 ? 'Specials' : `Season ${sn.number}`}{' '}
                    <span className="muted">
                      {sn.have}/{sn.total}
                    </span>
                  </span>
                  <Progress
                    value={sn.total ? (sn.have / sn.total) * 100 : 0}
                    tone={sn.total && sn.have >= sn.total ? 'ok' : 'accent'}
                  />
                </li>
              ))}
            </ul>
          )}
        </Section>
      )}

      {m && (
        <Section
          title="Radarr"
          note={[movieStatus[m.status] ?? m.status, m.monitored ? 'monitored' : 'not monitored'].join(' · ')}
        >
          <Facts
            rows={[
              ['File', m.file ? fileLine(m.file) : m.hasFile ? 'Downloaded' : 'Not downloaded yet'],
              ['Release group', m.file?.group],
              ['Quality profile', m.profile],
              ['Released', m.released ? formatDate(m.released) : ''],
              ['Grabbed', m.grabbed && <span title={m.grabbed.release}>{grabLine(m.grabbed)}</span>],
            ]}
          />
        </Section>
      )}

      {r && (
        <Section title="Request" note="Seerr">
          <p className={styles.small}>
            Requested by {r.by} on {formatDate(r.date)} · {r.status}
            {r.count > 1 && <span className="muted"> · {r.count} requests in all</span>}
          </p>
        </Section>
      )}
    </>
  )
}
