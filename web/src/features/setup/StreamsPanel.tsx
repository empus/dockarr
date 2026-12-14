import { useLiveStreams } from '../../api/livetv'
import { Badge } from '../../components/ui/Badge'
import { buttonClass } from '../../components/ui/Button'
import { CopyText } from '../../components/ui/CopyText'
import { Icon } from '../../components/ui/Icon'
import { Led } from '../../components/ui/Led'
import { ListPanel, listStyles } from '../../components/ui/ListPanel'
import { Notice } from '../../components/ui/Notice'
import styles from './StreamsPanel.module.css'

const password = <span className={styles.placeholder}>your streaming password</span>

/** MediaMTX's streams, which are live, and what to enter in OBS to send one. */
export function StreamsPanel() {
  const { data, error, isLoading } = useLiveStreams()
  if (error) {
    return (
      <Notice tone="err">
        <p>{error.message}</p>
      </Notice>
    )
  }
  if (isLoading || !data) return <p className="muted">Loading…</p>
  const first = data.streams[0]
  const host = data.rtsp?.replace('rtsp://', '')

  return (
    <ListPanel title="Live streams in MediaMTX">
      {!data.rtmp ? (
        <p className="muted">Deploy and connect finds this server's address; then what to enter in OBS shows here.</p>
      ) : (
        <>
          <ul className={listStyles.list}>
            {data.streams.map((s) => (
              <li key={s.path} className={listStyles.item}>
                <Led tone={s.live ? 'ok' : 'off'} label={s.live ? 'live' : 'not live'} />
                <span className={listStyles.name}>{s.name}</span>
                {data.channels && <Badge>channel {s.channel}</Badge>}
                <span className="muted">{s.live ? 'live now' : 'not live'}</span>
                {data.player && (
                  <a
                    className={buttonClass('ghost', 'sm')}
                    href={`${data.player}/${s.path}`}
                    target="_blank"
                    rel="noreferrer"
                  >
                    Watch <Icon name="external" size={14} />
                  </a>
                )}
              </li>
            ))}
          </ul>
          {first && (
            <div className={styles.obs}>
              <h4 className={styles.heading}>In OBS: Settings → Stream</h4>
              <p className="muted">
                Service <strong>Custom…</strong>, then paste these. For another stream, use its name in the key instead
                of {first.path}.
              </p>
              <CopyText label="Server" text={data.rtmp} />
              <CopyText
                label="Stream key"
                text={`${first.path}?user=${data.user}&pass=`}
                shown={
                  <>
                    {first.path}?user={data.user}&pass={password}
                  </>
                }
              />
              <p className="muted">
                Type your streaming password after <code>pass=</code>. In Settings → Output, set the keyframe interval
                to 2 seconds so Plex starts the channel quickly.
              </p>
              <h4 className={styles.heading}>Cameras and encoders (RTSP)</h4>
              <CopyText
                label="Publish to"
                text={`rtsp://${data.user}:PASSWORD@${host}/${first.path}`}
                shown={
                  <>
                    rtsp://{data.user}:{password}@{host}/{first.path}
                  </>
                }
              />
              <p className="muted">Replace PASSWORD with your streaming password.</p>
            </div>
          )}
        </>
      )}
      {!data.channels && <p className="muted">Turn on Dispatcharr too, so each stream becomes a channel in Plex.</p>}
    </ListPanel>
  )
}
