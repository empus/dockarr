import { Link } from '@tanstack/react-router'
import type { SetupInput } from '../../api/setup'
import type { ServiceView, StackView } from '../../api/stack'
import { Panel } from '../../components/ui/Panel'
import { Stages } from '../../components/ui/Stages'
import { IndexersPanel } from './IndexersPanel'
import { LiveTvPanel } from './LiveTvPanel'
import { PlexPanel } from './PlexPanel'
import { StepChecks } from './StepChecks'
import { serviceStep } from './serviceStep'
import { stepConfig } from './steps'
import { useStepAction } from './useStepAction'
import { VpnRouting } from '../stack/VpnRouting'
import { VpnStatus } from './VpnStatus'
import styles from './StepTools.module.css'

/**
 * A Setup step's tools outside Setup: for a service on its own page and the
 * Stack page, or for a group of shared settings. The step's live panel (the
 * VPN's status, the indexers, the Plex sign-in), its actions and its checks
 * (only svc's, when the step has any of its own), with a link to the whole
 * step. Its shortcuts stay off, so it doesn't take over the page's keys. The
 * Domain step has its own DNS panel.
 */
export function StepTools({ svc, stepId, stack }: { svc?: ServiceView; stepId?: string; stack: StackView }) {
  const id = stepId ?? (svc ? serviceStep[svc.id] : undefined)
  const action = useStepAction()
  const step = action.steps.find((s) => s.id === id)
  if (!id || id === 'domain' || !step || (svc && !svc.enabled) || step.skipped) return null

  const cfg = stepConfig[id]
  const run = (act: string, input?: SetupInput) => action.run(id, act, input)
  const recheck = () => run('check')
  const on = (sid: string) => !!stack.services.find((s) => s.id === sid)?.enabled
  const failing = step.checks.some((c) => c.status === 'fail')
  // Fixes this service's checks ask for, when the step has any of its own
  // (e.g. only Radarr's on Radarr's page); else the whole step's.
  const own = svc ? step.checks.filter((c) => c.id === svc.id || c.id.startsWith(svc.id + '.')) : []
  const wanted = new Set((own.length ? own : step.checks).filter((c) => c.status !== 'ok').map((c) => c.fix))
  const actions = cfg.panel === 'plex' ? [] : cfg.actions.filter((a) => !a.onlyAsFix || wanted.has(a.action))
  const checks = (
    <StepChecks
      step={step}
      actions={actions}
      main={actions.find((a) => wanted.has(a.action))}
      busy={action.busy}
      checking={action.checking}
      onRun={run}
      hotkeys={false}
      only={svc?.id}
    />
  )

  return (
    <Panel title={`Setup · ${step.title}`}>
      <div className={styles.tools}>
        {action.running && !action.taskId && (
          <p className="muted">Another setup task is running; these actions wait until it finishes.</p>
        )}
        {cfg.panel === 'vpn' && <VpnStatus busy={action.busy} onChange={recheck} />}
        {cfg.panel === 'vpn' && <VpnRouting stack={stack} />}
        {cfg.panel === 'indexers' && (
          <IndexersPanel torrent={on('qbittorrent')} usenet={on('sabnzbd')} onChange={recheck} hotkeys={false} />
        )}
        {cfg.panel === 'livetv' && svc && (
          <LiveTvPanel stack={stack} onChange={recheck} only={svc.id} hotkeys={false} />
        )}
        {cfg.panel === 'plex' ? (
          <Stages>
            <PlexPanel
              busy={action.busy}
              stamp={step.checkedAt}
              done={!!step.checkedAt && !failing}
              onRun={run}
              hotkeys={false}
            >
              {checks}
            </PlexPanel>
          </Stages>
        ) : (
          checks
        )}
        {action.error && (
          <p role="alert" className="error">
            {action.error.message}
          </p>
        )}
        <p className={styles.more}>
          The whole step, with its settings and what each action does, is in{' '}
          <Link to="/setup" search={{ step: id }}>
            Setup → {step.title}
          </Link>
          .
        </p>
      </div>
      {action.dialog}
    </Panel>
  )
}
