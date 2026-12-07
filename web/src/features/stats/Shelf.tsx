import { plexImage, type Card, type CardRow } from '../../api/plexStats'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatCount, formatDuration } from '../../lib/format'
import { MediaButton, MediaEye, PosterEye } from '../media/MediaButton'
import { ChartPanel } from './charts/ChartPanel'
import { Poster } from './Poster'
import styles from './StatsPage.module.css'

/** The cards shown as poster shelves, in order. */
export const shelfIds = ['top_movies', 'popular_movies', 'top_tv', 'popular_tv', 'top_music', 'popular_music']

const music = (c: Card) => c.stat_id.endsWith('music')
const popular = (c: Card) => c.stat_id.startsWith('popular')
const recent = (c: Card) => c.stat_id === 'last_watched'

/** A row's poster: a show's rather than an episode's. */
const art = (r: CardRow) => r.grandparent_thumb || r.thumb

/** How a row opens its details panel. */
const media = (r: CardRow) => ({
  item: { plex: String(r.rating_key) },
  preview: { title: r.title, poster: art(r) ? plexImage(art(r) ?? '', 112, 168) : undefined },
})

/** What a shelf says under each title. */
function detail(c: Card, r: CardRow) {
  if (recent(c)) return `${r.friendly_name} · ${formatAgo(r.last_play ?? 0)}`
  if (popular(c)) return `${formatCount(r.users_watched ?? 0)} ${r.users_watched === 1 ? 'user' : 'users'}`
  return `${formatCount(r.total_plays)} ${r.total_plays === 1 ? 'play' : 'plays'} · ${formatDuration(r.total_duration ?? 0)}`
}

/** One of Tautulli's top lists as a row of posters, or as a table. */
export function Shelf({ card, wrap = false }: { card: Card; wrap?: boolean }) {
  const rows = card.rows ?? []
  return (
    <ChartPanel
      title={card.stat_title}
      chart={
        rows.length === 0 ? (
          <p className="muted">Nothing played in this range.</p>
        ) : (
          <ol className={wrap ? `${styles.shelf} ${styles.wrap}` : styles.shelf}>
            {rows.map((r, i) => (
              <li key={`${r.rating_key}-${i}`}>
                <MediaButton {...media(r)} className={styles.shelfItem}>
                  <PosterEye>
                    <Poster path={art(r)} title={r.title} width={96} square={music(card)} />
                  </PosterEye>
                  <span className={styles.rank}>{recent(card) ? '' : i + 1}</span>
                  <strong className={styles.ellipsis} title={r.title}>
                    {r.title}
                  </strong>
                  <span className={`muted ${styles.ellipsis}`}>
                    {r.year ? `${r.year} · ` : ''}
                    {detail(card, r)}
                  </span>
                </MediaButton>
              </li>
            ))}
          </ol>
        )
      }
      table={() => (
        <table className={table.table}>
          <thead>
            <tr>
              <th className={table.num}>#</th>
              <th>Title</th>
              <th className={table.num}>Year</th>
              {recent(card) ? (
                <>
                  <th>User</th>
                  <th>When</th>
                </>
              ) : (
                <>
                  <th className={table.num}>Plays</th>
                  <th className={table.num}>{popular(card) ? 'Users' : 'Watch time'}</th>
                </>
              )}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={`${r.rating_key}-${i}`}>
                <td className={table.num}>{i + 1}</td>
                <td>
                  <MediaButton {...media(r)}>
                    <strong>{r.title}</strong>
                    <MediaEye />
                  </MediaButton>
                </td>
                <td className={table.num}>{r.year || ''}</td>
                {recent(card) ? (
                  <>
                    <td>{r.friendly_name}</td>
                    <td>{formatAgo(r.last_play ?? 0)}</td>
                  </>
                ) : (
                  <>
                    <td className={table.num}>{formatCount(r.total_plays)}</td>
                    <td className={table.num}>
                      {popular(card) ? formatCount(r.users_watched ?? 0) : formatDuration(r.total_duration ?? 0)}
                    </td>
                  </>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    />
  )
}
