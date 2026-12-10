import { useEffect, useRef } from 'react'
import { Button } from './Button'
import styles from './ShowMore.module.css'

/** The end of a list shown a step at a time: shows more as it scrolls into
 *  view, or when pressed. Renders nothing once everything is shown. */
export function ShowMore({ shown, total, onMore }: { shown: number; total: number; onMore: () => void }) {
  const ref = useRef<HTMLButtonElement>(null)
  const more = useRef(onMore)
  more.current = onMore
  const left = total - shown
  useEffect(() => {
    const el = ref.current
    if (!el || left <= 0) return
    const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && more.current(), {
      rootMargin: '400px',
    })
    io.observe(el)
    return () => io.disconnect()
  }, [left, shown])
  if (left <= 0) return null
  return (
    <div className={styles.more}>
      <span className="muted">
        Showing {shown} of {total}
      </span>
      <Button ref={ref} size="sm" variant="ghost" onClick={onMore}>
        Show more
      </Button>
    </div>
  )
}
