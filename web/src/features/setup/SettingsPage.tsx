import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'
import { useSetStepDone, useSetup, type SetupInput, type SetupRunning, type SetupStep } from '../../api/setup'
import { useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Led, type Tone } from '../../components/ui/Led'
import { Menu } from '../../components/ui/Menu'
import { Notice } from '../../components/ui/Notice'
import { formatElapsed, useElapsed } from '../../lib/useElapsed'
import { describeTask as describe, useStepAction } from './useStepAction'
import { sectionsOf } from './sections'
import { StepView } from './StepView'
import { useRole } from '../../api/useRole'
import { RoleNote } from '../../components/ui/RoleNote'
import styles from './SettingsPage.module.css'

/** Shows the settings task in progress, wherever it was started, with a way to watch it. */
function RunningBanner({ running, steps, onShow }: { running: SetupRunning; steps: SetupStep[]; onShow: () => void }) {
  const seconds = useElapsed(Date.parse(running.since))
  return (
    <div className={styles.running} role="status">
      <span className={styles.spinner} aria-hidden="true" />
      <span>
        {describe(running, steps)}… <span className={styles.elapsed}>{formatElapsed(seconds)}</span>
      </span>
      <span className="muted">Other actions wait until it finishes.</span>
      {running.taskId && (
        <Button size="sm" onClick={onShow}>
          Show output
        </Button>
      )}
    </div>
  )
}

const status = (s: SetupStep) => (s.skipped ? 'off' : s.done ? 'done' : 'not done')

function tone(s: SetupStep): Tone {
  if (s.skipped) return 'off'
  if (s.checks.some((c) => c.status === 'fail')) return 'err'
  if (s.done) return 'ok'
  return s.checkedAt ? 'warn' : 'off'
}

/** A step that needs you: not set up yet, or failing its checks. */
const problem = (s: SetupStep) => !s.skipped && (!s.done || s.checks.some((c) => c.status === 'fail'))

/**
 * Every setting, by section. Until setup is complete (or with ?guided) it's a
 * guided walk through the steps in order; after that, a list of sections
 * that opens on the first one needing you. Each section checks the real host
 * and stack and can fix what it finds.
 */
export function SettingsPage() {
  const { data, error } = useSetup()
  const { data: stack, error: stackError } = useStack()
  const { step: wanted, guided: guidedAgain } = useSearch({ from: '/settings' })
  const navigate = useNavigate({ from: '/settings' })
  const action = useStepAction()
  const setDone = useSetStepDone()
  const { canOperate, canAdmin } = useRole()

  const steps = data?.steps ?? []
  const guided = !data?.complete || !!guidedAgain
  const active = steps.filter((s) => !s.skipped)
  const current =
    steps.find((s) => s.id === wanted) ??
    (guided
      ? (active.find((s) => !s.done) ?? active[active.length - 1])
      : (steps.find(problem) ?? steps.find((s) => s.id === 'nas') ?? steps[0]))
  const index = current ? steps.indexOf(current) : 0
  const running = data?.running
  const busy = action.busy
  const run = (step: SetupStep, act: string, input?: SetupInput) => action.run(step.id, act, input)

  // Check each step once, the first time it's shown without results.
  const autoChecked = useRef(new Set<string>())
  useEffect(() => {
    if (!current || current.skipped || current.checkedAt || busy || autoChecked.current.has(current.id)) return
    autoChecked.current.add(current.id)
    run(current, 'check')
  })

  if (error || stackError) return <p className="muted">{(error ?? stackError)?.message}</p>
  if (!data || !stack || !current) return <p className="muted">Loading…</p>

  const go = (id: string) => navigate({ search: { step: id, ...(guidedAgain ? { guided: true } : {}) } })
  // Back and Continue pass over skipped steps.
  const next = steps.slice(index + 1).find((s) => !s.skipped)
  const prev = steps.slice(0, index).findLast((s) => !s.skipped)
  const position = active.indexOf(current) + 1
  const finish = () => (guidedAgain ? navigate({ search: {} }) : navigate({ to: '/', search: { setup: 'done' } }))
  const problems = steps.filter(problem).length
  const sections = sectionsOf(steps)

  const link = (s: SetupStep) => (
    <Link
      to="/settings"
      search={{ step: s.id, ...(guidedAgain ? { guided: true } : {}) }}
      className={[styles.stepLink, s.id === current.id && styles.active, s.skipped && styles.skippedLink]
        .filter(Boolean)
        .join(' ')}
      aria-current={s.id === current.id ? 'step' : undefined}
    >
      <Led tone={tone(s)} label={status(s)} />
      {guided && <span className={styles.num}>{steps.indexOf(s) + 1}</span>}
      {s.title}
      {s.skipped && <span className={styles.skipTag}>{guided ? 'skipped' : 'off'}</span>}
    </Link>
  )

  return (
    <>
      <PageHeader
        eyebrow={
          guided
            ? `Guided setup · ${current.skipped ? `skipped, ${active.length} steps` : `step ${position} of ${active.length}`}`
            : problems > 0
              ? `${problems} section${problems > 1 ? 's' : ''} need${problems > 1 ? '' : 's'} you`
              : 'Everything is set up'
        }
        title="Settings"
        actions={
          data.complete &&
          (guidedAgain ? (
            <Button onClick={() => navigate({ search: { step: current.id } })}>Leave guided setup</Button>
          ) : (
            <Button onClick={() => navigate({ search: { guided: true } })}>Guided setup</Button>
          ))
        }
      />
      {guided && !data.complete && (
        <p className={styles.complete}>
          Setup walks you through every setting in order. Each step checks the real system and can fix what it finds.
          Once every step is done, this page lists the same settings by section.
        </p>
      )}
      {!canAdmin && <RoleNote>{canOperate ? 'change settings, only run their checks' : 'change settings'}</RoleNote>}
      {running && running.taskId !== action.taskId && (
        <RunningBanner
          running={running}
          steps={steps}
          onShow={() =>
            running.taskId && action.show(running.taskId, describe(running, steps), Date.parse(running.since))
          }
        />
      )}
      {action.error && (
        <Notice tone="err">
          <p>{action.error.message}</p>
        </Notice>
      )}

      <div className={styles.layout}>
        <nav aria-label={guided ? 'Setup steps' : 'Settings sections'}>
          {/* Phones pick a section from a list instead. */}
          <div className={styles.pick}>
            <span className="label" aria-hidden="true">
              {guided ? 'Step' : 'Section'}
            </span>
            <Menu
              label={`${guided ? 'Setup step' : 'Section'}: ${current.title}`}
              fill
              buttonClass={styles.pickButton}
              button={
                <>
                  <Led tone={tone(current)} label={status(current)} />
                  {guided && <span className={styles.num}>{index + 1}</span>}
                  <span className={styles.pickTitle}>{current.title}</span>
                  <Icon name="chevron" size={14} />
                </>
              }
              items={steps.map((s, i) => ({
                label: guided ? `${i + 1}. ${s.title}` : s.title,
                lead: <Led tone={tone(s)} label={status(s)} />,
                note: s.skipped ? (guided ? 'skipped' : 'off') : undefined,
                current: s.id === current.id,
                onSelect: () => go(s.id),
              }))}
            />
          </div>
          {guided ? (
            <ol className={styles.steps}>
              {steps.map((s) => (
                <li key={s.id}>{link(s)}</li>
              ))}
            </ol>
          ) : (
            <div className={styles.steps}>
              {sections.map((sec) => (
                <div key={sec.heading} className={styles.group}>
                  <h2 className={styles.groupTitle}>{sec.heading}</h2>
                  <ul className={styles.steps}>
                    {sec.steps.map((s) => (
                      <li key={s.id}>{link(s)}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          )}
        </nav>

        <StepView
          key={current.id}
          step={current}
          stack={stack}
          mac={data.os === 'darwin'}
          busy={busy}
          checking={action.checking}
          onRun={(act, input) => run(current, act, input)}
          onBack={guided && prev ? () => go(prev.id) : undefined}
          last={!next}
          onContinue={
            guided
              ? () =>
                  // Only admins mark steps done; others just move on.
                  current.skipped || !canAdmin
                    ? next
                      ? go(next.id)
                      : finish()
                    : setDone.mutate(
                        { step: current.id, done: true },
                        { onSuccess: () => (next ? go(next.id) : finish()) },
                      )
              : undefined
          }
        />
      </div>
      {setDone.error && (
        <Notice tone="err">
          <p>{setDone.error.message}</p>
        </Notice>
      )}

      {action.dialog}
    </>
  )
}
