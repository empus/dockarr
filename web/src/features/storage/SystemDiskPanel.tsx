import { useState } from 'react'
import { Link } from '@tanstack/react-router'
import { useFreeSpace, useRefreshStorage, usedPct, type Storage } from '../../api/storage'
import { useRole } from '../../api/useRole'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { formatPercent, formatSize } from '../../lib/format'
import { TaskDialog } from '../tasks/TaskDialog'
import { DiskBar } from './DiskBar'

/** The disks holding dockarr's data and Docker's images: how full they are,
 *  what dockarr put there, and removing old app images. */
export function SystemDiskPanel({ data, index }: { data?: Storage; index: number }) {
  const { canAdmin } = useRole()
  const free = useFreeSpace()
  const refresh = useRefreshStorage()
  const [asking, setAsking] = useState(false)
  const [task, setTask] = useState<string | null>(null)
  const use = data?.systemUse
  const disks = data?.system ?? []
  const warn = use?.warnPct ?? 85
  const full = use?.fullPct ?? 95
  const filling = disks.some((d) => usedPct(d) >= warn)
  return (
    <Panel index={index} title="System disk">
      {disks.length === 0 ? (
        <p className="muted">dockarr reads the system disk every 10 minutes; it hasn't yet.</p>
      ) : (
        <>
          {filling && (
            <Notice
              tone={disks.some((d) => usedPct(d) >= full) ? 'err' : 'warn'}
              action={
                canAdmin &&
                (use?.oldImages ?? 0) > 0 && (
                  <Button size="sm" onClick={() => setAsking(true)} disabled={free.isPending}>
                    Free up space
                  </Button>
                )
              }
            >
              <p>
                Over {warn}% full. Apps can't save their data when it fills up. dockarr removes old app images by
                itself; beyond that, keep fewer backups in{' '}
                <Link to="/settings" search={{ step: 'backups' }}>
                  Settings → Backups
                </Link>
                , or make room on the disk.
              </p>
            </Notice>
          )}
          {disks.map((d) => (
            <div key={d.mount}>
              <p>
                <strong className="mono">{d.mount}</strong> <span className="muted">· {d.holds.join(' and ')}</span>
              </p>
              <DiskBar label={d.mount} disk={d} warn={warn} full={full} />
            </div>
          ))}
          {use && (
            <p className="muted">
              The apps' images use {formatSize(use.images)}
              {use.oldImages > 0 && `, ${formatSize(use.oldImages)} of it old versions`}; backups on this server{' '}
              {formatSize(use.backups)}. dockarr warns at {formatPercent(warn)} full and keeps each app's running
              version, the one it rolls back to and a downloaded update.
            </p>
          )}
          {canAdmin && !filling && (use?.oldImages ?? 0) > 0 && (
            <p>
              <Button size="sm" onClick={() => setAsking(true)} disabled={free.isPending}>
                Free up space
              </Button>
            </p>
          )}
          {free.error && (
            <Notice tone="err">
              <p>{free.error.message}</p>
            </Notice>
          )}
        </>
      )}
      <ConfirmDialog
        open={asking}
        title="Remove old app images?"
        confirmLabel="Remove"
        onConfirm={() => free.mutate(undefined, { onSuccess: setTask })}
        onClose={() => setAsking(false)}
      >
        <p className="muted">
          Frees about {formatSize(use?.oldImages ?? 0)}. Each app keeps its running version, the one its last update
          rolls back to and a downloaded update. Images a container uses, and other software's, are left alone.
        </p>
      </ConfirmDialog>
      <TaskDialog taskId={task} title="Free up space" onClose={() => setTask(null)} onDone={refresh} />
    </Panel>
  )
}
