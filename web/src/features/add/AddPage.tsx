import { Link } from '@tanstack/react-router'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  useAddTitle,
  useDownloadApps,
  useLookup,
  useProfiles,
  type Arr,
  type Found,
  type Monitor,
} from '../../api/downloads'
import { useRole } from '../../api/useRole'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Field, Input, Select } from '../../components/ui/Field'
import { Kbd } from '../../components/ui/Kbd'
import { Segmented } from '../../components/ui/Segmented'
import { useHotkeys } from '../../lib/hotkeys'
import { MediaTitle } from '../downloads/MediaTitle'
import { MonitoredList } from './MonitoredList'
import styles from './AddPage.module.css'

const kinds: { value: Arr; label: string }[] = [
  { value: 'sonarr', label: 'TV' },
  { value: 'radarr', label: 'Films' },
]

const monitors: { value: Monitor; label: string }[] = [
  { value: 'all', label: 'All episodes' },
  { value: 'future', label: 'New episodes only' },
  { value: 'firstSeason', label: 'First season' },
  { value: 'latestSeason', label: 'Latest season' },
]

/** Find a show or film and add it to Sonarr or Radarr, which search the indexers for it straight away;
 *  below, what they already monitor. */
export function AddPage() {
  const apps = useDownloadApps()
  const { canOperate } = useRole()
  const [chosen, setApp] = useState<Arr>()
  const app = chosen && apps.arrs.includes(chosen) ? chosen : apps.arrs[0]
  const [text, setText] = useState('')
  const [term, setTerm] = useState('')
  const [monitor, setMonitor] = useState<Monitor>('all')
  const [profile, setProfile] = useState<number>()
  const input = useRef<HTMLInputElement>(null)
  const found = useLookup(app ?? 'sonarr', app ? term : '')
  const options = useProfiles(app ?? 'sonarr', !!app)
  const pick = profile && options.data?.profiles.some((p) => p.id === profile) ? profile : options.data?.default
  useEffect(() => input.current?.focus(), [])
  useHotkeys([
    { keys: '/', label: 'Find a title', group: 'Add', run: () => input.current?.focus() },
    ...(apps.arrs.length > 1
      ? [
          { keys: 't', label: 'TV', group: 'Add', run: () => switchTo('sonarr') },
          { keys: 'f', label: 'Films', group: 'Add', run: () => switchTo('radarr') },
        ]
      : []),
  ])

  function switchTo(a: Arr) {
    setApp(a)
    setProfile(undefined)
  }

  if (apps.loaded && !app)
    return (
      <>
        <PageHeader title="Add" />
        <p className="muted">
          Adding shows and films needs Sonarr or Radarr. Turn them on in{' '}
          <Link to="/settings" search={{ step: 'services' }}>
            Settings → Services
          </Link>
          .
        </p>
      </>
    )

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setTerm(text.trim())
  }
  const what = app === 'radarr' ? 'film' : 'show'
  return (
    <>
      <PageHeader eyebrow={app === 'radarr' ? 'Radarr · TMDB' : 'Sonarr · TheTVDB'} title="Add" />
      <form className={styles.controls} onSubmit={submit} role="search">
        {apps.arrs.length > 1 && app && (
          <Segmented label="Kind (t, f)" value={app} options={kinds} onChange={switchTo} />
        )}
        <Field
          label={
            <>
              Find a {what} <Kbd keys="/" />
            </>
          }
        >
          <Input
            ref={input}
            type="search"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={app === 'radarr' ? 'Title, or tmdb:ID or imdb:ID' : 'Title, or tvdb:ID'}
            maxLength={200}
          />
        </Field>
        <Button variant="primary" type="submit" disabled={!text.trim()}>
          Search <Kbd keys="Enter" onAccent />
        </Button>
        {options.data && pick !== undefined && (
          <Field label="Quality">
            <Select
              label="Quality profile"
              value={String(pick)}
              options={options.data.profiles.map((p) => ({ value: String(p.id), label: p.name }))}
              onChange={(v) => setProfile(Number(v))}
            />
          </Field>
        )}
        {app === 'sonarr' && (
          <Field label="Get">
            <Select
              label="Episodes to get"
              value={monitor}
              options={monitors}
              onChange={(v) => setMonitor(v as Monitor)}
            />
          </Field>
        )}
      </form>
      {(found.error || options.error) && (
        <p role="alert" className="error">
          {(found.error ?? options.error)?.message}
        </p>
      )}
      {found.isFetching && <p className="muted">Searching…</p>}
      {found.data && !found.isFetching && found.data.length === 0 && <p className="muted">Nothing matches “{term}”.</p>}
      {found.data && found.data.length > 0 && (
        <ul className={styles.list} aria-busy={found.isFetching}>
          {found.data.map((f) => (
            <Result key={f.remoteId} f={f} profile={pick} monitor={monitor} canAdd={canOperate} />
          ))}
        </ul>
      )}
      {app && <MonitoredList app={app} />}
    </>
  )
}

function Result({ f, profile, monitor, canAdd }: { f: Found; profile?: number; monitor: Monitor; canAdd: boolean }) {
  const add = useAddTitle()
  const id = f.id || add.data?.id
  const facts = [f.year, f.network, f.seasons ? `${f.seasons} season${f.seasons > 1 ? 's' : ''}` : '', f.status]
  return (
    <li className={styles.item}>
      {f.poster ? (
        <img className={styles.poster} src={f.poster} alt="" loading="lazy" />
      ) : (
        <span className={styles.poster} aria-hidden="true" />
      )}
      <div className={styles.body}>
        {id ? (
          <MediaTitle app={f.app} itemId={id} title={f.title} strong className={styles.title} />
        ) : (
          <strong className={styles.title}>{f.title}</strong>
        )}
        <span className={`muted ${styles.facts}`}>{facts.filter(Boolean).join(' · ')}</span>
        {f.overview && <p className={styles.overview}>{f.overview}</p>}
        <div className={styles.actions}>
          {f.id ? (
            <Badge tone="ok">In your library</Badge>
          ) : add.isSuccess ? (
            <Badge tone="ok">Added · searching</Badge>
          ) : (
            canAdd && (
              <Button
                size="sm"
                disabled={!profile || add.isPending}
                onClick={() => profile && add.mutate({ app: f.app, remoteId: f.remoteId, profile, monitor })}
              >
                {add.isPending ? 'Adding…' : `Add to ${f.app === 'radarr' ? 'Radarr' : 'Sonarr'}`}
              </Button>
            )
          )}
          {add.error && (
            <span role="alert" className="error">
              {add.error.message}
            </span>
          )}
        </div>
      </div>
    </li>
  )
}
