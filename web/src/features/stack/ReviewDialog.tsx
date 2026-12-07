import type { Plan } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import dialog from '../../components/ui/Dialog.module.css'
import { DiffView } from './DiffView'
import styles from './ReviewDialog.module.css'

/** Shows every pending change and the compose diff before applying all of them. */
export function ReviewDialog({
  open,
  plan,
  names,
  blocked,
  onApply,
  onClose,
}: {
  open: boolean
  plan?: Plan
  names: Record<string, string>
  blocked?: string
  onApply: () => void
  onClose: () => void
}) {
  const changes = plan?.changes ?? []
  return (
    <Modal open={open} onClose={onClose} label="Review changes" width={880}>
      <div className={dialog.body}>
        <h2 className={dialog.title}>Review changes</h2>
        {changes.length === 0 ? (
          <p className="muted">Nothing to apply. The running stack matches your settings.</p>
        ) : (
          <>
            <ul className={styles.list}>
              {changes.map((c) => (
                <li key={c.service}>
                  <Badge tone={c.action === 'remove' ? 'warn' : c.action === 'add' ? 'accent' : 'info'}>
                    {c.action}
                  </Badge>
                  <span>{names[c.service] ?? c.service}</span>
                  {c.secrets && <span className="muted">· secret values changed</span>}
                </li>
              ))}
            </ul>
            <p className="muted">
              Only these services are recreated; everything else keeps running. Secrets are kept in separate files and
              never shown.
            </p>
            {plan?.diff && <DiffView diff={plan.diff} />}
          </>
        )}
        {blocked && (
          <p role="alert" className={styles.blocked}>
            {blocked}
          </p>
        )}
        <div className={dialog.actions}>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" data-autofocus disabled={!changes.length || !!blocked} onClick={onApply}>
            Apply {changes.length} change{changes.length === 1 ? '' : 's'}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
