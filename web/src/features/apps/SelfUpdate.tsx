import { useState } from 'react'
import { useRefreshUpdates, useUpdateDockarr, type Updates } from '../../api/updates'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { TaskDialog } from '../tasks/TaskDialog'
import { useRole } from '../../api/useRole'
import styles from './AppsPage.module.css'

/** A newer release of dockarr itself, with Update dockarr where it can
 *  update itself (or what to do instead), and how the last update went. */
export function SelfUpdate({ updates }: { updates?: Updates }) {
  const update = useUpdateDockarr()
  const refresh = useRefreshUpdates()
  const [confirm, setConfirm] = useState(false)
  const { canAdmin } = useRole()
  const [task, setTask] = useState<string | null>(null)
  const self = updates?.dockarr
  const log = updates?.selfLog ?? []
  if (!self && log.length === 0) return null

  return (
    <div className={styles.self}>
      {self && (
        <p className={`${styles.updates} ${styles.flush}`}>
          <span>
            <strong>dockarr {self.latest}</strong> is out (you have {self.current}).
          </span>
          {!canAdmin ? null : self.auto ? (
            <Button size="sm" variant="primary" onClick={() => setConfirm(true)} disabled={update.isPending}>
              Update dockarr…
            </Button>
          ) : (
            <span className="muted">{self.how}</span>
          )}
          {update.error && (
            <span role="alert" className="error">
              {update.error.message}
            </span>
          )}
        </p>
      )}
      {log.length > 0 && (
        <details>
          <summary className="muted">The last dockarr update</summary>
          <pre className={`mono ${styles.log}`}>{log.join('\n')}</pre>
        </details>
      )}
      <ConfirmDialog
        open={confirm}
        title={`Update dockarr to ${self?.latest}?`}
        confirmLabel="Update"
        onConfirm={() => self && update.mutate(self.latest, { onSuccess: setTask })}
        onClose={() => setConfirm(false)}
      >
        <p className="muted">
          dockarr downloads the new release and restarts, which takes a minute or two. Your apps keep running, and
          nothing in the stack changes until you apply it on the Stack page.
        </p>
      </ConfirmDialog>
      <TaskDialog taskId={task} title="Update dockarr" onClose={() => setTask(null)} onDone={() => refresh()} />
    </div>
  )
}
