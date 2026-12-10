import { useConnect, usePlan } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { useHotkeys } from '../../lib/hotkeys'
import { useRole } from '../../api/useRole'
import { DiffView } from './DiffView'

/**
 * Shown when settings changed that reach the apps only when dockarr
 * connects them (folders, categories, logins to other services…): those
 * make no compose change, so there's nothing to apply. Connect apps (w)
 * sends them without restarting anything. Config files dockarr writes for
 * the apps (qbit_manage's config.yml) show what would change in them.
 */
export function UnsentNotice({ onStarted }: { onStarted: (taskId: string, title: string) => void }) {
  const { data: plan } = usePlan()
  const connect = useConnect()
  const { canAdmin } = useRole()
  const run = () => connect.mutate(undefined, { onSuccess: (id) => onStarted(id, 'Connecting the apps') })
  useHotkeys(plan?.unsent && canAdmin ? [{ keys: 'w', label: 'Connect apps', group: 'Stack', run }] : [])

  if (!plan?.unsent) return null
  return (
    <Notice
      action={
        canAdmin && (
          <Button variant="primary" shortcut="w" onClick={run} disabled={connect.isPending}>
            Connect apps
          </Button>
        )
      }
    >
      <p>
        Some settings changed since dockarr last sent them to the apps. They take effect when it connects the apps,
        which restarts nothing.
      </p>
      {plan.files?.map((f) => (
        <details key={f.app + f.file}>
          <summary>
            Changes to {f.app}'s {f.file}
          </summary>
          <DiffView diff={f.diff} label={`Changes to ${f.app}'s ${f.file}`} />
        </details>
      ))}
      {connect.error && <p className="error">{connect.error.message}</p>}
    </Notice>
  )
}
