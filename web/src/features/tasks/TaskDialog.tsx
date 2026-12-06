import { useEffect, useRef, useState } from 'react'
import type { TaskInfo } from '../../api/stack'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import { useEventSource } from '../../lib/useEventSource'
import dialog from '../../components/ui/Dialog.module.css'
import styles from './TaskDialog.module.css'

/** Live output of a background task (apply, update). It keeps running if closed. */
export function TaskDialog({
  taskId,
  title,
  onClose,
  onDone,
}: {
  taskId: string | null
  title: string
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

  useEventSource(taskId && !info ? `/api/stream/tasks/${taskId}` : null, {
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
        </div>
        <pre ref={pre} className={styles.output} aria-live="polite">
          {lines.join('\n') || 'Starting…'}
        </pre>
        {info?.error && (
          <p role="alert" className={styles.error}>
            {info.error}
          </p>
        )}
        <div className={dialog.actions}>
          <Button variant={info ? 'primary' : 'default'} autoFocus onClick={onClose}>
            {info ? 'Close' : 'Hide (keeps running)'}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
