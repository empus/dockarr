import { useState } from 'react'
import { useRefreshUpdates, useUpdateAll, useUpdates } from '../../api/updates'
import { useRole } from '../../api/useRole'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { TaskDialog } from '../tasks/TaskDialog'

/** Updates every app with a newer version in one go, with its progress
 *  live. Shown to admins while there's something to update. */
export function UpdateAll() {
  const { data } = useUpdates()
  const { canAdmin } = useRole()
  const start = useUpdateAll()
  const refresh = useRefreshUpdates()
  const [asking, setAsking] = useState(false)
  const [task, setTask] = useState<string | null>(null)
  const list = data?.updates ?? []
  const show = canAdmin && list.length > 0
  useHotkeys(show ? [{ keys: 'U', label: 'Update all apps', group: 'Apps', run: () => setAsking(true) }] : [])
  if (!show && !task) return null
  return (
    <>
      {show && (
        <Button size="sm" variant="primary" shortcut="U" onClick={() => setAsking(true)} disabled={start.isPending}>
          Update all ({list.length})
        </Button>
      )}
      {start.error && (
        <span role="alert" className="error">
          {start.error.message}
        </span>
      )}
      <ConfirmDialog
        open={asking}
        title={`Update ${list.length} app${list.length > 1 ? 's' : ''}?`}
        confirmLabel="Update all"
        onConfirm={() => start.mutate(undefined, { onSuccess: setTask })}
        onClose={() => setAsking(false)}
      >
        <ul>
          {list.map((u) => (
            <li key={u.app}>
              {u.app}: {u.current} → {u.latest} {u.major && <Badge tone="warn">Major</Badge>}{' '}
              {u.ready && <Badge tone="ok">Downloaded</Badge>}
            </li>
          ))}
        </ul>
        <p className="muted">
          dockarr downloads new versions in the background after each check; any not downloaded yet are downloaded first
          while everything keeps running. Then it backs up and updates one app at a time, the VPN first, waiting for
          each to run again. It stops at the first that fails; each can be rolled back on its app page.
        </p>
      </ConfirmDialog>
      <TaskDialog taskId={task} title="Updating all apps" onClose={() => setTask(null)} onDone={() => refresh()} />
    </>
  )
}
