import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { usePlexSummary, useTautulliOn } from '../../api/plexStats'
import { useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Kbd } from '../../components/ui/Kbd'
import { Notice } from '../../components/ui/Notice'
import { Segmented } from '../../components/ui/Segmented'
import tabStyles from '../../components/ui/Tabs.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatDate } from '../../lib/format'
import { NotRunning } from '../apps/NotRunning'
import { notRunning, useAppStates } from '../apps/useAppStates'
import { ActivityPanel } from './ActivityPanel'
import { HistoryTab } from './HistoryTab'
import { MediaTab } from './MediaTab'
import type { Metric } from './metric'
import { RangePicker } from './RangePicker'
import { rangeOf, type StatsSearch, type StatsTab } from './search'
import { SummaryView } from './SummaryView'
import { UsersTab, UserView } from './UsersTab'
import styles from './StatsPage.module.css'

const tabs: { id: StatsTab; label: string; keys: string }[] = [
  { id: 'overview', label: 'Overview', keys: 'o' },
  { id: 'users', label: 'Users', keys: 'u' },
  { id: 'media', label: 'Media', keys: 'm' },
  { id: 'history', label: 'History', keys: 'h' },
]

const metrics: { value: Metric; label: string }[] = [
  { value: 'plays', label: 'Plays' },
  { value: 'time', label: 'Watch time' },
]

/**
 * Plex statistics from Tautulli: what's playing now, and for a range the
 * plays and watch time overall, per user and per title, and the history.
 */
export function StatsPage() {
  const search = useSearch({ from: '/stats' })
  const navigate = useNavigate({ from: '/stats' })
  const on = useTautulliOn()
  const loaded = !!useStack().data
  const range = rangeOf(search)
  const tab = search.tab ?? 'overview'
  const metric: Metric = search.metric ?? 'plays'
  const tautulli = notRunning(useAppStates(['tautulli']))
  const summary = usePlexSummary(range, '', tautulli.length === 0)

  const go = (s: Partial<StatsSearch>) => navigate({ search: (old) => ({ ...old, ...s }) })
  const showTab = (id: StatsTab) => go({ tab: id === 'overview' ? undefined : id, user: undefined })
  const showUser = (id: number) => go({ tab: 'users', user: String(id) })
  const setMetric = (m: Metric) => go({ metric: m === 'time' ? 'time' : undefined })

  useHotkeys([
    ...tabs.map((t) => ({ keys: t.keys, label: `${t.label} tab`, group: 'Statistics', run: () => showTab(t.id) })),
    {
      keys: 't',
      label: 'Switch between plays and watch time',
      group: 'Statistics',
      run: () => setMetric(metric === 'plays' ? 'time' : 'plays'),
    },
  ])

  if (loaded && !on)
    return (
      <>
        <PageHeader title="Statistics" />
        <p className="muted">
          Statistics come from Tautulli, which is turned off. Turn it on in{' '}
          <Link to="/settings" search={{ step: 'services' }}>
            Settings → Services
          </Link>
          , then set it up in the Plex step.
        </p>
      </>
    )

  if (tautulli.length)
    return (
      <>
        <PageHeader eyebrow="Plex · from Tautulli" title="Statistics" />
        <NotRunning apps={tautulli} />
      </>
    )

  const since = summary.data?.since
  return (
    <>
      <PageHeader
        eyebrow={
          since
            ? `Plex · from Tautulli · collecting since ${formatDate(new Date(since * 1000).toISOString())}`
            : 'Plex · from Tautulli'
        }
        title="Statistics"
        wideActions
        actions={
          <div className={styles.controls}>
            <RangePicker
              search={search}
              onChange={(r) => go({ days: undefined, start: undefined, end: undefined, ...r })}
            />
            <div className={styles.metric}>
              <Segmented
                className={styles.metricSwitch}
                label="Measure"
                value={metric}
                options={metrics}
                onChange={setMetric}
              />
              <Kbd keys="t" />
            </div>
          </div>
        }
      />

      <div role="tablist" aria-label="Statistics sections" className={tabStyles.tabs}>
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            className={tab === t.id ? `${tabStyles.tab} ${tabStyles.active}` : tabStyles.tab}
            onClick={() => showTab(t.id)}
          >
            {t.label} <Kbd keys={t.keys} />
          </button>
        ))}
      </div>

      <div className={styles.body} role="tabpanel" aria-busy={summary.isFetching}>
        {tab === 'media' ? (
          <MediaTab range={range} />
        ) : tab === 'history' ? (
          <HistoryTab range={range} />
        ) : tab === 'users' && search.user ? (
          <UserView id={search.user} range={range} metric={metric} onBack={() => go({ user: undefined })} />
        ) : summary.error ? (
          <Notice tone="err">
            <p>{summary.error.message}</p>
          </Notice>
        ) : !summary.data ? (
          <p className="muted">Reading Tautulli's history…</p>
        ) : tab === 'users' ? (
          <UsersTab summary={summary.data} onUser={showUser} />
        ) : (
          <>
            <ActivityPanel />
            <SummaryView summary={summary.data} metric={metric} onUser={showUser} />
          </>
        )}
      </div>
    </>
  )
}
