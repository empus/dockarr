import { useState } from 'react'
import type { SetupCheck, SetupInput, SetupStep } from '../../api/setup'
import { useRole } from '../../api/useRole'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { CheckList } from './CheckList'
import type { StepAction } from './stepTypes'
import styles from './SettingsPage.module.css'

/**
 * A step's action buttons, Run checks, and its latest check results: in
 * the Settings page and on the apps' pages. Actions with a confirm ask
 * first. main is shown in orange (or Run checks, with checkFirst).
 * Shortcuts are registered only with hotkeys, so an embedded copy doesn't
 * take over its page's keys.
 */
export function StepChecks({
  step,
  actions: all,
  main,
  checkFirst,
  busy,
  checking,
  onRun,
  hotkeys = true,
  only,
}: {
  step: SetupStep
  actions: StepAction[]
  main?: StepAction
  checkFirst?: boolean
  busy: boolean
  checking: boolean
  onRun: (action: string, input?: SetupInput) => void
  hotkeys?: boolean
  /** Show only this service's checks, when the step has any. */
  only?: string
}) {
  const [confirm, setConfirm] = useState<StepAction | null>(null)
  const { canOperate, canAdmin } = useRole()
  const actions = canAdmin ? all : [] // operators may run the checks; only admins act
  const trigger = (a: StepAction) => (a.confirm ? setConfirm(a) : onRun(a.action))
  const recheck = () => onRun('check')
  const keys = (k: string) => (hotkeys ? k : undefined)
  useHotkeys(
    hotkeys
      ? [
          ...(canOperate ? [{ keys: 'c', label: 'Run checks', group: 'Settings', run: () => !busy && recheck() }] : []),
          ...actions.map((a) => ({ keys: a.keys, label: a.label, group: 'Settings', run: () => !busy && trigger(a) })),
        ]
      : [],
  )

  // A check's fix, next to it: the step's action it asks for.
  const fixFor = (c: SetupCheck) => {
    const a = actions.find((x) => x.action === c.fix)
    return (
      a && (
        <Button size="sm" shortcut={keys(a.keys)} onClick={() => trigger(a)} disabled={busy}>
          {a.label}
        </Button>
      )
    )
  }

  const own = only ? step.checks.filter((c) => c.id === only || c.id.startsWith(only + '.')) : []
  const checks = own.length ? own : step.checks
  return (
    <>
      {(actions.length > 0 || canOperate) && (
        <div className={styles.row}>
          {actions.map((a) => (
            <Button
              key={a.action}
              variant={a === main ? 'primary' : 'default'}
              shortcut={keys(a.keys)}
              onClick={() => trigger(a)}
              disabled={busy}
            >
              {a.label}
            </Button>
          ))}
          {canOperate && (
            <Button variant={checkFirst ? 'primary' : 'default'} shortcut={keys('c')} onClick={recheck} disabled={busy}>
              {checking ? 'Checking…' : 'Run checks'}
            </Button>
          )}
        </div>
      )}
      {checks.length > 0 ? (
        <CheckList checks={checks} fix={fixFor} />
      ) : (
        <p className="muted">{checking ? 'Checking…' : 'Not checked yet.'}</p>
      )}
      {step.checkedAt && <p className={styles.when}>Checked {new Date(step.checkedAt).toLocaleTimeString()}</p>}
      <ConfirmDialog
        open={confirm !== null}
        title={confirm?.label ?? ''}
        confirmLabel={confirm?.label ?? ''}
        onConfirm={() => confirm && onRun(confirm.action)}
        onClose={() => setConfirm(null)}
      >
        <p className="muted">{confirm?.confirm}</p>
      </ConfirmDialog>
    </>
  )
}
