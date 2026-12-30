import { useEffect, useRef } from 'react'

/**
 * Asks the server again while something is waiting for a decision:
 * every 20 seconds, and at once when the person comes back to this tab.
 * A hidden tab never asks. active = false switches it off.
 */
export default function useLive(check, active, every = 20000) {
  const latest = useRef(check)
  useEffect(() => { latest.current = check })

  useEffect(() => {
    if (!active) return
    let busy = false
    const run = async () => {
      if (busy || document.hidden) return
      busy = true
      try { await latest.current() } catch { /* offline for a moment: the next check will tell */ }
      busy = false
    }
    const timer = setInterval(run, every)
    document.addEventListener('visibilitychange', run)
    window.addEventListener('focus', run)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', run)
      window.removeEventListener('focus', run)
    }
  }, [active, every])
}