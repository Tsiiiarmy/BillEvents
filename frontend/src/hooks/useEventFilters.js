import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { listEvents } from '../api/events'
import useLanguage from './useLanguage'

// [value, translation key]. Values go in the URL, so they never change with language.
export const SORTS = [
  ['soonest', 'sort.soonest'],
  ['price-asc', 'sort.priceAsc'],
  ['price-desc', 'sort.priceDesc'],
]
export const PRICES = [
  ['any', 'price.any'],
  ['0-499', 'price.under500'],
  ['500-1500', 'price.mid'],
  ['1501-', 'price.over1500'],
]

const DEFAULTS = { q: '', category: 'All', city: 'All', price: 'any', sort: 'soonest' }

/**
 * All discovery logic lives here.
 * The SERVER filters by category and city. The browser then narrows that page by
 * search text, price and sort order, so searching in Amharic still works.
 */
export default function useEventFilters() {
  const [params, setParams] = useSearchParams()
  const { lang, tCategory } = useLanguage()
  const filters = Object.fromEntries(Object.keys(DEFAULTS).map((k) => [k, params.get(k) ?? DEFAULTS[k]]))
  const [state, setState] = useState({ events: [], loading: true, error: null })

  const setFilter = (key, value) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (!value || value === DEFAULTS[key]) next.delete(key)
        else next.set(key, value)
        return next
      },
      { replace: true },
    )

  const clear = () => setParams({}, { replace: true })
  const hasFilters = ['q', 'category', 'city', 'price'].some((k) => filters[k] !== DEFAULTS[k])

  // Ask the server whenever the category or city changes.
  useEffect(() => {
    const ctrl = new AbortController()
    setState((s) => ({ ...s, loading: true, error: null })) // keep the old cards until new ones arrive
    listEvents({ category: filters.category, city: filters.city }, { signal: ctrl.signal })
      .then(({ events }) => setState({ events, loading: false, error: null }))
      .catch((error) => { if (!ctrl.signal.aborted) setState({ events: [], loading: false, error }) })
    return () => ctrl.abort() // a newer choice cancels the older request
  }, [filters.category, filters.city])

  const results = useMemo(() => {
    const q = filters.q.trim().toLowerCase()
    const [min, max] =
      filters.price === 'any'
        ? [0, Infinity]
        : filters.price.split('-').map((n) => (n === '' ? Infinity : Number(n)))

    return state.events
      .filter(
        (e) =>
          !q ||
          // Translated category name too, so "ሙዚቃ" finds music events.
          [e.title, e.venue, e.city, e.cat, e.category, tCategory(e.category)].some((f) =>
            String(f ?? '').toLowerCase().includes(q),
          ),
      )
      .filter((e) => e.price >= min && e.price <= max)
      .sort((a, b) =>
        filters.sort === 'price-asc'
          ? a.price - b.price
          : filters.sort === 'price-desc'
            ? b.price - a.price
            : a.start.localeCompare(b.start),
      )
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.events, filters.q, filters.price, filters.sort, lang])

  return { filters, setFilter, clear, hasFilters, results, total: state.events.length, loading: state.loading, error: state.error }
}