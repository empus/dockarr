import { useState } from 'react'
import type { Container } from '../../api/client'
import { useContainers } from '../../api/queries'
import { usePlan, useApply, useRefreshStack, useSaveGlobal, useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Panel } from '../../components/ui/Panel'
import { useHotkeys } from '../../lib/hotkeys'
import { TaskDialog } from '../tasks/TaskDialog'
import { ReviewDialog } from './ReviewDialog'
import { ServiceRow } from './ServiceRow'
import { SettingsForm } from './SettingsForm'
import styles from './StackPage.module.css'

const categoryLabels: Record<string, string> = {
  vpn: 'VPN',
  download: 'Download clients',
  indexer: 'Indexers',
  media: 'Library',
  subtitles: 'Subtitles',
  requests: 'Requests',
  edge: 'Remote access',
  monitoring: 'Monitoring',
  maintenance: 'Automation',
}

/** The media stack: turn services on and off, configure them, review and apply. */
export function StackPage() {
  const { data: stack, error } = useStack()
  const { data: plan } = usePlan()
  const { data: containers } = useContainers()
  const apply = useApply()
  const saveGlobal = useSaveGlobal()
  const refresh = useRefreshStack()
  const [reviewing, setReviewing] = useState(false)
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)

  useHotkeys([{ keys: 'a', label: 'Review and apply changes', group: 'Stack', run: () => setReviewing(true) }])

  if (error) return <p className="muted">{error.message}</p>
  if (!stack) return <p className="muted">Loading…</p>

  const deployed = new Map<string, Container>()
  for (const c of containers ?? []) if (c.project === stack.project && c.service) deployed.set(c.service, c)
  const changes = new Map((plan?.changes ?? []).map((c) => [c.service, c]))
  const issues = plan?.issues ?? []
  const names = Object.fromEntries(stack.services.map((s) => [s.id, s.name]))
  const blocked = !stack.compose.available
    ? 'dockarr cannot run docker compose here, so changes cannot be applied. Run dockarr from its container image.'
    : issues.length
      ? 'Fix the issues marked "needs setup" first, or apply services one at a time.'
      : undefined

  const run = (services?: string[]) => {
    setReviewing(false)
    const title = services ? `Applying ${services.map((s) => names[s] ?? s).join(', ')}` : 'Applying all changes'
    apply.mutate(services, { onSuccess: (id) => setTask({ id, title }) })
  }

  const categories = stack.categories.filter((c) => stack.services.some((s) => s.category === c))
  return (
    <>
      <PageHeader
        eyebrow={`Compose project · ${stack.project}`}
        title="Stack"
        actions={
          <Button variant="primary" shortcut="a" onClick={() => setReviewing(true)}>
            Review & apply{changes.size > 0 && ` (${changes.size})`}
          </Button>
        }
      />

      <div className={styles.summary}>
        {changes.size > 0 ? (
          <Badge tone="accent">{changes.size} pending</Badge>
        ) : (
          <Badge tone="ok">in sync</Badge>
        )}
        {issues.length > 0 && <Badge tone="err">{issues.length} to fix</Badge>}
        <span className="muted">
          Changes are saved as you make them, but nothing happens to running containers until you apply.
        </span>
      </div>
      {!stack.compose.available && (
        <p role="alert" className={styles.warning}>
          docker compose is not available to dockarr: {stack.compose.error}
        </p>
      )}
      {apply.error && (
        <p role="alert" className={styles.warning}>
          {apply.error.message}
        </p>
      )}
      {issues.some((i) => i.service === 'global') && (
        <p role="alert" className={styles.warning}>
          {issues
            .filter((i) => i.service === 'global')
            .map((i) => i.message)
            .join(' · ')}
        </p>
      )}

      <div className={styles.panels}>
        <Panel index={1} title="Shared settings">
          <SettingsForm
            settings={stack.global}
            saving={saveGlobal.isPending}
            error={saveGlobal.error?.message}
            onSave={(values) => saveGlobal.mutate(values)}
          />
        </Panel>

        {categories.map((cat, i) => (
          <Panel key={cat} index={i + 2 <= 9 ? i + 2 : undefined} title={categoryLabels[cat] ?? cat}>
            <ul className={styles.list}>
              {stack.services
                .filter((s) => s.category === cat)
                .map((s) => (
                  <ServiceRow
                    key={s.id}
                    svc={s}
                    container={deployed.get(s.id)}
                    change={changes.get(s.id)}
                    issues={issues.filter((x) => x.service === s.id)}
                    canApply={stack.compose.available && !apply.isPending}
                    onApply={() => run([s.id])}
                  />
                ))}
            </ul>
          </Panel>
        ))}
      </div>

      <ReviewDialog
        open={reviewing}
        plan={plan}
        names={names}
        blocked={blocked}
        onApply={() => run()}
        onClose={() => setReviewing(false)}
      />
      <TaskDialog taskId={task?.id ?? null} title={task?.title ?? ''} onClose={() => setTask(null)} onDone={refresh} />
    </>
  )
}
