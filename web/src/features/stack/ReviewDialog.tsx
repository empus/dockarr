import type { Plan } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import dialog from '../../components/ui/Dialog.module.css'
import { DnsChangeList } from '../dns/DnsPanel'
import type { DnsChange } from '../dns/useDnsChanges'
import { DiffView } from './DiffView'
import styles from './ReviewDialog.module.css'

/**
 * Shows every pending change and the compose diff, and the DNS changes
 * Cloudflare needs, before applying all of them.
 */
export function ReviewDialog({
  open,
  plan,
  dns = [],
  names,
  blocked,
  onApply,
  onClose,
}: {
  open: boolean
  plan?: Plan
  dns?: DnsChange[]
  names: Record<string, string>
  blocked?: string
  /** None for a role that can only look. */
  onApply?: () => void
  onClose: () => void
}) {
  const changes = plan?.changes ?? []
  return (
    <Modal open={open} onClose={onClose} label="Review changes" width={880}>
      <div className={dialog.body}>
        <h2 className={dialog.title}>Review changes</h2>
        {changes.length === 0 && dns.length === 0 && (
          <p className="muted">Nothing to apply. The running stack matches your settings.</p>
        )}
        {changes.length > 0 && (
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
        {dns.length > 0 && (
          <section className={styles.dns} aria-labelledby="review-dns">
            <h3 id="review-dns" className={styles.subhead}>
              Cloudflare DNS
            </h3>
            <DnsChangeList changes={dns} />
            <p className="muted">
              {changes.length > 0 ? 'After the stack, applying' : 'Applying'} brings these in step. It changes only
              records dockarr created.
            </p>
          </section>
        )}
        {blocked && (
          <p role="alert" className={styles.blocked}>
            {blocked}
          </p>
        )}
        <div className={dialog.actions}>
          <Button variant="ghost" onClick={onClose}>
            {onApply ? 'Cancel' : 'Close'}
          </Button>
          {onApply && (
            <Button
              variant="primary"
              data-autofocus
              disabled={(!changes.length && !dns.length) || !!blocked}
              onClick={onApply}
            >
              {changes.length === 0 && dns.length > 0
                ? 'Sync DNS'
                : `Apply ${changes.length + dns.length} change${changes.length + dns.length === 1 ? '' : 's'}`}
            </Button>
          )}
        </div>
      </div>
    </Modal>
  )
}
