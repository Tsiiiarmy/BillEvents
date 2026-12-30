import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { getMyIdentity } from '../api/identity'

/**
 * What Fayda said about the signed-in account, always read from the server.
 * It is never kept in browser storage: it is personal data, and could be edited there.
 *
 * outcome = how the last trip to Fayda ended (?identity=verified|cancelled|expired|…).
 * onReturn runs once when the person has just come back from Fayda.
 */
export default function useIdentity({ onReturn } = {}) {
  const [params, setParams] = useSearchParams()
  const [outcome] = useState(() => params.get('identity'))
  const [state, setState] = useState({ person: null, loading: true, error: null })
  const [tick, setTick] = useState(0)

  useEffect(() => {
    if (!outcome) return
    onReturn?.()
    setParams({}, { replace: true }) // a refresh must not show the old message again
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    const ctrl = new AbortController()
    getMyIdentity({ signal: ctrl.signal })
      .then((r) => setState({ person: r?.verified ? r : null, loading: false, error: null }))
      .catch((error) => { if (!ctrl.signal.aborted) setState({ person: null, loading: false, error }) })
    return () => ctrl.abort()
  }, [tick])

  const reload = useCallback(() => {
    setState((s) => ({ ...s, loading: true, error: null }))
    setTick((n) => n + 1)
  }, [])

  return { ...state, outcome, reload }
}