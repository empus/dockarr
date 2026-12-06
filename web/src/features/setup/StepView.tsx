import { useState } from 'react'
import type { SetupInput, SetupStep } from '../../api/setup'
import { useAppPorts, useSaveGlobal, useSaveService, type StackView } from '../../api/stack'
import { Button, buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { appUrl } from '../../lib/appUrl'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { useHotkeys } from '../../lib/hotkeys'
import { SettingsForm } from '../stack/SettingsForm'
import { CheckList } from './CheckList'
import { IndexersPanel } from './IndexersPanel'
import { NasMountForm } from './NasMountForm'
import { stepConfig, type StepAction } from './steps'
import { VpnStatus } from './VpnStatus'
import styles from './SetupPage.module.css'

/** One wizard step: what it does, its settings, its actions and its checks. */
export function StepView({
  step,
  stack,
  mac,
  busy,
  checking,
  onRun,
  onContinue,
  onBack,
  last,
}: {
  step: SetupStep
  stack: StackView
  /** dockarr runs natively on a Mac, so the share is mounted into /Volumes. */
  mac: boolean
  busy: boolean
  checking: boolean
  onRun: (action: string, input?: SetupInput) => void
  onContinue?: () => void
  onBack?: () => void
  /** The wizard's last step: continuing finishes setup. */
  last?: boolean
}) {
  const cfg = stepConfig[step.id] ?? { intro: '', actions: [] }
  const saveGlobal = useSaveGlobal()
  const saveService = useSaveService()
  const [confirm, setConfirm] = useState<StepAction | null>(null)
  const ports = useAppPorts()
  const links = (cfg.links ?? []).flatMap((id) => {
    const svc = stack.services.find((s) => s.id === id)
    return svc && ports[id] ? [{ name: svc.name, url: appUrl(ports[id]) }] : []
  })

  const failing = step.checks.filter((c) => c.status === 'fail')
  const canContinue = !!step.checkedAt && failing.length === 0 && !checking
  const wanted = new Set(
    step.checks
      .filter((c) => c.status === 'fail' || c.status === 'warn')
      .map((c) => c.fix)
      .filter(Boolean),
  )
  const needsMount = failing.some((c) => c.fix === 'mount')
  const actions = cfg.actions.filter((a) => !a.onlyAsFix || wanted.has(a.action))
  const recheck = () => onRun('check')
  const trigger = (a: StepAction) => (a.confirm ? setConfirm(a) : onRun(a.action))

  useHotkeys([
    { keys: 'c', label: 'Run checks', group: 'Setup', run: () => !busy && onRun('check') },
    ...actions.map((a) => ({ keys: a.keys, label: a.label, group: 'Setup', run: () => !busy && trigger(a) })),
    ...(onContinue ? [{ keys: 'n', label: 'Continue', group: 'Setup', run: () => canContinue && onContinue() }] : []),
  ])

  const svc = cfg.service && stack.services.find((s) => s.id === cfg.service?.id)
  const globals = cfg.global?.flatMap((k) => stack.global.filter((s) => s.key === k)) ?? []
  const settings = [
    ...globals,
    ...(cfg.service?.keys.flatMap((k) => svc?.settings.filter((s) => s.key === k) ?? []) ?? []),
  ]
  const saveSettings = async (values: Record<string, string>) => {
    const isGlobal = (k: string) => globals.some((s) => s.key === k)
    const pick = (global: boolean) => Object.fromEntries(Object.entries(values).filter(([k]) => isGlobal(k) === global))
    const shared = pick(true)
    const own = pick(false)
    try {
      if (Object.keys(shared).length) await saveGlobal.mutateAsync(shared)
      if (svc && Object.keys(own).length) await saveService.mutateAsync({ id: svc.id, values: own })
    } catch {
      return // the form shows the mutation's error
    }
    onRun('check')
  }

  return (
    <section className={styles.step} aria-labelledby="step-title">
      <h2 id="step-title" className={styles.title}>
        {step.title}
      </h2>
      <p className={styles.intro}>{cfg.intro}</p>
      {cfg.points && (
        <ul className={styles.points}>
          {cfg.points.map(([lead, rest]) => (
            <li key={lead}>
              <strong>{lead}</strong> {rest}
            </li>
          ))}
        </ul>
      )}

      {settings.length > 0 && (
        <SettingsForm
          settings={settings}
          saving={saveGlobal.isPending || saveService.isPending}
          error={(saveGlobal.error ?? saveService.error)?.message}
          onSave={saveSettings}
        />
      )}

      {needsMount && (
        <NasMountForm
          target={stack.global.find((s) => s.key === 'data_dir')?.value ?? '/data'}
          mac={mac}
          busy={busy}
          onMount={(input) => onRun('mount', input)}
        />
      )}

      <div className={styles.row}>
        <Button shortcut="c" onClick={() => onRun('check')} disabled={busy}>
          {checking ? 'Checking…' : 'Run checks'}
        </Button>
        {actions.map((a) => (
          <Button
            key={a.action}
            variant={wanted.has(a.action) ? 'primary' : 'default'}
            shortcut={a.keys}
            onClick={() => trigger(a)}
            disabled={busy}
          >
            {a.label}
          </Button>
        ))}
      </div>

      {cfg.panel === 'indexers' && (
        <IndexersPanel
          torrent={!!stack.services.find((s) => s.id === 'qbittorrent')?.enabled}
          usenet={!!stack.services.find((s) => s.id === 'sabnzbd')?.enabled}
          onChange={recheck}
        />
      )}
      {cfg.panel === 'vpn' && <VpnStatus busy={busy} onChange={recheck} />}

      {links.length > 0 && (
        <nav className={styles.row} aria-label="Open the apps">
          {links.map((l) => (
            <a key={l.name} className={buttonClass('ghost')} href={l.url} target="_blank" rel="noreferrer">
              Open {l.name} <Icon name="external" size={14} />
            </a>
          ))}
        </nav>
      )}

      {step.checks.length > 0 ? (
        <CheckList checks={step.checks} />
      ) : (
        <p className="muted">{checking ? 'Checking…' : 'Not checked yet.'}</p>
      )}
      {step.checkedAt && <p className={styles.when}>Checked {new Date(step.checkedAt).toLocaleTimeString()}</p>}

      <div className={styles.footer}>
        {onBack && (
          <Button variant="ghost" onClick={onBack}>
            Back
          </Button>
        )}
        {onContinue && (
          <Button variant="primary" shortcut="n" onClick={onContinue} disabled={!canContinue}>
            {last ? 'Finish setup' : step.done ? 'Next step' : 'Continue'}
          </Button>
        )}
        {!canContinue && step.checkedAt && failing.length > 0 && (
          <span className="muted">Fix the failed checks to continue.</span>
        )}
      </div>

      <ConfirmDialog
        open={confirm !== null}
        title={confirm?.label ?? ''}
        confirmLabel={confirm?.label ?? ''}
        onConfirm={() => confirm && onRun(confirm.action)}
        onClose={() => setConfirm(null)}
      >
        <p className="muted">{confirm?.confirm}</p>
      </ConfirmDialog>
    </section>
  )
}
