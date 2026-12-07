import { useState, type ReactNode } from 'react'
import type { SetupInput, SetupStep } from '../../api/setup'
import { useAppPorts, useSaveGlobal, useSaveService, type SettingView, type StackView } from '../../api/stack'
import { Button, buttonClass } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { Icon } from '../../components/ui/Icon'
import { Stage, Stages, stageStates } from '../../components/ui/Stages'
import { appUrl } from '../../lib/appUrl'
import { useHotkeys } from '../../lib/hotkeys'
import { SettingsForm } from '../stack/SettingsForm'
import { CheckList } from './CheckList'
import { DomainPanel } from './DomainPanel'
import { IndexersPanel } from './IndexersPanel'
import { NasMountForm } from './NasMountForm'
import { PlexPanel } from './PlexPanel'
import { ServicesPanel } from './ServicesPanel'
import { stepConfig, type StepAction } from './steps'
import { VpnStatus } from './VpnStatus'
import styles from './SetupPage.module.css'

/** A setting counts as filled in once it has a value (a secret once saved). */
const filled = (s: SettingView) => s.type === 'bool' || !!s.generate || (s.type === 'secret' ? s.isSet : s.value !== '')

/**
 * One wizard step as numbered stages: the settings to fill in, any
 * step-specific panel, then its actions and checks. The first stage that
 * isn't done is highlighted, and the one thing to do next is the only
 * primary button.
 */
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
  const canContinue = step.skipped || (!!step.checkedAt && failing.length === 0 && !checking)
  const wanted = new Set(
    step.checks
      .filter((c) => c.status === 'fail' || c.status === 'warn')
      .map((c) => c.fix)
      .filter(Boolean),
  )
  const needsMount = failing.some((c) => c.fix === 'mount')
  const ownsActions = cfg.panel === 'plex' || cfg.panel === 'domain' // these panels show their own buttons
  const actions = ownsActions ? [] : cfg.actions.filter((a) => !a.onlyAsFix || wanted.has(a.action))
  const trigger = (a: StepAction) => (a.confirm ? setConfirm(a) : onRun(a.action))
  const recheck = () => onRun('check')

  const svc = cfg.service ? stack.services.find((s) => s.id === cfg.service) : undefined
  const domain = stack.global.find((s) => s.key === 'domain')?.value || 'your domain'
  const forms = (cfg.forms ?? [])
    .map((f) => ({
      ...f,
      settings: [
        ...(f.global ?? []).flatMap((k) => stack.global.filter((s) => s.key === k)),
        ...(f.keys ?? []).flatMap((k) => svc?.settings.filter((s) => s.key === k) ?? []),
      ],
    }))
    .filter((f) => f.settings.length > 0)
  const saveSettings = async (values: Record<string, string>) => {
    const isGlobal = (k: string) => stack.global.some((s) => s.key === k)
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

  // Stages in order, each with whether it's done.
  const panelStage = cfg.panel === 'services' || cfg.panel === 'indexers'
  const done = [
    ...forms.map((f) => f.settings.filter((s) => f.needed || s.required).every(filled)),
    ...(needsMount ? [false] : []),
    ...(panelStage ? [cfg.panel === 'services' || canContinue] : []),
    ...(ownsActions ? [] : [canContinue]),
  ]
  const states = stageStates(done)
  const formsDone = done.slice(0, forms.length).every(Boolean)
  const finalState = states[states.length - 1]
  const mountState = states[forms.length]

  // The one thing to do next, shown in orange until the step is done: the
  // action a check asks for, or the main action until it has worked, or
  // else running the checks.
  const main =
    finalState === 'done'
      ? undefined
      : (actions.find((a) => wanted.has(a.action)) ?? (step.checkedAt && failing.length === 0 ? undefined : actions[0]))
  const checkFirst = !ownsActions && finalState !== 'done' && !main

  useHotkeys([
    { keys: 'c', label: 'Run checks', group: 'Setup', run: () => !busy && recheck() },
    ...actions.map((a) => ({ keys: a.keys, label: a.label, group: 'Setup', run: () => !busy && trigger(a) })),
    ...(onContinue ? [{ keys: 'n', label: 'Continue', group: 'Setup', run: () => canContinue && onContinue() }] : []),
  ])

  const results: ReactNode = (
    <>
      {cfg.panel === 'vpn' && <VpnStatus busy={busy} onChange={recheck} />}
      <div className={styles.row}>
        {actions.map((a) => (
          <Button
            key={a.action}
            variant={a === main ? 'primary' : 'default'}
            shortcut={a.keys}
            onClick={() => trigger(a)}
            disabled={busy}
          >
            {a.label}
          </Button>
        ))}
        <Button variant={checkFirst ? 'primary' : 'default'} shortcut="c" onClick={recheck} disabled={busy}>
          {checking ? 'Checking…' : 'Run checks'}
        </Button>
      </div>
      {step.checks.length > 0 ? (
        <CheckList checks={step.checks} />
      ) : (
        <p className="muted">{checking ? 'Checking…' : 'Not checked yet.'}</p>
      )}
      {step.checkedAt && <p className={styles.when}>Checked {new Date(step.checkedAt).toLocaleTimeString()}</p>}
      {links.length > 0 && (
        <nav className={styles.row} aria-label="Open the apps">
          {links.map((l) => (
            <a key={l.name} className={buttonClass()} href={l.url} target="_blank" rel="noreferrer">
              Open {l.name} <Icon name="external" size={14} />
            </a>
          ))}
        </nav>
      )}
    </>
  )

  return (
    <section className={styles.step} aria-labelledby="step-title">
      <h2 id="step-title" className={styles.title}>
        {step.title}
      </h2>
      <p className={styles.intro}>{cfg.intro}</p>
      {step.skipped && (
        <p className={styles.skipped}>
          Skipped: none of the services this step sets up is turned on. Turn them on in the Services step to use it.
        </p>
      )}
      {cfg.points && (
        <ul className={styles.points}>
          {cfg.points.map(([lead, rest]) => (
            <li key={lead}>
              <strong>{lead}</strong> {rest}
            </li>
          ))}
        </ul>
      )}

      <Stages>
        {forms.map((f, i) => (
          <Stage key={f.title} title={f.title} state={states[i]}>
            {f.steps && (
              <ol className={styles.howto}>
                {f.steps.map((t) => (
                  <li key={t}>{t.replaceAll('{domain}', domain)}</li>
                ))}
              </ol>
            )}
            {f.links && (
              <div className={styles.row}>
                {f.links.map((l, j) => (
                  <a
                    key={l.url}
                    className={buttonClass(j > 0 ? 'ghost' : states[i] === 'current' ? 'primary' : 'default')}
                    href={l.url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {l.label} <Icon name="external" size={14} />
                  </a>
                ))}
              </div>
            )}
            <SettingsForm
              settings={f.settings}
              saving={saveGlobal.isPending || saveService.isPending}
              error={(saveGlobal.error ?? saveService.error)?.message}
              onSave={saveSettings}
            />
          </Stage>
        ))}

        {needsMount && (
          <Stage title="Mount the share" state={mountState}>
            <NasMountForm
              target={stack.global.find((s) => s.key === 'data_dir')?.value ?? '/data'}
              mac={mac}
              busy={busy}
              onMount={(input) => onRun('mount', input)}
            />
          </Stage>
        )}

        {panelStage && (
          <Stage title={cfg.panelTitle} state={states[forms.length + (needsMount ? 1 : 0)]}>
            {cfg.panel === 'services' && <ServicesPanel stack={stack} onChange={recheck} />}
            {cfg.panel === 'indexers' && (
              <IndexersPanel
                torrent={!!stack.services.find((s) => s.id === 'qbittorrent')?.enabled}
                usenet={!!stack.services.find((s) => s.id === 'sabnzbd')?.enabled}
                onChange={recheck}
              />
            )}
          </Stage>
        )}

        {cfg.panel === 'plex' ? (
          <PlexPanel busy={busy} stamp={step.checkedAt} done={canContinue} onRun={onRun}>
            {results}
          </PlexPanel>
        ) : cfg.panel === 'domain' ? (
          <DomainPanel
            stack={stack}
            step={step}
            ready={formsDone}
            done={canContinue}
            busy={busy}
            onRun={onRun}
            onChange={recheck}
          >
            {results}
          </DomainPanel>
        ) : (
          <Stage title={cfg.finish ?? actions[0]?.label ?? 'Check'} state={finalState}>
            {results}
          </Stage>
        )}
      </Stages>

      <div className={styles.footer}>
        {onBack && (
          <Button variant="ghost" onClick={onBack}>
            Back
          </Button>
        )}
        {onContinue && (
          <Button
            variant={canContinue ? 'primary' : 'default'}
            shortcut="n"
            onClick={onContinue}
            disabled={!canContinue}
          >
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
