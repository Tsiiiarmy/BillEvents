import { useEffect, useRef, useState } from 'react'

// Loads a list page by page with a bookmark (cursor).
// fetchPage(bookmark, opts) must return { items, next }; next is empty on the last page.
export default function usePaged(fetchPage, deps) {
  const [items, setItems] = useState([])
  const [next, setNext] = useState(null)
  const [state, setState] = useState('loading') // loading | ready | more | error
  const [error, setError] = useState(null)
  const [tick, setTick] = useState(0)
  const run = useRef(0) // which load is the current one

  useEffect(() => {
    const ctrl = new AbortController()
    const mine = ++run.current
    setState('loading'); setItems([]); setNext(null); setError(null)
    fetchPage(null, { signal: ctrl.signal })
      .then((p) => { if (mine === run.current) { setItems(p.items); setNext(p.next || null); setState('ready') } })
      .catch((err) => { if (!ctrl.signal.aborted) { setError(err); setState('error') } })
    return () => ctrl.abort()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  const more = async () => {
    if (!next || state !== 'ready') return
    const mine = run.current
    setState('more'); setError(null)
    try {
      const p = await fetchPage(next)
      if (mine !== run.current) return // the filter changed while we waited: drop this page
      setItems((prev) => [...prev, ...p.items]); setNext(p.next || null)
    } catch (err) {
      if (mine === run.current) setError(err) // keep the rows we already have
    }
    if (mine === run.current) setState('ready')
  }

  return { items, state, error, hasMore: !!next, more, reload: () => setTick((t) => t + 1) }
}