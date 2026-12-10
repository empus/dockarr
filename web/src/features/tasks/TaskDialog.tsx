import { useEffect, useRef, useState } from 'react'
import type { TaskInfo } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import { useEventSource } from '../../lib/useEventSource'
import { formatElapsed, useElapsed } from '../../lib/useElapsed'
import dialog from '../../components/ui/Dialog.module.css'
import styles from './TaskDialog.module.css'

/** Live output of a background task (apply, update). It keeps running if closed. */
export function TaskDialog({
  taskId,
  title,
  since,
  onClose,
  onDone,
}: {
  taskId: string | null
  title: string
  /** When the task started (Date.now() timestamp), if it began before the dialog opened. */
  since?: number
  onClose: () => void
  onDone?: (info: TaskInfo) => void
}) {
  const [lines, setLines] = useState<string[]>([])
  const [info, setInfo] = useState<TaskInfo | null>(null)
  const pre = useRef<HTMLPreElement>(null)

  useEffect(() => {
    setLines([])
    setInfo(null)
  }, [taskId])

  // Elapsed time, so a long step (like a write test) visibly keeps working.
  const running = !!taskId && !info
  const [opened, setOpened] = useState<number | null>(null)
  useEffect(() => setOpened(running ? (since ?? Date.now()) : null), [running, since])
  const seconds = useElapsed(opened)

  useEventSource(taskId && !info ? `/api/stream/tasks/${taskId}` : null, {
    // The stream sends the whole output from the start on every
    // (re)connection, so a dropped connection doesn't repeat it.
    open: () => setLines([]),
    line: (l) => setLines((prev) => [...prev, String(l)]),
    end: (i) => {
      setInfo(i as TaskInfo)
      onDone?.(i as TaskInfo)
    },
  })

  useEffect(() => {
    const el = pre.current
    if (el) el.scrollTop = el.scrollHeight
  }, [lines])

  const state = info?.state ?? 'running'
  return (
    <Modal open={!!taskId} onClose={onClose} label={title} width={820}>
      <div className={dialog.body}>
        <div className={styles.head}>
          <h2 className={dialog.title}>{title}</h2>
          <Badge tone={state === 'succeeded' ? 'ok' : state === 'failed' ? 'err' : 'info'}>{state}</Badge>
          {running && <span className={styles.elapsed}>{formatElapsed(seconds)}</span>}
        </div>
        <pre ref={pre} className={styles.output} aria-live="polite">
          {lines.join('\n') || 'Starting…'}
          {running && <span className={styles.working} aria-hidden="true" />}
        </pre>
        {info?.error && (
          <p role="alert" className={styles.error}>
            {info.error}
          </p>
        )}
        <div className={dialog.actions}>
          <Button variant={info ? 'primary' : 'default'} data-autofocus onClick={onClose}>
            {info ? 'Close' : 'Hide (keeps running)'}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
