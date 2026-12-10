import { useState } from 'react'
import type { Container } from '../../api/client'
import { useContainerAction, useRefreshStack, useUpdateContainer } from '../../api/stack'
import { useRefreshUpdates, useRollbackApp, useUpdateApp, useUpdates } from '../../api/updates'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { TaskDialog } from '../tasks/TaskDialog'
import { useRole } from '../../api/useRole'
import { RoleNote } from '../../components/ui/RoleNote'

const stackProject = 'dockarr-stack'

type Pending = 'stop' | 'restart' | 'update' | 'rollback' | null

const titles = { stop: 'Stop', restart: 'Restart', update: 'Update', rollback: 'Roll back' }

/** Start/stop, restart, update and roll back buttons for one container, with
 *  their shortcuts: start, stop and restart for operators, update and roll
 *  back for admins. */
export function AppActions({ c }: { c: Container }) {
  const action = useContainerAction()
  const pull = useUpdateContainer()
  const updateApp = useUpdateApp()
  const rollbackApp = useRollbackApp()
  const refresh = useRefreshStack()
  const refreshUpdates = useRefreshUpdates()
  const { data: updates } = useUpdates()
  const [confirm, setConfirm] = useState<Pending>(null)
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)
  const { canOperate, canAdmin } = useRole()
  const running = c.state === 'running' || c.state === 'restarting'
  const inStack = c.project === stackProject
  const newer = inStack && canAdmin ? updates?.updates.find((u) => u.app === c.name) : undefined
  const rollback = inStack && canAdmin ? updates?.rollbacks.find((r) => r.app === c.name) : undefined
  const busy = action.isPending || pull.isPending || updateApp.isPending || rollbackApp.isPending

  const toggle = () => (running ? setConfirm('stop') : action.mutate({ id: c.id, action: 'start' }))
  useHotkeys(
    canOperate
      ? [
          { keys: 's', label: running ? 'Stop' : 'Start', group: 'App', run: toggle },
          { keys: 'r', label: 'Restart', group: 'App', run: () => setConfirm('restart') },
          ...(inStack && canAdmin
            ? [{ keys: 'u', label: newer ? 'Update' : 'Pull image', group: 'App', run: () => setConfirm('update') }]
            : []),
          ...(rollback ? [{ keys: 'b', label: 'Roll back', group: 'App', run: () => setConfirm('rollback') }] : []),
        ]
      : [],
  )

  const show = (title: string) => (id: string) => setTask({ id, title })
  const run = (p: Pending) => {
    if (p === 'update' && newer)
      updateApp.mutate({ app: c.name, tag: newer.latest }, { onSuccess: show(`Updating ${c.name}`) })
    else if (p === 'update') pull.mutate(c.id, { onSuccess: show(`Pulling ${c.name}`) })
    else if (p === 'rollback') rollbackApp.mutate(c.name, { onSuccess: show(`Rolling back ${c.name}`) })
    else if (p) action.mutate({ id: c.id, action: p })
  }
  const error = action.error ?? pull.error ?? updateApp.error ?? rollbackApp.error

  let body = 'It is briefly unavailable while it restarts.'
  if (confirm === 'stop') body = 'Anything that depends on it stops working until you start it again.'
  if (confirm === 'update' && newer)
    body = `From ${newer.current} to ${newer.latest}. dockarr backs up its data first, so you can roll back. It is briefly unavailable.${newer.major ? ' The first number changes, which usually means bigger changes: read its release notes first.' : ''}`
  else if (confirm === 'update')
    body = 'dockarr pulls the pinned image again and recreates the container. It is briefly unavailable.'
  if (confirm === 'rollback' && rollback)
    body = `Back to ${rollback.from}, with its data as it was just before the update${rollback.backup ? '' : ' (it has no data to restore)'}. Anything it did since is undone; dockarr backs up the current data first.`

  if (!canOperate) return <RoleNote>start or stop apps</RoleNote>
  return (
    <>
      <Button shortcut="s" onClick={toggle} disabled={busy}>
        {running ? 'Stop' : 'Start'}
      </Button>
      <Button shortcut="r" onClick={() => setConfirm('restart')} disabled={busy || !running}>
        Restart
      </Button>
      {inStack && canAdmin && (
        <Button
          shortcut="u"
          variant={newer ? 'primary' : 'default'}
          tip={
            newer
              ? `Update from ${newer.current} to ${newer.latest}`
              : 'Pull the pinned image again and recreate the container'
          }
          onClick={() => setConfirm('update')}
          disabled={busy}
        >
          {newer ? `Update to ${newer.latest}` : 'Pull image'}
        </Button>
      )}
      {rollback && (
        <Button shortcut="b" tip={`Go back to ${rollback.from}`} onClick={() => setConfirm('rollback')} disabled={busy}>
          Roll back
        </Button>
      )}
      {error && (
        <span role="alert" className="error">
          {error.message}
        </span>
      )}

      <ConfirmDialog
        open={confirm !== null}
        title={confirm ? `${titles[confirm]} ${c.name}?` : ''}
        confirmLabel={confirm === 'update' && !newer ? 'Pull' : confirm ? titles[confirm] : ''}
        tone={confirm === 'stop' || confirm === 'rollback' ? 'warn' : 'primary'}
        onConfirm={() => run(confirm)}
        onClose={() => setConfirm(null)}
      >
        <p className="muted">{body}</p>
      </ConfirmDialog>
      <TaskDialog
        taskId={task?.id ?? null}
        title={task?.title ?? ''}
        onClose={() => setTask(null)}
        onDone={() => {
          refresh()
          refreshUpdates()
        }}
      />
    </>
  )
}
