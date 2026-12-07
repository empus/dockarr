import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import {
  useRefreshSetup,
  useSetStepDone,
  useSetup,
  useSetupAction,
  type SetupInput,
  type SetupRunning,
  type SetupStep,
} from '../../api/setup'
import { useRefreshStack, useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Led, type Tone } from '../../components/ui/Led'
import { Menu } from '../../components/ui/Menu'
import { useEventSource } from '../../lib/useEventSource'
import { formatElapsed, useElapsed } from '../../lib/useElapsed'
import { TaskDialog } from '../tasks/TaskDialog'
import { stepConfig } from './steps'
import { StepView } from './StepView'
import styles from './SetupPage.module.css'

/** What a running setup task is doing, in words. */
function describe(r: SetupRunning, steps: SetupStep[]) {
  const title = steps.find((s) => s.id === r.step)?.title ?? r.step
  if (r.action === 'check') return `Checking ${title}`
  const label = stepConfig[r.step]?.actions.find((a) => a.action === r.action)?.label ?? r.action
  return `${title}: ${label}`
}

/** Shows the setup task in progress, wherever it was started, with a way to watch it. */
function RunningBanner({ running, steps, onShow }: { running: SetupRunning; steps: SetupStep[]; onShow: () => void }) {
  const seconds = useElapsed(Date.parse(running.since))
  return (
    <div className={styles.running} role="status">
      <span className={styles.spinner} aria-hidden="true" />
      <span>
        {describe(running, steps)}… <span className={styles.elapsed}>{formatElapsed(seconds)}</span>
      </span>
      <span className="muted">Other setup actions wait until it finishes.</span>
      {running.taskId && (
        <Button size="sm" onClick={onShow}>
          Show output
        </Button>
      )}
    </div>
  )
}

const status = (s: SetupStep) => (s.skipped ? 'skipped' : s.done ? 'done' : 'not done')

function tone(s: SetupStep): Tone {
  if (s.skipped) return 'off'
  if (s.checks.some((c) => c.status === 'fail')) return 'err'
  if (s.done) return 'ok'
  return s.checkedAt ? 'warn' : 'off'
}

/** First-run wizard. Each step checks the real host and stack and can fix what it finds. */
export function SetupPage() {
  const { data, error } = useSetup()
  const { data: stack, error: stackError } = useStack()
  const { step: wanted } = useSearch({ from: '/setup' })
  const navigate = useNavigate({ from: '/setup' })
  const action = useSetupAction()
  const setDone = useSetStepDone()
  const refresh = useRefreshSetup()
  const refreshStack = useRefreshStack()
  const [task, setTask] = useState<{ id: string; title: string; since?: number } | null>(null)
  const [checking, setChecking] = useState<string | null>(null)

  // Checks run quietly; their results appear when the task ends.
  useEventSource(checking ? `/api/stream/tasks/${checking}` : null, {
    end: () => {
      setChecking(null)
      refresh()
    },
  })

  const steps = data?.steps ?? []
  const active = steps.filter((s) => !s.skipped)
  const current = steps.find((s) => s.id === wanted) ?? active.find((s) => !s.done) ?? active[active.length - 1]
  const index = current ? steps.indexOf(current) : 0
  const running = data?.running
  const busy = action.isPending || !!task || !!checking || !!running

  const run = (step: SetupStep, act: string, input?: SetupInput) =>
    action.mutate(
      { step: step.id, action: act, input },
      {
        onSuccess: (id) => {
          refresh() // picks up the running task for the banner
          if (act === 'check') setChecking(id)
          else setTask({ id, title: describe({ step: step.id, action: act, since: '' }, steps) })
        },
      },
    )

  // Check each step once, the first time it's shown without results.
  const autoChecked = useRef(new Set<string>())
  useEffect(() => {
    if (!current || current.skipped || current.checkedAt || busy || autoChecked.current.has(current.id)) return
    autoChecked.current.add(current.id)
    run(current, 'check')
  })

  if (error || stackError) return <p className="muted">{(error ?? stackError)?.message}</p>
  if (!data || !stack || !current) return <p className="muted">Loading…</p>

  const go = (id: string) => navigate({ search: { step: id } })
  // Back and Continue pass over skipped steps.
  const next = steps.slice(index + 1).find((s) => !s.skipped)
  const prev = steps.slice(0, index).findLast((s) => !s.skipped)
  const position = active.indexOf(current) + 1
  return (
    <>
      <PageHeader
        eyebrow={current.skipped ? `Skipped · ${active.length} steps` : `Step ${position} of ${active.length}`}
        title="Setup"
      />
      {data.complete && (
        <p className={styles.complete}>
          Setup is complete. Re-run any step's checks at any time. Next: choose the rest of your apps on the{' '}
          <Link to="/stack">Stack</Link> page.
        </p>
      )}
      {running && running.taskId !== task?.id && (
        <RunningBanner
          running={running}
          steps={steps}
          onShow={() =>
            running.taskId &&
            setTask({ id: running.taskId, title: describe(running, steps), since: Date.parse(running.since) })
          }
        />
      )}
      {action.error && (
        <p role="alert" className="error">
          {action.error.message}
        </p>
      )}

      <div className={styles.layout}>
        <nav aria-label="Setup steps">
          {/* Phones pick a step from a list instead. */}
          <div className={styles.pick}>
            <span className="label" aria-hidden="true">
              Step
            </span>
            <Menu
              label={`Setup step: ${index + 1}. ${current.title}`}
              fill
              buttonClass={styles.pickButton}
              button={
                <>
                  <Led tone={tone(current)} label={status(current)} />
                  <span className={styles.num}>{index + 1}</span>
                  <span className={styles.pickTitle}>{current.title}</span>
                  <Icon name="chevron" size={14} />
                </>
              }
              items={steps.map((s, i) => ({
                label: `${i + 1}. ${s.title}`,
                lead: <Led tone={tone(s)} label={status(s)} />,
                note: s.skipped ? 'skipped' : undefined,
                current: s.id === current.id,
                onSelect: () => go(s.id),
              }))}
            />
          </div>
          <ol className={styles.steps}>
            {steps.map((s, i) => (
              <li key={s.id}>
                <Link
                  to="/setup"
                  search={{ step: s.id }}
                  className={[styles.stepLink, s.id === current.id && styles.active, s.skipped && styles.skippedLink]
                    .filter(Boolean)
                    .join(' ')}
                  aria-current={s.id === current.id ? 'step' : undefined}
                >
                  <Led tone={tone(s)} label={status(s)} />
                  <span className={styles.num}>{i + 1}</span>
                  {s.title}
                  {s.skipped && <span className={styles.skipTag}>skipped</span>}
                </Link>
              </li>
            ))}
          </ol>
        </nav>

        <StepView
          key={current.id}
          step={current}
          stack={stack}
          mac={data.os === 'darwin'}
          busy={busy}
          checking={!!checking}
          onRun={(act, input) => run(current, act, input)}
          onBack={prev ? () => go(prev.id) : undefined}
          last={!next}
          onContinue={() =>
            current.skipped
              ? next
                ? go(next.id)
                : navigate({ to: '/', search: { setup: 'done' } })
              : setDone.mutate(
                  { step: current.id, done: true },
                  { onSuccess: () => (next ? go(next.id) : navigate({ to: '/', search: { setup: 'done' } })) },
                )
          }
        />
      </div>
      {setDone.error && (
        <p role="alert" className="error">
          {setDone.error.message}
        </p>
      )}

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
    </>
  )
}
