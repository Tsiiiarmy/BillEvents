import { useEffect, useState } from 'react'

// Loads one thing from the API. Gives { data, error, loading, reload }.
// Old data stays on screen while a reload runs, so nothing flickers.
export default function useLoad(load, deps) {
  const [state, setState] = useState({ data: null, error: null, loading: true })
  const [tick, setTick] = useState(0)

  useEffect(() => {
    const ctrl = new AbortController()
    setState((s) => ({ ...s, loading: true, error: null }))
    load({ signal: ctrl.signal })
      .then((data) => setState({ data, error: null, loading: false }))
      .catch((error) => { if (!ctrl.signal.aborted) setState({ data: null, error, loading: false }) })
    return () => ctrl.abort() // left the page? cancel the request
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  return { ...state, reload: () => setTick((t) => t + 1) }
}