import { useState } from 'react'
import {
  useRefreshSetup,
  useSetup,
  useSetupAction,
  type SetupInput,
  type SetupRunning,
  type SetupStep,
} from '../../api/setup'
import { useRefreshStack } from '../../api/stack'
import { useRole } from '../../api/useRole'
import { useEventSource } from '../../lib/useEventSource'
import { TaskDialog } from '../tasks/TaskDialog'
import { stepConfig } from './steps'

/** What a running setup task is doing, in words. */
export function describeTask(r: Pick<SetupRunning, 'step' | 'action'>, steps: SetupStep[]) {
  const title = steps.find((s) => s.id === r.step)?.title ?? r.step
  if (r.action === 'check') return `Checking ${title}`
  const label =
    r.step === 'domain' && r.action === 'sync'
      ? 'Sync DNS'
      : (stepConfig[r.step]?.actions.find((a) => a.action === r.action)?.label ?? r.action)
  return `${title}: ${label}`
}

/**
 * Runs Settings sections' checks and actions from any page. Actions open a dialog
 * with their output (render `dialog`); checks run quietly and their results
 * appear when they end. busy is true while any setup task runs, wherever it
 * was started, since only one runs at a time. What the role can't run is
 * skipped.
 */
export function useStepAction() {
  const { data } = useSetup()
  const action = useSetupAction()
  const refresh = useRefreshSetup()
  const refreshStack = useRefreshStack()
  const [task, setTask] = useState<{ id: string; title: string; since?: number } | null>(null)
  const [checking, setChecking] = useState<string | null>(null)
  const steps = data?.steps ?? []
  const { canOperate, canAdmin } = useRole()

  useEventSource(checking ? `/api/stream/tasks/${checking}` : null, {
    end: () => {
      setChecking(null)
      refresh()
    },
  })

  // Checks need an operator, actions an admin; others' automatic checks are skipped.
  const run = (step: string, act: string, input?: SetupInput) =>
    (act === 'check' ? canOperate : canAdmin) &&
    action.mutate(
      { step, action: act, input },
      {
        onSuccess: (id) => {
          refresh() // picks up the running task
          if (act === 'check') setChecking(id)
          else setTask({ id, title: describeTask({ step, action: act }, steps) })
        },
      },
    )

  const running = data?.running
  return {
    run,
    steps,
    running,
    checking: !!checking,
    busy: action.isPending || !!task || !!checking || !!running,
    error: action.error,
    /** Shows a task's output, e.g. one started elsewhere. */
    show: (id: string, title: string, since?: number) => setTask({ id, title, since }),
    taskId: task?.id,
    dialog: (
      <TaskDialog
        taskId={task?.id ?? null}
        title={task?.title ?? ''}
        since={task?.since}
        onClose={() => setTask(null)}
        onDone={() => {
          refresh()
          refreshStack()
        }}
      />
    ),
  }
}
