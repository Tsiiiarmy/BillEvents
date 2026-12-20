import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Icon } from '../common/Icon'
import { Heading } from '../common/Heading'
import { EventCard } from './EventCard'
import { events as builtIn } from '../../data'
import { listEvents } from '../../api/events'
import useLanguage from '../../hooks/useLanguage'

/* ───────────── FEATURED EVENTS ───────────── */
export function Featured() {
  const { t } = useLanguage()
  // The landing page is the first thing people see, so it starts with the built-in
  // events and swaps in the server's list when it arrives. Never an empty row.
  const [events, setEvents] = useState(builtIn)

  useEffect(() => {
    const ctrl = new AbortController()
    listEvents({ featured: true, limit: 4 }, { signal: ctrl.signal })
      .then((res) => { if (res.events.length) setEvents(res.events) })
      .catch(() => { /* server unreachable: keep the built-in events */ })
    return () => ctrl.abort()
  }, [])

  return (
    <section id="discover" className="py-20">
      <div className="wrap">
        <Heading
          eyebrow={t('featured.eyebrow')}
          title={t('featured.title')}
          text={t('featured.text')}
          right={
            <Link
              to="/events"
              className="hidden items-center gap-2 text-sm font-bold text-teal hover:underline sm:flex dark:text-aqua"
            >
              {t('featured.viewAll')} <Icon n="arrow" className="h-4 w-4" />
            </Link>
          }
        />
        <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
          {events.map((e, i) => (
            <EventCard key={e.id} e={e} i={i} />
          ))}
        </div>
      </div>
    </section>
  )
}