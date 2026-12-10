import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react'
import { Button } from '../../components/ui/Button'
import { Icon } from '../../components/ui/Icon'
import { Kbd } from '../../components/ui/Kbd'
import { formatClock } from '../../lib/format'
import { useHotkeys } from '../../lib/hotkeys'
import { useEventSource } from '../../lib/useEventSource'
import { type Level, levelOf, levels } from './logLevel'
import styles from './LogViewer.module.css'

type Line = { t: string; l: string; level: Level; a?: string; ms: number }

const MAX_LINES = 5000

/** Live, filterable log tail over SSE: one container's ("log" events), or
 *  several apps' merged by time ("logs" events, with each line's app), which
 *  adds an app column and a filter by app. */
export function LogViewer({
  url,
  file,
  wide,
  onWide,
}: {
  url: string
  /** The download's file name. */
  file: string
  /** The page can widen the logs: shows a button for it. */
  wide?: boolean
  onWide?: (on: boolean) => void
}) {
  const [lines, setLines] = useState<Line[]>([])
  const [ended, setEnded] = useState(false)
  const [filter, setFilter] = useState('')
  const [level, setLevel] = useState<Level | 'all'>('all')
  const [app, setApp] = useState('all')
  const [follow, setFollow] = useState(true)
  const [wrap, setWrap] = useState(false)
  const pending = useRef<Line[]>([])
  const boxRef = useRef<HTMLDivElement>(null)
  const filterRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    setLines([])
    setEnded(false)
    pending.current = []
  }, [url])

  // Batch incoming lines so a burst of history renders once.
  useEffect(() => {
    const id = window.setInterval(() => {
      if (!pending.current.length) return
      const batch = pending.current
      pending.current = []
      setLines((prev) => {
        const next = [...prev, ...batch]
        // Apps' lines arrive in no set order: keep them in time order.
        if (batch.some((x) => x.a) && next.some((x, i) => i > 0 && x.ms < next[i - 1].ms))
          next.sort((x, y) => x.ms - y.ms)
        return next.slice(-MAX_LINES)
      })
    }, 100)
    return () => window.clearInterval(id)
  }, [])

  useEventSource(url, {
    log: (d) => {
      const { t, l } = d as { t: string; l: string }
      pending.current.push({ t, l, level: levelOf(l), ms: Date.parse(t) })
    },
    logs: (d) => {
      for (const { a, t, l } of d as { a: string; t: string; l: string }[])
        pending.current.push({ a, t, l, level: levelOf(l), ms: Date.parse(t) })
    },
    end: () => setEnded(true),
  })

  useEffect(() => {
    if (follow && boxRef.current) boxRef.current.scrollTop = boxRef.current.scrollHeight
  }, [lines, follow])

  useHotkeys([
    { keys: '/', label: 'Filter logs', group: 'Logs', run: () => filterRef.current?.focus() },
    { keys: 'f', label: 'Toggle follow', group: 'Logs', run: () => setFollow((f) => !f) },
    { keys: 'w', label: 'Toggle line wrap', group: 'Logs', run: () => setWrap((w) => !w) },
    ...(onWide ? [{ keys: 'x', label: 'Toggle wide logs', group: 'Logs', run: () => onWide(!wide) }] : []),
  ])

  const q = filter.trim().toLowerCase()
  const shown = useMemo(
    () =>
      lines.filter(
        (x) =>
          (level === 'all' || x.level === level) &&
          (app === 'all' || x.a === app) &&
          (!q || x.l.toLowerCase().includes(q)),
      ),
    [lines, level, app, q],
  )
  const apps = useMemo(() => [...new Set(lines.map((x) => x.a).filter((a): a is string => !!a))].sort(), [lines])
  const counts = useMemo(() => {
    const c: Record<Level, number> = { info: 0, warn: 0, error: 0, debug: 0 }
    lines.forEach((x) => c[x.level]++)
    return c
  }, [lines])

  const download = () => {
    const blob = new Blob([lines.map((x) => [x.t, x.a, x.l].filter(Boolean).join(' ')).join('\n')], {
      type: 'text/plain',
    })
    const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: file })
    a.click()
    URL.revokeObjectURL(a.href)
  }

  return (
    <section aria-label="Logs" className={styles.viewer}>
      <div className={styles.toolbar}>
        <label className={q ? `${styles.filter} ${styles.filtering}` : styles.filter}>
          <Icon name="search" size={14} />
          <span className="sr-only">Filter logs</span>
          <input
            ref={filterRef}
            value={filter}
            placeholder="Filter…"
            onChange={(e) => setFilter(e.target.value)}
            onKeyDown={(e) => e.key === 'Escape' && (setFilter(''), e.currentTarget.blur())}
          />
          {q && (
            <>
              <span className={styles.matches}>{shown.length} matches</span>
              <button
                type="button"
                className={styles.clear}
                aria-label="Clear the filter"
                onClick={() => {
                  setFilter('')
                  filterRef.current?.focus()
                }}
              >
                <Icon name="close" size={12} />
              </button>
            </>
          )}
        </label>
        <div role="radiogroup" aria-label="Level" className={styles.chips}>
          {(['all', ...levels] as const).map((lv) => (
            <button
              key={lv}
              type="button"
              role="radio"
              aria-checked={level === lv}
              className={`${styles.chip} ${styles[lv]}`}
              onClick={() => setLevel(lv)}
            >
              {lv}
              {lv !== 'all' && counts[lv] > 0 && ` ${counts[lv]}`}
            </button>
          ))}
        </div>
        {apps.length > 0 && (
          <label className={styles.app}>
            <span className="sr-only">App</span>
            <select value={app} onChange={(e) => setApp(e.target.value)}>
              <option value="all">All apps ({apps.length})</option>
              {apps.map((a) => (
                <option key={a} value={a}>
                  {a}
                </option>
              ))}
            </select>
          </label>
        )}
        <Button size="sm" aria-pressed={follow} onClick={() => setFollow(!follow)} tip="Follow new lines" shortcut="f">
          {follow ? '● Following' : 'Paused'}
        </Button>
        <Button size="sm" aria-pressed={wrap} onClick={() => setWrap(!wrap)} tip="Wrap long lines" shortcut="w">
          Wrap
        </Button>
        {onWide && (
          <Button
            size="sm"
            className={styles.wideButton}
            aria-pressed={wide}
            aria-label={wide ? 'Back to normal width' : 'Use the full window width'}
            onClick={() => onWide(!wide)}
            tip={wide ? 'Back to normal width' : 'Use the full window width'}
            shortcut="x"
          >
            <Icon name={wide ? 'shrink' : 'expand'} size={14} />
          </Button>
        )}
        <Button size="sm" onClick={download} tip="Download logs" aria-label="Download logs">
          <Icon name="download" size={14} />
        </Button>
      </div>

      <div
        ref={boxRef}
        className={wrap ? `${styles.box} ${styles.wrap}` : styles.box}
        tabIndex={0}
        role="log"
        aria-live="off"
        onWheel={(e) => e.deltaY < 0 && setFollow(false)}
      >
        {shown.map((x, i) => (
          <div key={i} className={x.a ? `${styles.line} ${styles.multi}` : styles.line}>
            <span className="muted">{formatClock(x.t)}</span>
            {x.a && (
              <button type="button" className={styles.appName} onClick={() => setApp(app === x.a ? 'all' : x.a!)}>
                {x.a}
              </button>
            )}
            <span className={styles[x.level]}>{x.level.slice(0, 3).toUpperCase()}</span>
            <span>{highlight(x.l, q)}</span>
          </div>
        ))}
        {ended && (
          <div className={`${styles.line} muted`}>{apps.length ? '— the apps stopped —' : '— container stopped —'}</div>
        )}
        {!lines.length && !ended && <div className={`${styles.line} muted`}>Waiting for output…</div>}
      </div>

      <div className={`${styles.hints} shortcut`}>
        <span>
          <Kbd keys="/" /> filter
        </span>
        <span>
          <Kbd keys="f" /> follow
        </span>
        <span>
          <Kbd keys="w" /> wrap
        </span>
        {onWide && (
          <span>
            <Kbd keys="x" /> wide
          </span>
        )}
      </div>
    </section>
  )
}

function highlight(text: string, q: string) {
  if (!q) return text
  const parts: ReactNode[] = []
  const lower = text.toLowerCase()
  let from = 0
  for (let i = lower.indexOf(q); i >= 0; i = lower.indexOf(q, from)) {
    parts.push(text.slice(from, i), <mark key={i}>{text.slice(i, i + q.length)}</mark>)
    from = i + q.length
  }
  parts.push(text.slice(from))
  return parts
}
