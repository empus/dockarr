import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useApply, usePlan, useRefreshStack, useStack } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Notice } from '../../components/ui/Notice'
import { Panel } from '../../components/ui/Panel'
import { useHotkeys } from '../../lib/hotkeys'
import { ServiceSettings } from '../stack/ServiceSettings'
import { ServiceTools } from '../stack/ServiceTools'
import { UnsentNotice } from '../stack/UnsentNotice'
import { TaskDialog } from '../tasks/TaskDialog'
import { useRole } from '../../api/useRole'
import styles from './AppDetailPage.module.css'

/**
 * An app's own settings, as on the Stack page, with its pending change and
 * Apply (a), its Settings section's actions and checks, its names in Cloudflare,
 * and a link to Settings, for the settings every app shares.
 */
export function AppSettings({ name, project, service }: { name: string; project?: string; service?: string }) {
  const { data: stack } = useStack()
  const { data: plan } = usePlan()
  const apply = useApply()
  const refresh = useRefreshStack()
  const { canAdmin } = useRole()
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)
  const svc = stack && project === stack.project ? stack.services.find((s) => s.id === service) : undefined
  const change = svc && plan?.changes.find((c) => c.service === svc.id)
  const issues = (svc && plan?.issues.filter((i) => i.service === svc.id)) || []
  const canApply = canAdmin && !!change && !!stack?.compose.available && issues.length === 0 && !apply.isPending
  const applyOne = (id: string, title: string) =>
    apply.mutate({ services: [id] }, { onSuccess: (taskId) => setTask({ id: taskId, title }) })
  const run = () => svc && applyOne(svc.id, `Applying ${svc.name}`)
  // Traefik serves every app's names, so a changed name is a change to it.
  const traefik =
    svc && svc.id !== 'traefik' && svc.settings.some((s) => s.key === 'subdomain')
      ? plan?.changes.find((c) => c.service === 'traefik')
      : undefined

  useHotkeys(canApply ? [{ keys: 'a', label: 'Apply this app', group: 'App', run }] : [])

  if (!stack) return <p className="muted">Loading…</p>
  if (!svc) {
    return (
      <Panel title="Settings">
        <p className="muted">{name} isn't one of the stack's apps, so dockarr has no settings for it.</p>
      </Panel>
    )
  }
  return (
    <div className={styles.settings}>
      {change && (
        <div className={styles.pending}>
          <Badge tone="accent">pending: {change.action}</Badge>
          <span className="muted">Saved settings change how {svc.name} runs. Applying recreates its container.</span>
          {canAdmin && (
            <Button variant="primary" shortcut="a" onClick={run} disabled={!canApply}>
              Apply {svc.name}
            </Button>
          )}
        </div>
      )}
      {traefik && (
        <div className={styles.pending}>
          <Badge tone="info">Traefik: pending {traefik.action}</Badge>
          <span className="muted">Traefik serves the apps' names. Applying it serves changed names.</span>
          {canAdmin && (
            <Button
              onClick={() => applyOne('traefik', 'Applying Traefik')}
              disabled={!stack.compose.available || apply.isPending}
            >
              Apply Traefik
            </Button>
          )}
        </div>
      )}
      {issues.map((i) => (
        <Notice key={i.message} tone="err">
          <p>{i.message}</p>
        </Notice>
      ))}
      <UnsentNotice onStarted={(id, title) => setTask({ id, title })} />
      <Panel title={`${svc.name} settings`}>
        <ServiceSettings svc={svc} />
      </Panel>
      <ServiceTools svc={svc} />
      <p className={styles.more}>
        Settings every app shares (the app login, folders, categories) are in <Link to="/settings">Settings</Link>.
      </p>
      <TaskDialog taskId={task?.id ?? null} title={task?.title ?? ''} onClose={() => setTask(null)} onDone={refresh} />
    </div>
  )
}
