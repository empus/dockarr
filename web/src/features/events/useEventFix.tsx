import { useState } from 'react'
import type { StackEvent } from '../../api/events'
import { useRole } from '../../api/useRole'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { useStepAction } from '../setup/useStepAction'
import { stepConfig } from '../setup/steps'
import styles from './EventList.module.css'

/**
 * Fixes a failed check's event with the Settings step action its check
 * offers: first a dialog with what it would change, then the action's
 * output. Only admins run step actions.
 */
export function useEventFix() {
  const { canAdmin } = useRole()
  const step = useStepAction()
  const [fixing, setFixing] = useState<StackEvent>()
  const fix = fixing?.fix
  const action = fix?.step ? stepConfig[fix.step]?.actions.find((a) => a.action === fix.action) : undefined
  const stepTitle = step.steps.find((s) => s.id === fix?.step)?.title ?? fix?.step
  const what = fixing?.message.split(': ')[1] ?? 'this'
  return {
    can: (e: StackEvent) => canAdmin && e.open && !!e.fix?.step && !!e.fix.action,
    busy: step.busy,
    open: setFixing,
    dialog: (
      <>
        <ConfirmDialog
          open={!!fixing}
          title={`Fix ${what}?`}
          confirmLabel="Fix"
          onConfirm={() => fix?.step && fix.action && step.run(fix.step, fix.action)}
          onClose={() => setFixing(undefined)}
        >
          {fix?.changes?.length ? (
            <>
              <p>What changes:</p>
              <ul className={styles.changes}>
                {fix.changes.map((c) => (
                  <li key={c}>{c}</li>
                ))}
              </ul>
            </>
          ) : (
            <p>{fixing?.message}</p>
          )}
          <p>
            Runs <strong>{action?.label ?? fix?.action}</strong> in Settings → {stepTitle}, then checks again.{' '}
            {action?.confirm}
          </p>
        </ConfirmDialog>
        {step.error && (
          <Notice tone="err">
            <p>{step.error.message}</p>
          </Notice>
        )}
        {step.dialog}
      </>
    ),
  }
}
