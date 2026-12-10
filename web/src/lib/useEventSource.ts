import { useEffect, useRef } from 'react'

/**
 * Subscribes to a Server-Sent Events URL while mounted. Handlers receive the
 * parsed JSON payload for each named event. EventSource reconnects on its own;
 * an `open` handler runs on every (re)connection.
 */
export function useEventSource(
  url: string | null,
  handlers: Record<string, (data: unknown) => void>,
) {
  const ref = useRef(handlers)
  ref.current = handlers

  useEffect(() => {
    if (!url) return
    const es = new EventSource(url)
    for (const name of Object.keys(ref.current)) {
      es.addEventListener(name, (e) => {
        const raw = (e as MessageEvent<string>).data
        ref.current[name]?.(raw ? JSON.parse(raw) : null)
      })
    }
    return () => es.close()
  }, [url])
}
