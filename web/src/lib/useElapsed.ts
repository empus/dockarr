import { useEffect, useState } from 'react'

/** Seconds since start (a Date.now() timestamp), ticking every second; 0 when start is null. */
export function useElapsed(start: number | null) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (start === null) return
    setNow(Date.now())
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [start])
  return start === null ? 0 : Math.max(0, Math.floor((now - start) / 1000))
}

/** Formats seconds as m:ss. */
export function formatElapsed(s: number) {
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}
