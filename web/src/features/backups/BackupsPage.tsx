import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useBackups, useRefreshBackups, useRestoreBackup, useRunBackup, type Backup } from '../../api/backups'
import { useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button, buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import dialog from '../../components/ui/Dialog.module.css'
import { Modal } from '../../components/ui/Modal'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import table from '../../components/ui/Table.module.css'
import { formatAgo, formatBytes } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { TaskDialog } from '../tasks/TaskDialog'
import { useRole } from '../../api/useRole'
import { RoleNote } from '../../components/ui/RoleNote'
import styles from './BackupsPage.module.css'

const self = 'dockarr'

const ago = (b: Backup) => formatAgo(Date.parse(b.time) / 1000)

/** Backups of every app's data and dockarr's database: when they run, what's kept, and restoring one. */
export function BackupsPage() {
  const { data: stack } = useStack()
  const { data: backups, error } = useBackups()
  const refresh = useRefreshBackups()
  const run = useRunBackup()
  const restore = useRestoreBackup()
  const { canOperate, canAdmin } = useRole()
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)
  const [picking, setPicking] = useState<string | null>(null)
  const [confirm, setConfirm] = useState<Backup | null>(null)

  const name = (id: string) => (id === self ? 'dockarr' : (stack?.services.find((s) => s.id === id)?.name ?? id))
  const backUp = (apps?: string[]) =>
    run.mutate(apps, { onSuccess: (id) => setTask({ id, title: apps ? `Backing up ${name(apps[0])}` : 'Backing up' }) })
  useHotkeys(canOperate ? [{ keys: 'b', label: 'Back up now', group: 'Backups', run: () => backUp() }] : [])

  const byApp = new Map<string, Backup[]>()
  for (const b of backups ?? []) byApp.set(b.app, [...(byApp.get(b.app) ?? []), b])
  const apps = [...byApp.keys()].sort((a, b) => (a === self ? -1 : b === self ? 1 : name(a).localeCompare(name(b))))
  const err = run.error ?? restore.error
  const v = (key: string) => stack?.global.find((s) => s.key === key)?.value ?? ''
  const schedule = [
    v('backup_daily') === 'true'
      ? `Daily at ${v('backup_hour')}:00, keeping ${v('backup_keep')} of each app's.`
      : 'No daily backup: only when you back up now.',
    v('backup_share') === 'true'
      ? `Copied to ${v('backup_share_dir')} on the data share${v('backup_encrypt') === 'true' ? ', encrypted' : ''}.`
      : 'Not copied to the share.',
  ].join(' ')

  return (
    <>
      <PageHeader
        eyebrow="Backups"
        title="Backups"
        actions={
          <>
            <Link to="/settings" search={{ step: 'backups' }} className={buttonClass()}>
              <Icon name="settings" size={14} /> Backup settings
            </Link>
            {canOperate && (
              <Button variant="primary" shortcut="b" onClick={() => backUp()} disabled={run.isPending}>
                Back up now
              </Button>
            )}
          </>
        }
      />
      {!canAdmin && <RoleNote>{canOperate ? 'restore backups' : 'back up or restore'}</RoleNote>}
      {err && (
        <Notice tone="err">
          <p>{err.message}</p>
        </Notice>
      )}

      <Panel index={1} title="Backups on this server">
        {error && (
          <Notice tone="err">
            <p>{error.message}</p>
          </Notice>
        )}
        {!backups ? (
          <p className="muted">Loading…</p>
        ) : apps.length === 0 ? (
          <p className="muted">No backups yet. Back up now, or wait for the daily backup.</p>
        ) : (
          <div className={styles.scroll}>
            <table className={table.table}>
              <thead>
                <tr>
                  <th>App</th>
                  <th>Latest</th>
                  <th className={table.num}>Size</th>
                  <th className={table.num}>Kept</th>
                  <th aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {apps.map((id) => {
                  const list = byApp.get(id) ?? []
                  return (
                    <tr key={id}>
                      <td>{name(id)}</td>
                      <td title={new Date(list[0].time).toLocaleString()}>{ago(list[0])}</td>
                      <td className={table.num}>{formatBytes(list[0].size)}</td>
                      <td className={table.num}>
                        {list.length}
                        <span className={styles.kept}> kept</span>
                      </td>
                      <td className={styles.actions}>
                        {id === self ? (
                          <span className="muted">Restored by hand (see the docs)</span>
                        ) : (
                          <>
                            {canOperate && (
                              <Button size="sm" onClick={() => backUp([id])} disabled={run.isPending}>
                                Back up
                              </Button>
                            )}
                            {canAdmin && (
                              <Button size="sm" onClick={() => setPicking(id)}>
                                Restore…
                              </Button>
                            )}
                          </>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Panel>

      <Panel index={2} title="Schedule">
        <p className="muted">
          Each app is stopped for the moment its folder is read, then started again. Caches, logs and Plex's artwork
          aren't backed up; the apps download them again.
        </p>
        <p>{schedule}</p>
        <p>
          <Link to="/settings" search={{ step: 'backups' }}>
            Change the schedule in Settings → Backups
          </Link>
        </p>
      </Panel>

      <Modal open={picking !== null} onClose={() => setPicking(null)} label={`Restore ${name(picking ?? '')}`}>
        <div className={dialog.body}>
          <h2 className={dialog.title}>Restore {name(picking ?? '')}</h2>
          <p className="muted">Pick the backup to put back. Its current data is backed up first, so you can undo it.</p>
          <ul className={styles.picks}>
            {(byApp.get(picking ?? '') ?? []).map((b, i) => (
              <li key={b.file}>
                <span>
                  {new Date(b.time).toLocaleString()} <span className="muted">· {formatBytes(b.size)}</span>
                </span>
                <Button size="sm" onClick={() => setConfirm(b)} data-autofocus={i === 0 || undefined}>
                  Restore
                </Button>
              </li>
            ))}
          </ul>
          <div className={dialog.actions}>
            <Button variant="ghost" onClick={() => setPicking(null)}>
              Close
            </Button>
          </div>
        </div>
      </Modal>

      <ConfirmDialog
        open={confirm !== null}
        title={`Restore ${name(confirm?.app ?? '')}?`}
        confirmLabel="Restore"
        tone="warn"
        onConfirm={() => {
          if (!confirm) return
          const b = confirm
          setPicking(null)
          restore.mutate(
            { app: b.app, file: b.file },
            { onSuccess: (id) => setTask({ id, title: `Restoring ${name(b.app)}` }) },
          )
        }}
        onClose={() => setConfirm(null)}
      >
        <p className="muted">
          {name(confirm?.app ?? '')} goes back to how it was {confirm ? ago(confirm) : ''}. It's stopped while its data
          is replaced, and anything it did since is undone, unless you restore the backup dockarr makes first.
        </p>
      </ConfirmDialog>

      <TaskDialog taskId={task?.id ?? null} title={task?.title ?? ''} onClose={() => setTask(null)} onDone={refresh} />
    </>
  )
}
