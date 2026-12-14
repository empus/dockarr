import { useState } from 'react'
import { useMonitored, type Arr, type Watched } from '../../api/downloads'
import { Badge } from '../../components/ui/Badge'
import { Input } from '../../components/ui/Field'
import { ShowMore } from '../../components/ui/ShowMore'
import { formatBytes, formatDate } from '../../lib/format'
import { MediaTitle } from '../downloads/MediaTitle'
import { Thumb } from '../downloads/Thumb'
import styles from './AddPage.module.css'

const step = 60

/** What Sonarr or Radarr is monitoring, by title, with a filter. */
export function MonitoredList({ app }: { app: Arr }) {
  const { data, error } = useMonitored(app)
  const [filter, setFilter] = useState('')
  const [shown, setShown] = useState(step)
  const what = app === 'radarr' ? 'films' : 'shows'
  const q = filter.trim().toLowerCase()
  const list = (data ?? []).filter((w) => !q || w.title.toLowerCase().includes(q))
  return (
    <section className={styles.monitored} aria-labelledby="monitored">
      <div className={styles.monitoredHead}>
        <h2 id="monitored" className={styles.heading}>
          Monitored {what} {data && <span className="muted">{data.length}</span>}
        </h2>
        <Input
          type="search"
          aria-label={`Filter monitored ${what}`}
          placeholder={`Filter ${what}`}
          value={filter}
          onChange={(e) => {
            setFilter(e.target.value)
            setShown(step)
          }}
          className={styles.filter}
        />
      </div>
      {error && (
        <p role="alert" className="error">
          {error.message}
        </p>
      )}
      {data && list.length === 0 && (
        <p className="muted">{q ? `No monitored ${what} match “${filter.trim()}”.` : `Nothing monitored yet.`}</p>
      )}
      <ul className={styles.rows}>
        {list.slice(0, shown).map((w) => (
          <Row key={w.id} w={w} />
        ))}
      </ul>
      <ShowMore shown={Math.min(shown, list.length)} total={list.length} onMore={() => setShown((n) => n + step)} />
    </section>
  )
}

function Row({ w }: { w: Watched }) {
  const show = w.app === 'sonarr'
  const facts = [w.year, w.network, w.size ? formatBytes(w.size) : '']
  const next = show && w.next ? `Next ${formatDate(w.next)}` : ''
  return (
    <li className={styles.row}>
      <Thumb app={w.app} id={w.id} size="md" />
      <div className={styles.body}>
        <MediaTitle app={w.app} itemId={w.id} title={w.title} className={styles.title} />
        <span className={`muted ${styles.facts}`}>{facts.filter(Boolean).join(' · ')}</span>
        <span className={styles.state}>
          {show ? (
            <Badge tone={w.total > 0 && w.have >= w.total ? 'ok' : 'default'}>
              {w.total ? `${w.have} of ${w.total} episodes` : 'Waiting for new episodes'}
            </Badge>
          ) : w.have ? (
            <Badge tone="ok">Downloaded</Badge>
          ) : (
            <Badge tone={w.status === 'released' ? 'warn' : 'default'}>
              {w.status === 'released' ? 'Missing' : w.status === 'inCinemas' ? 'In cinemas' : 'Announced'}
            </Badge>
          )}
          {next && <span className="muted">{next}</span>}
        </span>
      </div>
    </li>
  )
}
