import { useState } from 'react'
import type { StackEvent } from '../../api/events'
import { useRole } from '../../api/useRole'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Notice } from '../../components/ui/Notice'
import { useStepAction } from '../setup/useStepAction'
import styles from './EventList.module.css'

/**
 * Fixes a failed check's event: in that one app, it changes just what the
 * check found wrong and has a repair for, nothing else. A dialog lists the
 * changes first; then the repair's output shows, and the app is checked
 * again. Only admins run it.
 */
export function useEventFix() {
  const { canAdmin } = useRole()
  const step = useStepAction()
  const [fixing, setFixing] = useState<StackEvent>()
  const fix = fixing?.fix
  const what = fixing?.message.split(': ')[1] ?? 'it'
  return {
    can: (e: StackEvent) => canAdmin && e.open && !!e.fix?.step && !!e.fix.app && !!e.fix.repairs?.length,
    busy: step.busy,
    open: setFixing,
    dialog: (
      <>
        <ConfirmDialog
          open={!!fixing}
          title={`Fix ${what}?`}
          confirmLabel="Fix"
          onConfirm={() =>
            fix?.step && fix.app && step.run(fix.step, 'repair', { app: fix.app, repairs: fix.repairs ?? [] })
          }
          onClose={() => setFixing(undefined)}
        >
          <p>In {what}, it changes only:</p>
          <ul className={styles.changes}>
            {fix?.changes?.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
          <p>Nothing else in {what} or any other app changes. Then dockarr checks it again.</p>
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
