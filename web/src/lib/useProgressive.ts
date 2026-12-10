import { useState } from 'react'

/**
 * Shows a long list a step at a time, so hundreds of rows don't all render
 * at once. A new reset value (a filter or tab) starts again from the top.
 */
export function useProgressive<T>(items: T[], reset: unknown, step = 50) {
  const [count, setCount] = useState(step)
  const [seen, setSeen] = useState(reset)
  if (seen !== reset) {
    setSeen(reset)
    setCount(step)
  }
  return { shown: items.slice(0, count), showMore: () => setCount((c) => c + step) }
}
