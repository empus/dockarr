import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useApply, usePlan, useRefreshStack, useStack } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Panel } from '../../components/ui/Panel'
import { useHotkeys } from '../../lib/hotkeys'
import { serviceStep } from '../setup/steps'
import { ServiceSettings } from '../stack/ServiceSettings'
import { UnsentNotice } from '../stack/UnsentNotice'
import { TaskDialog } from '../tasks/TaskDialog'
import styles from './AppDetailPage.module.css'

/**
 * An app's own settings, as on the Stack page, with its pending change and
 * Apply (a), and links to the shared settings and its Setup step.
 */
export function AppSettings({ name, project, service }: { name: string; project?: string; service?: string }) {
  const { data: stack } = useStack()
  const { data: plan } = usePlan()
  const apply = useApply()
  const refresh = useRefreshStack()
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)
  const svc = stack && project === stack.project ? stack.services.find((s) => s.id === service) : undefined
  const change = svc && plan?.changes.find((c) => c.service === svc.id)
  const issues = (svc && plan?.issues.filter((i) => i.service === svc.id)) || []
  const canApply = !!change && !!stack?.compose.available && issues.length === 0 && !apply.isPending
  const run = () => svc && apply.mutate([svc.id], { onSuccess: (id) => setTask({ id, title: `Applying ${svc.name}` }) })

  useHotkeys(canApply ? [{ keys: 'a', label: 'Apply this app', group: 'App', run }] : [])

  if (!stack) return <p className="muted">Loading…</p>
  if (!svc) {
    return (
      <Panel title="Settings">
        <p className="muted">{name} isn't one of the stack's apps, so dockarr has no settings for it.</p>
      </Panel>
    )
  }
  const step = serviceStep[svc.id]
  return (
    <div className={styles.settings}>
      {change && (
        <div className={styles.pending}>
          <Badge tone="accent">pending: {change.action}</Badge>
          <span className="muted">Saved settings change how {svc.name} runs. Applying recreates its container.</span>
          <Button variant="primary" shortcut="a" onClick={run} disabled={!canApply}>
            Apply {svc.name}
          </Button>
        </div>
      )}
      {issues.map((i) => (
        <p key={i.message} className="error">
          {i.message}
        </p>
      ))}
      <UnsentNotice onStarted={(id, title) => setTask({ id, title })} />
      <Panel title={`${svc.name} settings`}>
        <ServiceSettings svc={svc} />
      </Panel>
      <p className={styles.more}>
        Settings every app shares (the app login, folders, categories) are on the{' '}
        <Link to="/stack" search={{ cat: svc.category }}>
          Stack page
        </Link>
        .
        {step && (
          <>
            {' '}
            Actions such as tests and sign-ins are in its{' '}
            <Link to="/setup" search={{ step }}>
              Setup step
            </Link>
            .
          </>
        )}
      </p>
      <TaskDialog taskId={task?.id ?? null} title={task?.title ?? ''} onClose={() => setTask(null)} onDone={refresh} />
    </div>
  )
}
