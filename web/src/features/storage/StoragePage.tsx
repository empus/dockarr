import { Link } from '@tanstack/react-router'
import { useStack } from '../../api/stack'
import { diskTone, usedPct, useStorage, type Space } from '../../api/storage'
import { PageHeader } from '../../components/layout/PageHeader'
import { buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Notice } from '../../components/ui/Notice'
import { Stat } from '../../components/ui/Card'
import { Panel } from '../../components/ui/Panel'
import { Progress } from '../../components/ui/Progress'
import { formatAgo, formatClock, formatPercent, formatSize } from '../../lib/format'
import { NasPanels } from './NasPanels'
import { UsageChart } from './UsageChart'
import styles from './StoragePage.module.css'

/** A disk's usage as a bar with its numbers. */
function DiskBar({ label, disk, warn, full }: { label: string; disk: Space; warn: number; full: number }) {
  const pct = usedPct(disk)
  return (
    <div className={styles.bar}>
      <Progress value={pct} tone={diskTone(pct, warn, full)} label={`${label} used`} />
      <p>
        {formatPercent(pct)} used · {formatSize(disk.free)} free of {formatSize(disk.total)}
      </p>
    </div>
  )
}

/** The data share and scratch disk: how full they are, the share's history and forecast, and when to warn. */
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
        <p role="alert" className="error">
          {error.message}
        </p>
      )}

      <Panel index={1} title="Media share">
        {data?.stuck && (
          <Notice tone="warn">
            The share hasn't accepted writes since {formatClock(data.stuck)}, so apps writing to it wait until it
            answers, and dockarr pauses downloads until it does.{' '}
            {localMedia
              ? 'Check the disk: is it full, read-only or failing?'
              : 'Check the NAS (its pools, disks and file service), or restart it.'}{' '}
            Reading still works, so the numbers below may look fine.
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
    </>
  )
}
