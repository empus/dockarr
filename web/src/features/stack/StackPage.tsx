import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useState } from 'react'
import type { Container } from '../../api/client'
import { useContainers } from '../../api/queries'
import { usePlan, useApply, useRefreshStack, useStack } from '../../api/stack'
import { PageHeader } from '../../components/layout/PageHeader'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Kbd } from '../../components/ui/Kbd'
import { Notice } from '../../components/ui/Notice'
import { useHotkeys } from '../../lib/hotkeys'
import { DnsPanel } from '../dns/DnsPanel'
import { useDnsChanges } from '../dns/useDnsChanges'
import { useStepAction } from '../setup/useStepAction'
import { TaskDialog } from '../tasks/TaskDialog'
import { ReviewDialog } from './ReviewDialog'
import { ServiceRow } from './ServiceRow'
import { UnsentNotice } from './UnsentNotice'
import { UpdateAll } from '../apps/UpdateAll'
import { CategorySwitch } from './CategorySwitch'
import { categoryLabels, groupedCategories } from './categories'
import { useRole } from '../../api/useRole'
import { RoleNote } from '../../components/ui/RoleNote'
import styles from './StackPage.module.css'

/** The media stack: turn services on and off, configure them, review and apply. */
export function StackPage() {
  const { data: stack, error } = useStack()
  const { data: plan } = usePlan()
  const { data: containers } = useContainers()
  const apply = useApply()
  const dns = useDnsChanges().changes
  const stepAction = useStepAction()
  const refresh = useRefreshStack()
  const { canAdmin } = useRole()
  const [reviewing, setReviewing] = useState(false)
  const [task, setTask] = useState<{ id: string; title: string } | null>(null)
  const [groupError, setGroupError] = useState<Error | null>(null)
  const wanted = useSearch({ from: '/stack' }).cat
  const navigate = useNavigate({ from: '/stack' })
  const categories = stack ? stack.categories.filter((c) => stack.services.some((s) => s.category === c)) : []
  const current = categories.includes(wanted ?? '') ? wanted! : categories[0]
  const step = (by: number) => {
    const i = categories.indexOf(current)
    const next = categories[(i + by + categories.length) % categories.length]
    if (next) navigate({ search: { cat: next } })
  }

  useHotkeys([
    {
      keys: 'a',
      label: canAdmin ? 'Review and apply changes' : 'Review changes',
      group: 'Stack',
      run: () => setReviewing(true),
    },
    { keys: '.', label: 'Next category', group: 'Stack', run: () => step(1) },
    { keys: ',', label: 'Previous category', group: 'Stack', run: () => step(-1) },
  ])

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
    apply.mutate({ services }, { onSuccess: (id) => setTask({ id, title }) })
  }
  // Everything in the review: the stack's changes, then Cloudflare's DNS;
  // or only the DNS, when the stack has no changes.
  const runAll = () => {
    setReviewing(false)
    if (changes.size === 0) stepAction.run('domain', 'sync')
    else apply.mutate({ dns: dns.length > 0 }, { onSuccess: (id) => setTask({ id, title: 'Applying all changes' }) })
  }

  return (
    <>
      <PageHeader
        eyebrow={`Compose project · ${stack.project}`}
        title="Stack"
        actions={
          <>
            <UpdateAll />
            <Button variant="primary" shortcut="a" onClick={() => setReviewing(true)}>
              {canAdmin ? 'Review & apply' : 'Review'}
              {changes.size + dns.length > 0 && ` (${changes.size + dns.length})`}
            </Button>
          </>
        }
      />

      <div className={styles.summary}>
        {changes.size > 0 && <Badge tone="accent">{changes.size} pending</Badge>}
        {plan?.unsent && <Badge tone="accent">settings to send</Badge>}
        {dns.length > 0 && <Badge tone="accent">DNS to sync</Badge>}
        {changes.size === 0 && !plan?.unsent && dns.length === 0 && <Badge tone="ok">in sync</Badge>}
        {issues.length > 0 && <Badge tone="err">{issues.length} to fix</Badge>}
        <span className="muted">
          Changes are saved as you make them, but nothing happens to running containers until you apply. Settings every
          app shares (folders, domain, Plex, notifications…) are in <Link to="/settings">Settings</Link>.
        </span>
      </div>
      {!canAdmin && <RoleNote>change the stack or apply changes</RoleNote>}
      <UnsentNotice onStarted={(id, title) => setTask({ id, title })} />
      <DnsPanel records={false} hotkeys />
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
            .join(' · ')}{' '}
          <Link to="/settings">Fix it in Settings</Link>
        </p>
      )}

      <div className={styles.layout}>
        <nav aria-label="Service categories" className={styles.nav}>
          <ul>
            {categories.map((cat) => {
              const list = stack.services.filter((s) => s.category === cat)
              const on = list.filter((s) => s.enabled).length
              const pending = list.filter((s) => changes.has(s.id)).length
              const broken = list.some((s) => s.enabled && issues.some((x) => x.service === s.id))
              return (
                <li key={cat}>
                  <Link
                    to="/stack"
                    search={{ cat }}
                    className={cat === current ? `${styles.cat} ${styles.active}` : styles.cat}
                    aria-current={cat === current ? 'page' : undefined}
                  >
                    <span className={styles.catName}>{categoryLabels[cat] ?? cat}</span>
                    <span className={styles.catMeta}>
                      {broken && <Badge tone="err">fix</Badge>}
                      {pending > 0 && <Badge tone="accent">{pending}</Badge>}
                      <span className="muted">
                        {on}/{list.length}
                      </span>
                    </span>
                  </Link>
                </li>
              )
            })}
          </ul>
          <p className={styles.navHint}>
            <Kbd keys="," /> <Kbd keys="." /> previous, next
          </p>
        </nav>

        <section className={styles.services} aria-labelledby="cat-title">
          <div className={styles.catHead}>
            <h2 id="cat-title" className={styles.catTitle}>
              {categoryLabels[current] ?? current}
            </h2>
            {groupedCategories.has(current) && (
              <CategorySwitch
                category={current}
                services={stack.services.filter((s) => s.category === current)}
                onError={setGroupError}
              />
            )}
          </div>
          {groupError && (
            <Notice tone="err">
              <p>{groupError.message}</p>
            </Notice>
          )}
          <ul className={styles.list}>
            {stack.services
              .filter((s) => s.category === current)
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
        </section>
      </div>

      <ReviewDialog
        open={reviewing}
        plan={plan}
        dns={dns}
        names={names}
        blocked={changes.size > 0 ? blocked : undefined}
        onApply={canAdmin ? runAll : undefined}
        onClose={() => setReviewing(false)}
      />
      <TaskDialog taskId={task?.id ?? null} title={task?.title ?? ''} onClose={() => setTask(null)} onDone={refresh} />
      {stepAction.dialog}
    </>
  )
}
