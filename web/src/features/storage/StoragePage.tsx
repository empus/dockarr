import { Link } from '@tanstack/react-router'
import { useStack } from '../../api/stack'
import { usedPct, useStorage } from '../../api/storage'
import { PageHeader } from '../../components/layout/PageHeader'
import { buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Stat } from '../../components/ui/Card'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { formatAgo, formatClock, formatPercent, formatSize } from '../../lib/format'
import { DiskBar } from './DiskBar'
import { NasPanels } from './NasPanels'
import { SystemDiskPanel } from './SystemDiskPanel'
import { UsageChart } from './UsageChart'
import styles from './StoragePage.module.css'

/** The data share, scratch disk and system disk: how full they are, the share's history and forecast, and when to warn. */
export function StoragePage() {
  const { data, error } = useStorage()
  const { data: stack } = useStack()
  const global = (k: string) => Number(stack?.global.find((s) => s.key === k)?.value ?? 0)
  const share = data?.share
  const pct = share ? usedPct(share) : 0
  const nas = data?.nas
  const nasType = stack?.global.find((s) => s.key === 'nas_type')?.value
  const localMedia = stack?.global.find((s) => s.key === 'media_storage')?.value === 'local'
  // Panels after the NAS's are numbered on from them.
  const next = 2 + (nas ? (nas.reading?.disks.length ? 2 : 1) : 0)

  return (
    <>
      <PageHeader
        eyebrow="Storage"
        title="Storage"
        actions={
          <Link to="/settings" search={{ step: 'nas' }} className={buttonClass()}>
            <Icon name="settings" size={14} /> Media share settings
          </Link>
        }
      />
      {error && (
        <Notice tone="err">
          <p>{error.message}</p>
        </Notice>
      )}

      <Panel index={1} title="Media share">
        {data?.stuck && (
          <Notice
            tone="err"
            action={
              !localMedia && (
                <Link to="/settings" search={{ step: 'nas' }}>
                  Open Settings → Media share
                </Link>
              )
            }
          >
            <p>
              Since {formatClock(data.stuck)}: {data.stuckWhy} dockarr has paused downloads, and resumes them once it
              can write to it. The numbers below may still look fine.
            </p>
          </Notice>
        )}
        {!data ? (
          <p className="muted">Loading…</p>
        ) : !share ? (
          <p className="muted">
            dockarr reads the share inside an app that uses it, once a minute. Deploy Sonarr, Radarr or qBittorrent in{' '}
            <Link to="/settings">Settings</Link>, or start one on the <Link to="/apps">Apps</Link> page.
          </p>
        ) : (
          <>
            <div className={styles.stats}>
              <Stat label="Used" value={formatPercent(pct)}>
                <p className="muted">{formatSize(share.used)}</p>
              </Stat>
              <Stat label="Free" value={formatSize(share.free)} />
              <Stat label="Size" value={formatSize(share.total)}>
                <p className="muted">{localMedia ? 'of the disk' : 'with a NAS quota, the quota'}</p>
              </Stat>
              <Stat label="Full in" value={data.daysToFull ? `${data.daysToFull} days` : '—'}>
                <p className="muted">
                  {data.daysToFull ? "at the last month's rate" : 'not growing, or under a week of history'}
                </p>
              </Stat>
            </div>
            <DiskBar label="Media share" disk={share} warn={data.warnPct} full={data.fullPct} />
            {data.checkedAt && <p className="muted">Read {formatAgo(Date.parse(data.checkedAt) / 1000)}.</p>}
          </>
        )}
        {data && !nas && nasType !== 'none' && !localMedia && (
          <p className="muted">
            To see the NAS's pools, disks and health here, enter its address and API key in{' '}
            <Link to="/settings" search={{ step: 'nas' }}>
              Settings → Media share
            </Link>
            .
          </p>
        )}
      </Panel>

      {nas && data && (
        <NasPanels nas={nas} warn={data.warnPct} full={data.fullPct} tempMax={global('nas_disk_temp_max')} index={2} />
      )}

      <Panel index={next} title="Share history">
        {data && <UsageChart points={data.history} />}
      </Panel>

      <Panel index={next + 1} title="Scratch disk">
        {data?.scratch ? (
          <>
            <DiskBar
              label="Scratch disk"
              disk={data.scratch}
              warn={global('scratch_resume_pct')}
              full={global('scratch_pause_pct')}
            />
            <p className="muted">
              Downloads pause at {global('scratch_pause_pct')}% full and resume below {global('scratch_resume_pct')}%.
              Change that in{' '}
              <Link to="/settings" search={{ step: 'scratch' }}>
                Settings → Scratch disk
              </Link>
              .
            </p>
          </>
        ) : (
          <p className="muted">dockarr reads the scratch disk inside qBittorrent or SABnzbd, once one is running.</p>
        )}
      </Panel>

      <SystemDiskPanel data={data} index={next + 2} />
    </>
  )
}
