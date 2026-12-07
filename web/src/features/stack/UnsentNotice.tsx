import { useConnect, usePlan } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { useHotkeys } from '../../lib/hotkeys'
import styles from './UnsentNotice.module.css'

/**
 * Shown when settings changed that reach the apps only when dockarr
 * connects them (folders, categories, logins to other services…): those
 * make no compose change, so there's nothing to apply. Connect apps (w)
 * sends them without restarting anything.
 */
export function UnsentNotice({ onStarted }: { onStarted: (taskId: string, title: string) => void }) {
  const { data: plan } = usePlan()
  const connect = useConnect()
  const run = () => connect.mutate(undefined, { onSuccess: (id) => onStarted(id, 'Connecting the apps') })
  useHotkeys(plan?.unsent ? [{ keys: 'w', label: 'Connect apps', group: 'Stack', run }] : [])

  if (!plan?.unsent) return null
  return (
    <div className={styles.notice} role="status">
      <p>
        Some settings changed since dockarr last sent them to the apps. They take effect when it connects the apps,
        which restarts nothing.
      </p>
      <Button variant="primary" shortcut="w" onClick={run} disabled={connect.isPending}>
        Connect apps
      </Button>
      {connect.error && <p className="error">{connect.error.message}</p>}
    </div>
  )
}
