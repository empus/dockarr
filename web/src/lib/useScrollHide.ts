import { useEffect, useState } from 'react'

/** Whether to tuck the header away: the page is scrolling down, past its top. */
export function useScrollHide(top = 64) {
  const [hidden, setHidden] = useState(false)
  useEffect(() => {
    let last = window.scrollY
    const onScroll = () => {
      const y = window.scrollY
      if (Math.abs(y - last) < 6) return // ignore jitter
      setHidden(y > last && y > top)
      last = y
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [top])
  return hidden
}
