import { useState } from 'react'
import { usePlexMedia, type Library, type StatsRange } from '../../api/plexStats'
import { Card } from '../../components/ui/Card'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { formatAgo, formatCount, formatDuration } from '../../lib/format'
import { Shelf, shelfIds } from './Shelf'
import styles from './StatsPage.module.css'

/** What a library holds, e.g. "1,204 shows · 3,880 episodes". */
function holds(l: Library) {
  const kinds: Record<string, [string, string?, string?]> = {
    movie: ['movies'],
    show: ['shows', 'seasons', 'episodes'],
    artist: ['artists', 'albums', 'tracks'],
    photo: ['folders', undefined, 'photos'],
  }
  const [a, b, c] = kinds[l.section_type] ?? ['items']
  return [
    `${formatCount(l.count)} ${a}`,
    b && l.parent_count ? `${formatCount(l.parent_count)} ${b}` : '',
    c && l.child_count ? `${formatCount(l.child_count)} ${c}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

/** The libraries, then the range's most watched and most popular titles,
 *  in all libraries or the one picked. */
export function MediaTab({ range }: { range: StatsRange }) {
  const [section, setSection] = useState('')
  const { data, error } = usePlexMedia(range, section)
  if (error)
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  if (!data) return <p className="muted">Loading…</p>
  const shelves = shelfIds.flatMap((id) => data.cards.filter((c) => c.stat_id === id && c.rows?.length))

  return (
    <>
      <Panel title={`Libraries · ${data.libraries.length}`}>
        {data.libraries.length === 0 ? (
          <p className="muted">
            Tautulli hasn't read your Plex libraries yet. It does so a few minutes after it starts.
          </p>
        ) : (
          <div className={styles.libraries} role="radiogroup" aria-label="Library">
            {[{ section_id: 0, section_name: 'All libraries' } as Library, ...data.libraries].map((l) => {
              const id = l.section_id ? String(l.section_id) : ''
              return (
                <button
                  key={id || 'all'}
                  type="button"
                  role="radio"
                  aria-checked={section === id}
                  className={styles.library}
                  onClick={() => setSection(id)}
                >
                  <Card className={styles.libraryCard}>
                    <span className="label">{l.section_type || 'all'}</span>
                    <strong>{l.section_name}</strong>
                    {id ? (
                      <>
                        <span className="muted">{holds(l)}</span>
                        <span className={styles.of}>
                          {formatCount(l.plays)} plays · {formatDuration(l.duration)} · last{' '}
                          {formatAgo(l.last_accessed)}
                        </span>
                      </>
                    ) : (
                      <span className="muted">Top titles across every library</span>
                    )}
                  </Card>
                </button>
              )
            })}
          </div>
        )}
      </Panel>
      {shelves.length === 0 ? (
        <p className="muted">Nothing was played in this range{section ? ' in this library' : ''}.</p>
      ) : (
        shelves.map((c) => <Shelf key={c.stat_id} card={c} wrap />)
      )}
    </>
  )
}
