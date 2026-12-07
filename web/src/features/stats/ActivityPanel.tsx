import { Link } from '@tanstack/react-router'
import { plexImage, usePlexActivity, type Session } from '../../api/plexStats'
import { Badge } from '../../components/ui/Badge'
import { Icon } from '../../components/ui/Icon'
import { Panel } from '../../components/ui/Panel'
import { Progress } from '../../components/ui/Progress'
import { formatDuration } from '../../lib/format'
import { MediaButton, MediaEye, PosterEye } from '../media/MediaButton'
import { Avatar, Poster } from './Poster'
import styles from './StatsPage.module.css'

const decisions: Record<string, string> = {
  'direct play': 'Direct play',
  copy: 'Direct stream',
  transcode: 'Transcode',
}

const mbps = (kbps: number) => `${(kbps / 1000).toFixed(1)} Mbit/s`

/** What a session is playing: a show's episode, or a movie or track. */
function heading(s: Session) {
  if (s.media_type === 'episode')
    return { title: s.grandparent_title, sub: `S${s.parent_media_index}·E${s.media_index} · ${s.title}` }
  if (s.media_type === 'track') return { title: s.title, sub: s.grandparent_title }
  return { title: s.title, sub: s.year ? String(s.year) : '' }
}

/** The streams Plex is playing now, refreshed every ten seconds. index
 *  makes the panel focusable by its number. */
export function ActivityPanel({ index, link = false }: { index?: number; link?: boolean }) {
  const { data, error } = usePlexActivity(true)
  const n = data?.stream_count ?? 0
  const title = (
    <>
      Playing now{data ? ` · ${n}` : ''}
      {link && (
        <>
          {' · '}
          <Link to="/stats">Statistics</Link>
        </>
      )}
    </>
  )
  return (
    <Panel index={index} title={title}>
      {error ? (
        <p className="muted">{error.message}</p>
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : n === 0 ? (
        <p className="muted">Nothing is playing on Plex.</p>
      ) : (
        <>
          <p className={styles.activitySummary}>
            {[
              data.stream_count_direct_play && `${data.stream_count_direct_play} direct play`,
              data.stream_count_direct_stream && `${data.stream_count_direct_stream} direct stream`,
              data.stream_count_transcode && `${data.stream_count_transcode} transcoding`,
            ]
              .filter(Boolean)
              .join(' · ')}{' '}
            · {mbps(data.total_bandwidth)} ({mbps(data.lan_bandwidth)} on your network, {mbps(data.wan_bandwidth)}{' '}
            remote)
          </p>
          <ul className={styles.sessions}>
            {data.sessions.map((s) => {
              const h = heading(s)
              const left = Math.max(0, (s.duration - s.view_offset) / 1000)
              const art = s.media_type === 'episode' ? s.grandparent_thumb : s.thumb
              const poster = <Poster path={art} title={h.title} width={52} square={s.media_type === 'track'} />
              // Live TV isn't a library item, so it has no details.
              const item = s.rating_key && !s.live ? { plex: String(s.rating_key) } : undefined
              const preview = { title: h.title, subtitle: h.sub, poster: art ? plexImage(art, 112, 168) : undefined }
              return (
                <li key={s.session_key} className={styles.session}>
                  {item ? (
                    <MediaButton item={item} preview={preview} decorative>
                      <PosterEye>{poster}</PosterEye>
                    </MediaButton>
                  ) : (
                    poster
                  )}
                  <div className={styles.sessionBody}>
                    {item ? (
                      <MediaButton item={item} preview={preview}>
                        <strong className={styles.ellipsis}>{h.title}</strong>
                        <MediaEye />
                      </MediaButton>
                    ) : (
                      <strong className={styles.ellipsis}>{h.title}</strong>
                    )}
                    <span className={`muted ${styles.ellipsis}`}>{h.sub}</span>
                    <span className={styles.sessionMeta}>
                      <Avatar src={s.user_thumb} name={s.friendly_name} size={18} />
                      {s.friendly_name} · {s.player || s.platform}
                    </span>
                    <span className={styles.sessionMeta}>
                      <Badge tone={s.transcode_decision === 'transcode' ? 'warn' : 'default'}>
                        {decisions[s.transcode_decision] ?? s.transcode_decision}
                      </Badge>
                      {s.stream_video_full_resolution && <Badge>{s.stream_video_full_resolution}</Badge>}
                      {s.location === 'wan' && <Badge tone="info">Remote</Badge>}
                    </span>
                    <Progress value={s.progress_percent} label="Progress" />
                    <span className={styles.sessionMeta}>
                      <Icon name={s.state === 'paused' ? 'pause' : 'play'} size={12} label={s.state} />
                      {s.progress_percent}% · {formatDuration(left)} left
                    </span>
                  </div>
                </li>
              )
            })}
          </ul>
        </>
      )}
    </Panel>
  )
}
