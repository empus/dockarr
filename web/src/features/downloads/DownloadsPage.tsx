import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { isActive, useDownloadApps, useDownloads, type Download } from '../../api/downloads'
import { Notice } from '../../components/ui/Notice'
import { NotRunning } from '../apps/NotRunning'
import { notRunning, useAppStates } from '../apps/useAppStates'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import fields from '../../components/ui/Field.module.css'
import { Kbd } from '../../components/ui/Kbd'
import { Segmented } from '../../components/ui/Segmented'
import { Switch } from '../../components/ui/Switch'
import tabStyles from '../../components/ui/Tabs.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatRate } from '../../lib/format'
import { downloadsViewPref, postersPref } from '../../lib/prefs'
import { ActiveList } from './ActiveList'
import { needsLook } from './labels'
import { RecentTab } from './RecentTab'
import type { DownloadsSearch, DownloadsTab, Protocol, View } from './search'
import { SeedingTab } from './SeedingTab'
import { WantedTab } from './WantedTab'
import styles from './DownloadsPage.module.css'

const protocols: { value: Protocol; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'torrent', label: 'Torrents' },
  { value: 'usenet', label: 'Usenet' },
]

/**
 * What qBittorrent and SABnzbd are downloading, live, labelled with what
 * Sonarr and Radarr say each download is; what's seeding; what the apps
 * still want; and what they've imported lately.
 */
export function DownloadsPage() {
  const search = useSearch({ from: '/downloads' })
  const navigate = useNavigate({ from: '/downloads' })
  const apps = useDownloadApps()
  // Apps that are on but not running get one explanation, not their errors.
  const down = notRunning(useAppStates(['qbittorrent', 'sabnzbd', 'sonarr', 'radarr']))
  const up = (id: string) => !down.some((a) => a.id === id)
  const clientsOn = (apps.qbit && up('qbittorrent')) || (apps.sab && up('sabnzbd'))
  const arrs = apps.arrs.filter(up)
  const snap = useDownloads(clientsOn)
  const sabPaused = snap?.clients.find((c) => c.id === 'sabnzbd' && c.paused)
  const tab: DownloadsTab = search.tab ?? 'active'
  const only: Protocol = search.only ?? 'all'
  const go = (s: Partial<DownloadsSearch>) => navigate({ search: (old) => ({ ...old, ...s }) })
  const [layout, setLayout] = downloadsViewPref.use()
  const [posters, setPosters] = postersPref.use()
  const view: View = { cards: layout === 'cards', posters: posters === 'on' }
  const [text, setText] = useState('')
  const find = useRef<HTMLInputElement>(null)
  const words = text.trim().toLowerCase()
  const matches = (d: Download) =>
    !words || [d.name, d.media?.title, d.media?.detail].some((s) => s?.toLowerCase().includes(words))

  const items = snap?.items ?? []
  const inProgress = items
    .filter(isActive)
    .filter((d) => only === 'all' || (only === 'torrent') === (d.client === 'qbittorrent'))
    .filter(matches)
  const attention = inProgress.filter(needsLook)
  const active = search.show === 'attention' ? attention : inProgress
  const seeding = items.filter((d) => !isActive(d))
  const seedingShown = seeding.filter(matches)
  const reset = [search.tab, only, search.show, words].join('|')
  const vpn = Object.fromEntries((snap?.clients ?? []).map((c) => [c.id, c.vpn]))
  const rateDown = (snap?.clients ?? []).reduce((n, c) => n + c.down, 0)
  const rateUp = (snap?.clients ?? []).reduce((n, c) => n + c.up, 0)

  const tabs: { id: DownloadsTab; label: string; keys: string; count?: number; show: boolean }[] = [
    { id: 'active', label: 'Active', keys: 'a', count: snap && items.filter(isActive).length, show: clientsOn },
    { id: 'seeding', label: 'Seeding', keys: 's', count: snap && seeding.length, show: apps.qbit && up('qbittorrent') },
    { id: 'wanted', label: 'Wanted', keys: 'w', show: arrs.length > 0 },
    // Recent reads every app that's on, so it waits for all of them.
    { id: 'recent', label: 'Recent', keys: 'r', show: arrs.length > 0 && arrs.length === apps.arrs.length },
  ]
  const shown = tabs.filter((t) => t.show)
  const showTab = (id: DownloadsTab) => go({ tab: id === 'active' ? undefined : id })
  const filtered = tab === 'active' || tab === 'seeding'
  useHotkeys([
    ...shown.map((t) => ({ keys: t.keys, label: `${t.label} tab`, group: 'Downloads', run: () => showTab(t.id) })),
    { keys: 'v', label: 'List or cards', group: 'Downloads', run: () => setLayout(view.cards ? 'list' : 'cards') },
    ...(filtered
      ? [
          {
            keys: '/',
            label: 'Find a download',
            group: 'Downloads',
            run: (e: KeyboardEvent) => {
              e.preventDefault()
              find.current?.focus()
            },
          },
        ]
      : []),
  ])

  if (apps.loaded && !clientsOn && apps.arrs.length === 0)
    return (
      <>
        <PageHeader title="Downloads" />
        <p className="muted">
          Downloads come from qBittorrent and SABnzbd, and from Sonarr and Radarr, which are all turned off. Turn them
          on in{' '}
          <Link to="/settings" search={{ step: 'services' }}>
            Settings → Services
          </Link>
          .
        </p>
      </>
    )

  if (apps.loaded && shown.length === 0)
    return (
      <>
        <PageHeader title="Downloads" />
        <NotRunning apps={down} />
      </>
    )

  const current = shown.find((t) => t.id === tab) ?? shown[0]
  const wantedApp = search.app && arrs.includes(search.app) ? search.app : arrs[0]
  return (
    <>
      <PageHeader
        eyebrow={
          [
            apps.qbit && 'qBittorrent',
            apps.sab && 'SABnzbd',
            ...apps.arrs.map((a) => (a === 'sonarr' ? 'Sonarr' : 'Radarr')),
          ]
            .filter(Boolean)
            .join(' · ') || 'Downloads'
        }
        title="Downloads"
        actions={
          clientsOn && (
            <p className={styles.speed} aria-live="off">
              <span>↓ {formatRate(rateDown)}</span>
              <span>↑ {formatRate(rateUp)}</span>
            </p>
          )
        }
      />

      <NotRunning apps={down} />
      {(snap?.clients ?? [])
        .filter((c) => c.error && up(c.id))
        .map((c) => (
          <Notice key={c.id} tone="err">
            <p>
              {c.name}: {c.error}
            </p>
          </Notice>
        ))}
      {(snap?.errors ?? [])
        .filter((e) => !down.some((a) => e.startsWith(a.name + ': ')))
        .map((e) => (
          <Notice key={e} tone="err">
            <p>{e}</p>
          </Notice>
        ))}
      {sabPaused && (
        <Notice tone="warn">
          <p>{sabPaused.pauseReason ?? "SABnzbd's whole queue is paused. Resume it in SABnzbd."}</p>
        </Notice>
      )}

      <div role="tablist" aria-label="Downloads sections" className={tabStyles.tabs}>
        {shown.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={current?.id === t.id}
            className={current?.id === t.id ? `${tabStyles.tab} ${tabStyles.active}` : tabStyles.tab}
            onClick={() => showTab(t.id)}
          >
            {t.label}
            {t.count !== undefined && <span className="muted">{t.count}</span>} <Kbd keys={t.keys} />
          </button>
        ))}
      </div>

      <div className={styles.toolbar}>
        {current?.id === 'active' && apps.qbit && apps.sab && (
          <Segmented
            label="Download type"
            value={only}
            options={protocols}
            onChange={(p) => go({ only: p === 'all' ? undefined : p })}
          />
        )}
        {current?.id === 'active' && (attention.length > 0 || search.show) && (
          <Button
            size="sm"
            variant={search.show ? 'primary' : 'default'}
            aria-pressed={!!search.show}
            onClick={() => go({ show: search.show ? undefined : 'attention' })}
          >
            Needs a look · {attention.length}
          </Button>
        )}
        {(current?.id === 'active' || current?.id === 'seeding') && (
          <label className={styles.find}>
            <span className="sr-only">Find a download</span>
            <input
              ref={find}
              className={fields.input}
              type="search"
              value={text}
              placeholder="Find…"
              maxLength={100}
              onChange={(e) => setText(e.target.value)}
            />
            <Kbd keys="/" />
          </label>
        )}
        <div className={styles.view}>
          <Switch
            label="Posters"
            checked={view.posters}
            onChange={(e) => setPosters(e.target.checked ? 'on' : 'off')}
          />
          <Segmented
            label="View"
            value={layout}
            onChange={setLayout}
            options={[
              { value: 'list', label: 'List' },
              { value: 'cards', label: 'Cards' },
            ]}
          />
          <Kbd keys="v" />
        </div>
      </div>

      <div className={styles.body} role="tabpanel">
        {current?.id === 'wanted' && wantedApp ? (
          <WantedTab
            arrs={arrs}
            app={wantedApp}
            kind={search.kind ?? 'missing'}
            onChange={(v) => go(v.app ? { app: v.app } : { kind: v.kind === 'cutoff' ? 'cutoff' : undefined })}
            view={view}
          />
        ) : current?.id === 'recent' ? (
          <RecentTab view={view} />
        ) : !snap ? (
          <p className="muted">Reading the download clients…</p>
        ) : current?.id === 'seeding' ? (
          <SeedingTab items={seedingShown} view={view} reset={reset} />
        ) : (
          <ActiveList
            items={active}
            vpn={vpn}
            empty={words || search.show ? 'Nothing here matches.' : emptyText(items, only)}
            view={view}
            reset={reset}
          />
        )}
      </div>
    </>
  )
}

function emptyText(items: Download[], only: Protocol) {
  if (only !== 'all' && items.some(isActive))
    return `No ${only === 'torrent' ? 'torrents' : 'Usenet downloads'} in progress.`
  return 'Nothing is downloading.'
}
