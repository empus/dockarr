import { useState } from 'react'
import type { Container } from '../../api/client'
import { useContainerAction, useRefreshStack, useUpdateContainer } from '../../api/stack'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { TaskDialog } from '../tasks/TaskDialog'

const stackProject = 'dockarr-stack'

type Pending = 'stop' | 'restart' | 'update' | null

/** Start/stop, restart and update buttons for one container, with their shortcuts. */
export function AppActions({ c }: { c: Container }) {
  const action = useContainerAction()
  const update = useUpdateContainer()
  const refresh = useRefreshStack()
  const [confirm, setConfirm] = useState<Pending>(null)
  const [taskId, setTaskId] = useState<string | null>(null)
  const running = c.state === 'running' || c.state === 'restarting'
  const updatable = c.project === stackProject
  const busy = action.isPending || update.isPending

  const toggle = () => (running ? setConfirm('stop') : action.mutate({ id: c.id, action: 'start' }))
  useHotkeys([
    { keys: 's', label: running ? 'Stop' : 'Start', group: 'App', run: toggle },
    { keys: 'r', label: 'Restart', group: 'App', run: () => setConfirm('restart') },
    ...(updatable ? [{ keys: 'u', label: 'Update image', group: 'App', run: () => setConfirm('update') }] : []),
  ])

  const run = (p: Pending) => {
    if (p === 'update') update.mutate(c.id, { onSuccess: setTaskId })
    else if (p) action.mutate({ id: c.id, action: p })
  }
  const error = action.error ?? update.error

  return (
    <>
      <Button shortcut="s" onClick={toggle} disabled={busy}>
        {running ? 'Stop' : 'Start'}
      </Button>
      <Button shortcut="r" onClick={() => setConfirm('restart')} disabled={busy || !running}>
        Restart
      </Button>
      {updatable && (
        <Button
          shortcut="u"
          tip="Pull the pinned image and recreate the container"
          onClick={() => setConfirm('update')}
          disabled={busy}
        >
          Update
        </Button>
      )}
      {error && (
        <span role="alert" className="error">
          {error.message}
        </span>
      )}

      <ConfirmDialog
        open={confirm !== null}
        title={confirm === 'update' ? `Update ${c.name}?` : `${confirm === 'stop' ? 'Stop' : 'Restart'} ${c.name}?`}
        confirmLabel={confirm === 'update' ? 'Update' : confirm === 'stop' ? 'Stop' : 'Restart'}
        tone={confirm === 'stop' ? 'warn' : 'primary'}
        onConfirm={() => run(confirm)}
        onClose={() => setConfirm(null)}
      >
        <p className="muted">
          {confirm === 'update'
            ? 'dockarr pulls the image and recreates the container. It is briefly unavailable.'
            : confirm === 'stop'
              ? 'Anything that depends on it stops working until you start it again.'
              : 'It is briefly unavailable while it restarts.'}
        </p>
      </ConfirmDialog>
      <TaskDialog taskId={taskId} title={`Updating ${c.name}`} onClose={() => setTaskId(null)} onDone={refresh} />
    </>
  )
}
