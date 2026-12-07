import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { isActive, useDownloadApps, useDownloads, type Download } from '../../api/downloads'
import { PageHeader } from '../../components/layout/PageHeader'
import { Kbd } from '../../components/ui/Kbd'
import { Segmented } from '../../components/ui/Segmented'
import tabStyles from '../../components/ui/Tabs.module.css'
import { useHotkeys } from '../../lib/hotkeys'
import { formatRate } from '../../lib/format'
import { ActiveList } from './ActiveList'
import { RecentTab } from './RecentTab'
import type { DownloadsSearch, DownloadsTab, Protocol } from './search'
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
  const clientsOn = apps.qbit || apps.sab
  const snap = useDownloads(clientsOn)
  const tab: DownloadsTab = search.tab ?? 'active'
  const only: Protocol = search.only ?? 'all'
  const go = (s: Partial<DownloadsSearch>) => navigate({ search: (old) => ({ ...old, ...s }) })

  const items = snap?.items ?? []
  const active = items
    .filter(isActive)
    .filter((d) => only === 'all' || (only === 'torrent') === (d.client === 'qbittorrent'))
  const seeding = items.filter((d) => !isActive(d))
  const vpn = Object.fromEntries((snap?.clients ?? []).map((c) => [c.id, c.vpn]))
  const down = (snap?.clients ?? []).reduce((n, c) => n + c.down, 0)
  const up = (snap?.clients ?? []).reduce((n, c) => n + c.up, 0)

  const tabs: { id: DownloadsTab; label: string; keys: string; count?: number; show: boolean }[] = [
    { id: 'active', label: 'Active', keys: 'a', count: snap && items.filter(isActive).length, show: clientsOn },
    { id: 'seeding', label: 'Seeding', keys: 's', count: snap && seeding.length, show: apps.qbit },
    { id: 'wanted', label: 'Wanted', keys: 'w', show: apps.arrs.length > 0 },
    { id: 'recent', label: 'Recent', keys: 'r', show: apps.arrs.length > 0 },
  ]
  const shown = tabs.filter((t) => t.show)
  const showTab = (id: DownloadsTab) => go({ tab: id === 'active' ? undefined : id })
  useHotkeys(
    shown.map((t) => ({ keys: t.keys, label: `${t.label} tab`, group: 'Downloads', run: () => showTab(t.id) })),
  )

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

  const current = shown.find((t) => t.id === tab) ?? shown[0]
  const wantedApp = search.app && apps.arrs.includes(search.app) ? search.app : apps.arrs[0]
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
              <span>↓ {formatRate(down)}</span>
              <span>↑ {formatRate(up)}</span>
            </p>
          )
        }
      />

      {(snap?.clients ?? [])
        .filter((c) => c.error)
        .map((c) => (
          <p key={c.id} role="alert" className="error">
            {c.name}: {c.error}
          </p>
        ))}
      {(snap?.errors ?? []).map((e) => (
        <p key={e} role="alert" className="error">
          {e}
        </p>
      ))}
      {snap?.clients.find((c) => c.id === 'sabnzbd' && c.paused) && (
        <p className={styles.note}>SABnzbd's whole queue is paused. Resume it in SABnzbd.</p>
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

      <div className={styles.body} role="tabpanel">
        {current?.id === 'wanted' && wantedApp ? (
          <WantedTab
            arrs={apps.arrs}
            app={wantedApp}
            kind={search.kind ?? 'missing'}
            onChange={(v) => go(v.app ? { app: v.app } : { kind: v.kind === 'cutoff' ? 'cutoff' : undefined })}
          />
        ) : current?.id === 'recent' ? (
          <RecentTab />
        ) : !snap ? (
          <p className="muted">Reading the download clients…</p>
        ) : current?.id === 'seeding' ? (
          <SeedingTab items={seeding} />
        ) : (
          <>
            {apps.qbit && apps.sab && (
              <Segmented
                className={styles.filter}
                label="Download type"
                value={only}
                options={protocols}
                onChange={(p) => go({ only: p === 'all' ? undefined : p })}
              />
            )}
            <ActiveList items={active} vpn={vpn} empty={emptyText(items, only)} />
          </>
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
