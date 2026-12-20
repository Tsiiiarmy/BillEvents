import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { EventActions } from '../components/events/EventActions'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { btnGhostSm, card, divide, label, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import { getStaffEvent } from '../api/staff'
import { EVENT_ACTION, category } from '../data/labels'
import { etb, fmtDateTime } from '../utils/format'

const SITE_URL = (import.meta.env.VITE_PUBLIC_SITE_URL ?? 'http://localhost:5173').replace(/\/$/, '')

const Meta = ({ name, children }) => (
  <div><dt className={label}>{name}</dt><dd className="mt-0.5 text-sm font-bold">{children}</dd></div>
)

export default function EventReviewPage() {
  const { slug } = useParams()
  const ev = useLoad((o) => getStaffEvent(slug, o), [slug])
  const [notice, setNotice] = useState('')
  useTitle(ev.data?.title ?? slug)

  const onDone = ({ conflict }) => {
    setNotice(conflict
      ? 'Someone else changed this event a moment ago. This is the latest version.'
      : 'Saved and recorded in the event’s history.')
    ev.reload()
  }

  const back = (
    <Link to="/events" className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}>
      <Icon n="arrowleft" className="h-4 w-4" />All events
    </Link>
  )

  if (ev.error?.status === 404) return <>{back}<div className={`${card} mt-4`}><Empty art="sheet" title="No event has this address" text={`Check “${slug}” and try again.`} /></div></>
  if (ev.error) return <>{back}<div className={`${card} mt-4`}><ErrorState error={ev.error} onRetry={ev.reload} /></div></>
  if (!ev.data) return <>{back}<div className={`${card} mt-4`}><Loading rows={6} /></div></>

  const e = ev.data
  const isPublic = e.status === 'published' || e.status === 'sold_out'
  const lowest = e.tickets.length ? Math.min(...e.tickets.map((t) => t.priceSantim)) : null

  return (
    <>
      {back}

      <div className={`${card} mt-4 p-5 sm:p-6`}>
        <div className="flex flex-wrap items-start gap-4">
          <div className="min-w-0 flex-1">
            <h1 className="text-2xl font-bold tracking-tight">{e.title}</h1>
            <p className={`mt-0.5 truncate text-sm ${muted}`}>{e.id}</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {e.featured && <span className="inline-flex items-center gap-1.5 rounded-md bg-amber-100 px-2 py-1 text-xs font-bold text-amber-900 dark:bg-amber-400/20 dark:text-amber-200"><Icon n="star" className="h-3.5 w-3.5" />Featured</span>}
            <StatusPill kind="event" status={e.status} />
            {isPublic && <a href={`${SITE_URL}/events/${e.id}`} target="_blank" rel="noreferrer" className={btnGhostSm}><Icon n="globe" className="h-3.5 w-3.5" />View on website</a>}
          </div>
        </div>
        <dl className={`mt-5 grid grid-cols-2 gap-4 border-t pt-4 sm:grid-cols-4 ${line}`}>
          <Meta name="Starts">{fmtDateTime(e.startsAt)}</Meta>
          <Meta name="Venue">{e.venue}, {e.city}</Meta>
          <Meta name="Category">{category(e.category)}</Meta>
          <Meta name="Tickets from">{lowest === null ? 'No tickets' : etb(lowest)}</Meta>
        </dl>
      </div>

      {notice && (
        <p role="status" className="mt-4 flex items-start gap-2.5 rounded-[10px] bg-navy px-4 py-3 text-sm font-medium text-white dark:bg-white dark:text-navy">
          <Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />{notice}
        </p>
      )}

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
        <div className="grid gap-6">
          <section className={card}>
            <h2 className={`flex items-center gap-2.5 border-b px-5 py-3.5 text-sm font-bold ${line}`}><Icon n="info" className={`h-4 w-4 ${muted}`} />Description</h2>
            <p className="max-w-2xl px-5 py-4 text-sm leading-relaxed">{e.description || <span className={muted}>The organizer wrote no description.</span>}</p>
          </section>

          <section className={`${card} overflow-hidden`}>
            <h2 className={`flex items-center gap-2.5 border-b px-5 py-3.5 text-sm font-bold ${line}`}><Icon n="ticket" className={`h-4 w-4 ${muted}`} />Ticket tiers</h2>
            {e.tickets.length === 0 ? <p className={`px-5 py-4 text-sm ${muted}`}>This event has no ticket tiers yet.</p> : (
              <ul className={`px-5 ${divide}`}>
                {e.tickets.map((t) => (
                  <li key={t.id} className="flex items-center justify-between gap-4 py-3">
                    <span className="min-w-0">
                      <span className="block text-sm font-bold">{t.name}</span>
                      <span className={`block text-xs ${muted}`}>{t.note}</span>
                    </span>
                    <span className="shrink-0 text-sm font-bold tabular-nums">{etb(t.priceSantim)}</span>
                  </li>
                ))}
              </ul>
            )}
            <p className={`border-t px-5 py-3 text-xs ${line} ${muted}`}>Inventory, ticket waves and the organizer’s details are not connected yet.</p>
          </section>
        </div>

        <div className="grid gap-6">
          <EventActions key={`${e.status}-${e.featured}`} event={e} onDone={onDone} />

          <section className={`${card} p-5`}>
            <h2 className="text-sm font-bold">History</h2>
            {e.history.length === 0 ? <p className={`mt-2 text-sm ${muted}`}>No staff action has been taken on this event.</p> : (
              <ol className="mt-3 grid gap-4">
                {e.history.map((r) => (
                  <li key={r.id} className={`border-l-2 pl-4 ${line}`}>
                    <p className="text-sm"><b>{r.reviewer}</b> {EVENT_ACTION[r.action] ?? r.action} this event</p>
                    <p className={`text-xs ${muted}`}>{fmtDateTime(r.createdAt)}</p>
                    {r.note && <p className={`mt-1 text-sm ${muted}`}>{r.note}</p>}
                  </li>
                ))}
              </ol>
            )}
          </section>
        </div>
      </div>
    </>
  )
}