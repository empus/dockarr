import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import type { SetupInput, SetupStep } from '../../api/setup'
import { useAppPorts, useSaveGlobal, useSaveService, type ServiceView, type StackView } from '../../api/stack'
import { Button, buttonClass } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Stage, Stages, stageStates } from '../../components/ui/Stages'
import { appUrl } from '../../lib/appUrl'
import { useHotkeys } from '../../lib/hotkeys'
import { SettingsForm } from '../stack/SettingsForm'
import { filled, savedValues, visible } from '../stack/settings'
import { VpnProviderNote } from '../stack/VpnProviderNote'
import { VpnRouting } from '../stack/VpnRouting'
import { DomainPanel } from './DomainPanel'
import { IndexersPanel } from './IndexersPanel'
import { IrcSummary } from '../irc/IrcSummary'
import { LiveTvPanel } from './LiveTvPanel'
import { NasMountForm } from './NasMountForm'
import { PlexPanel } from './PlexPanel'
import { ServicesPanel } from './ServicesPanel'
import { StepChecks } from './StepChecks'
import { stepConfig } from './steps'
import { VpnStatus } from './VpnStatus'
import styles from './SettingsPage.module.css'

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
  const recheck = () => onRun('check')

  const domain = stack.global.find((s) => s.key === 'domain')?.value || 'your domain'
  // Each form's settings: shared ones, then its service's (the step's, or
  // its own, shown only while that service is on).
  const forms = (cfg.forms ?? [])
    .map((f) => {
      const id = f.service ?? cfg.service
      const svc = id ? stack.services.find((s) => s.id === id) : undefined
      return {
        ...f,
        svc,
        saved: savedValues(svc?.settings ?? stack.global),
        settings: [
          ...(f.global ?? []).flatMap((k) => stack.global.filter((s) => s.key === k)),
          ...(f.keys ?? []).flatMap((k) => svc?.settings.filter((s) => s.key === k) ?? []),
        ],
      }
    })
    .filter((f) => (!f.service || f.svc?.enabled) && f.settings.some((s) => visible(s, f.saved)))
  const saveSettings = async (svc: ServiceView | undefined, values: Record<string, string>) => {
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
  const panelStage = ['services', 'indexers', 'vpn', 'livetv', 'irc'].includes(cfg.panel ?? '')
  const panelFirst = panelStage && !cfg.panelLast
  const panelLast = panelStage && !!cfg.panelLast
  const done = [
    ...forms.map(
      (f) =>
        (!f.mount || !needsMount) &&
        f.settings.filter((s) => visible(s, f.saved) && (f.needed || s.required)).every(filled),
    ),
    ...(panelFirst ? [cfg.panel !== 'indexers' || canContinue] : []),
    ...(ownsActions ? [] : [canContinue]),
    ...(panelLast ? [canContinue] : []),
  ]
  const states = stageStates(done)
  const formsDone = done.slice(0, forms.length).every(Boolean)
  const finalState = states[states.length - 1 - (panelLast ? 1 : 0)]
  const panelState = panelLast ? states[states.length - 1] : states[forms.length]
  const mounted = step.checks.find((c) => c.id === 'mount')
  const dataDir = stack.global.find((s) => s.key === 'data_dir')?.value ?? '/data'
  // Media on this machine: nothing is mounted, so there's no share to describe.
  const localMedia = stack.global.find((s) => s.key === 'media_storage')?.value === 'local'
  const smb = stack.global.find((s) => s.key === 'media_protocol')?.value === 'smb'

  // The one thing to do next, shown in orange: the action a check asks for
  // (a warning's too, though it doesn't stop the step), or the main action
  // until it has worked, or else running the checks.
  const fix = actions.find((a) => wanted.has(a.action))
  const main = fix ?? (finalState === 'done' || (step.checkedAt && failing.length === 0) ? undefined : actions[0])
  const checkFirst = !ownsActions && finalState !== 'done' && !main

  useHotkeys(
    onContinue ? [{ keys: 'n', label: 'Continue', group: 'Settings', run: () => canContinue && onContinue() }] : [],
  )

  const results: ReactNode = (
    <>
      {cfg.panel === 'vpn' && <VpnStatus busy={busy} onChange={recheck} />}
      <StepChecks
        step={step}
        actions={actions}
        main={main}
        checkFirst={checkFirst}
        busy={busy}
        checking={checking}
        onRun={onRun}
      />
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
      <p className={styles.intro}>
        {cfg.intro}
        {cfg.page && ' '}
        {cfg.page && (
          <Link to={cfg.page.to} className={styles.pageLink}>
            See it on {cfg.page.label}
          </Link>
        )}
      </p>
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
            {f.mount && !localMedia && <ShareSource check={mounted} dir={dataDir} />}
            <SettingsForm
              settings={f.settings}
              all={f.svc?.settings ?? stack.global}
              saving={saveGlobal.isPending || saveService.isPending}
              error={(saveGlobal.error ?? saveService.error)?.message}
              onSave={(values) => saveSettings(f.svc, values)}
              note={
                f.keys?.includes('vpn_provider')
                  ? (values) => <VpnProviderNote providers={stack.vpnProviders} values={values} />
                  : undefined
              }
            />
            {f.mount && needsMount && (
              <NasMountForm
                target={dataDir}
                mac={mac}
                smb={smb}
                busy={busy}
                onMount={(input) => onRun('mount', input)}
              />
            )}
          </Stage>
        ))}

        {panelFirst && (
          <Stage title={cfg.panelTitle} state={panelState}>
            {cfg.panel === 'services' && <ServicesPanel stack={stack} onChange={recheck} />}
            {cfg.panel === 'vpn' && <VpnRouting stack={stack} />}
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

        {panelLast && (
          <Stage title={cfg.panelTitle} state={panelState}>
            {cfg.panel === 'livetv' && <LiveTvPanel stack={stack} onChange={recheck} />}
            {cfg.panel === 'irc' && <IrcSummary offerSetup />}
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
            variant={canContinue && !fix ? 'primary' : 'default'}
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
    </section>
  )
}

/** Where the share at dir comes from, as its mount check found it. */
function ShareSource({ check, dir }: { check?: SetupStep['checks'][number]; dir: string }) {
  if (!check || check.status === 'fail' || check.status === 'skip') return null
  return (
    <p className={styles.mounted}>
      {check.status === 'ok' ? 'Mounted from ' : 'Not a network share: '}
      <span className="mono">{check.detail}</span> at <span className="mono">{dir}</span>.{' '}
      <span className="muted">
        To use another share, or switch between NFS and SMB, unmount this one first (and remove it from /etc/fstab, or
        its launch daemon on a Mac); this step then offers to mount the new one. dockarr never unmounts a share itself.
      </span>
    </p>
  )
}
