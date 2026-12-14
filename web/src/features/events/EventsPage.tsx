import { useEffect, useState } from 'react'
import { useEventStatus, useEvents, useSeeEvents, type EventList as View } from '../../api/events'
import { useRole } from '../../api/useRole'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { Select } from '../../components/ui/Field'
import { Segmented } from '../../components/ui/Segmented'
import { EventList } from './EventList'
import styles from './EventsPage.module.css'

const intro: Record<View, string> = {
  open: "What's wrong now: apps that keep restarting or fail their health check, what dockarr couldn't fix, and the problems and warnings Sonarr, Radarr, Prowlarr and SABnzbd report. Each closes by itself once it's over.",
  all: 'Everything the apps and dockarr reported in the last 90 days, open or over, with what dockarr repaired by itself and the new versions it found.',
  actions: 'What people changed in dockarr, and whether it worked, in the last 90 days.',
}

const empty: Record<View, string> = {
  open: 'Nothing needs a look.',
  all: 'Nothing has been reported yet.',
  actions: 'Nobody has changed anything yet.',
}

/** The event log: open problems, everything reported, and (for admins) who
 *  changed what. Opening it marks the events seen, which clears the bell. */
export function EventsPage() {
  const { canAdmin } = useRole()
  const [view, setView] = useState<View>('open')
  const [app, setApp] = useState('')
  const events = useEvents(view, app)
  const status = useEventStatus().data
  const see = useSeeEvents()
  const lastId = status?.lastId ?? 0
  const unread = status?.unread ?? 0
  const { mutate } = see
  useEffect(() => {
    if (lastId && unread) mutate(lastId)
  }, [lastId, unread, mutate])

  const list = events.data?.pages.flat() ?? []
  const apps = [...new Set([...list.map((e) => e.app), app].filter(Boolean))].sort()
  const views: { value: View; label: string }[] = [
    {
      value: 'open',
      label: `Open${status?.open.length ? ` · ${status.open.reduce((n, o) => n + o.problems + o.warnings, 0)}` : ''}`,
    },
    { value: 'all', label: 'All' },
    ...(canAdmin ? [{ value: 'actions' as const, label: 'Changes' }] : []),
  ]

  return (
    <>
      <PageHeader eyebrow="dockarr" title="Events" />
      <p className="muted">{intro[view]}</p>
      <div className={styles.toolbar}>
        <Segmented label="Events" value={view} options={views} onChange={setView} />
        <div className={styles.app}>
          <Select
            label="App"
            value={app}
            onChange={setApp}
            options={[{ value: '', label: 'Every app' }, ...apps.map((a) => ({ value: a, label: a }))]}
          />
        </div>
      </div>
      <Panel index={1} title={app || 'Every app'}>
        {events.error ? (
          <Notice tone="err">
            <p>{events.error.message}</p>
          </Notice>
        ) : events.isLoading ? (
          <p className="muted">Loading…</p>
        ) : list.length === 0 ? (
          <p className="muted">{empty[view]}</p>
        ) : (
          <EventList events={list} onApp={(a) => setApp(a)} />
        )}
        {events.hasNextPage && (
          <div className={styles.more}>
            <Button
              size="sm"
              variant="ghost"
              disabled={events.isFetchingNextPage}
              onClick={() => events.fetchNextPage()}
            >
              {events.isFetchingNextPage ? 'Loading…' : 'Load older'}
            </Button>
          </div>
        )}
      </Panel>
    </>
  )
}
