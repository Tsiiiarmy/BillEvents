import { useEffect, useState } from 'react'
import { getEvent } from '../api/events'

/**
 * One event from the server: { event, loading, error }.
 * A 404 gives event null and no error, so the page can say "not found".
 * Any other failure (server down, no internet) gives an error.
 */
export default function useEvent(id) {
  const [state, setState] = useState({ event: null, loading: true, error: null })

  useEffect(() => {
    const ctrl = new AbortController()
    setState({ event: null, loading: true, error: null })
    getEvent(id, { signal: ctrl.signal })
      .then((event) => setState({ event, loading: false, error: null }))
      .catch((err) => {
        if (ctrl.signal.aborted) return // we left the page or opened another event
        setState({ event: null, loading: false, error: err.status === 404 ? null : err })
      })
    return () => ctrl.abort() // cancel the request if the page changes first
  }, [id])

  return state
}