import { Link } from '@tanstack/react-router'
import type { SetupInput } from '../../api/setup'
import type { ServiceView, StackView } from '../../api/stack'
import { Notice } from '../../components/ui/Notice'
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
 * The Settings section that sets up a service, on its own page and the Stack
 * page: the section's live panel (the VPN's status, the indexers, the Plex
 * sign-in), its actions and its checks (this service's, when the section has
 * any), with a link to the whole section. Its shortcuts stay off, so it
 * doesn't take over the page's keys. The Domain section has its own DNS panel.
 */
export function StepTools({ svc, stack }: { svc: ServiceView; stack: StackView }) {
  const id = serviceStep[svc.id]
  const action = useStepAction()
  const step = action.steps.find((s) => s.id === id)
  if (!id || id === 'domain' || !step || !svc.enabled) return null

  const cfg = stepConfig[id]
  const run = (act: string, input?: SetupInput) => action.run(id, act, input)
  const recheck = () => run('check')
  const on = (sid: string) => !!stack.services.find((s) => s.id === sid)?.enabled
  const failing = step.checks.some((c) => c.status === 'fail')
  // Fixes this service's checks ask for, when the step has any of its own
  // (e.g. only Radarr's on Radarr's page); else the whole step's.
  const own = step.checks.filter((c) => c.id === svc.id || c.id.startsWith(svc.id + '.'))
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
      only={svc.id}
    />
  )

  return (
    <Panel title={`Settings · ${step.title}`}>
      <div className={styles.tools}>
        {action.running && !action.taskId && (
          <p className="muted">Another setup task is running; these actions wait until it finishes.</p>
        )}
        {cfg.panel === 'vpn' && <VpnStatus busy={action.busy} onChange={recheck} />}
        {cfg.panel === 'vpn' && <VpnRouting stack={stack} />}
        {cfg.panel === 'indexers' && (
          <IndexersPanel torrent={on('qbittorrent')} usenet={on('sabnzbd')} onChange={recheck} hotkeys={false} />
        )}
        {cfg.panel === 'livetv' && <LiveTvPanel stack={stack} onChange={recheck} only={svc.id} hotkeys={false} />}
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
          <Notice tone="err">
            <p>{action.error.message}</p>
          </Notice>
        )}
        <p className={styles.more}>
          The whole section, with its settings and what each action does, is in{' '}
          <Link to="/settings" search={{ step: id }}>
            Settings → {step.title}
          </Link>
          .
        </p>
      </div>
      {action.dialog}
    </Panel>
  )
}
