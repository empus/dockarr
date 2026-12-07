import { Link } from '@tanstack/react-router'
import { useSaveGlobal, useStack } from '../../api/stack'
import { diskTone, usedPct, useStorage, type Disk } from '../../api/storage'
import { PageHeader } from '../../components/layout/PageHeader'
import { Stat } from '../../components/ui/Card'
import { Panel } from '../../components/ui/Panel'
import { Progress } from '../../components/ui/Progress'
import { formatAgo, formatPercent, formatSize } from '../../lib/format'
import { SettingsForm } from '../stack/SettingsForm'
import { UsageChart } from './UsageChart'
import styles from './StoragePage.module.css'

const alertKeys = ['share_warn_pct', 'share_full_pct']

/** A disk's usage as a bar with its numbers. */
function DiskBar({ label, disk, warn, full }: { label: string; disk: Disk; warn: number; full: number }) {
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
  const saveGlobal = useSaveGlobal()
  const global = (k: string) => Number(stack?.global.find((s) => s.key === k)?.value ?? 0)
  const alertSettings = alertKeys.flatMap((k) => stack?.global.filter((s) => s.key === k) ?? [])
  const share = data?.share
  const pct = share ? usedPct(share) : 0

  return (
    <>
      <PageHeader eyebrow="Storage" title="Storage" />
      {error && (
        <p role="alert" className="error">
          {error.message}
        </p>
      )}

      <Panel index={1} title="Media share">
        {!data ? (
          <p className="muted">Loading…</p>
        ) : !share ? (
          <p className="muted">
            dockarr reads the share inside an app that uses it, once a minute. Deploy Sonarr, Radarr or qBittorrent in{' '}
            <Link to="/setup">Setup</Link>, or start one on the <Link to="/apps">Apps</Link> page.
          </p>
        ) : (
          <>
            <div className={styles.stats}>
              <Stat label="Used" value={formatPercent(pct)}>
                <p className="muted">{formatSize(share.used)}</p>
              </Stat>
              <Stat label="Free" value={formatSize(share.free)} />
              <Stat label="Size" value={formatSize(share.total)}>
                <p className="muted">with a NAS quota, the quota</p>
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
      </Panel>

      <Panel index={2} title="Share history">
        {data && <UsageChart points={data.history} />}
      </Panel>

      <Panel index={3} title="Scratch disk">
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
              <Link to="/setup" search={{ step: 'scratch' }}>
                Setup → Scratch disk
              </Link>
              .
            </p>
          </>
        ) : (
          <p className="muted">dockarr reads the scratch disk inside qBittorrent or SABnzbd, once one is running.</p>
        )}
      </Panel>

      <Panel index={4} title="Space alerts">
        <p className="muted">
          dockarr tells you on Discord or Pushover when the share gets this full, and again when it's back below.
        </p>
        {alertSettings.length > 0 && (
          <SettingsForm
            settings={alertSettings}
            all={stack?.global}
            saving={saveGlobal.isPending}
            error={saveGlobal.error?.message}
            onSave={(values) => saveGlobal.mutate(values)}
          />
        )}
      </Panel>
    </>
  )
}
