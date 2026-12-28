import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { EventActions } from '../components/events/EventActions'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { btnGhostSm, card, divide, label, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import useSession from '../hooks/useSession'
import { API_URL } from '../api/client'
import { getStaffEvent } from '../api/staff'
import { EVENT_ACTION, category } from '../data/labels'
import { etb, fmtDateTime } from '../utils/format'

const SITE_URL = (import.meta.env.VITE_PUBLIC_SITE_URL ?? 'http://localhost:5173').replace(/\/$/, '')
const media = (path) => API_URL + path
const AGE = { 0: 'All ages', 18: '18 and over', 21: '21 and over' }

const Meta = ({ name, children }) => (
  <div><dt className={label}>{name}</dt><dd className="mt-0.5 text-sm font-bold">{children}</dd></div>
)

const Section = ({ icon, title, aside, children }) => (
  <section className={`${card} overflow-hidden`}>
    <h2 className={`flex items-center gap-2.5 border-b px-5 py-3.5 text-sm font-bold ${line}`}>
      <Icon n={icon} className={`h-4 w-4 ${muted}`} /><span className="flex-1">{title}</span>
      {aside && <span className={`font-medium ${muted}`}>{aside}</span>}
    </h2>
    {children}
  </section>
)

const CHECK = {
  ok: { icon: 'check', tone: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200' },
  warn: { icon: 'alert', tone: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200' },
}

// What a reviewer should look at. Built from the event itself, nothing invented.
const checklist = (e, stock) => [
  e.images.length
    ? { name: 'Photos', state: 'ok', text: `${e.images.length} uploaded. Check they show this event and nothing inappropriate.` }
    : { name: 'Photos', state: 'warn', text: 'No cover photo. The public card will show a colour and an icon.' },
  { name: 'Description', state: e.description.length >= 200 ? 'ok' : 'warn', text: `${e.description.length} characters. Read it for accuracy and promises the organizer can’t keep.` },
  { name: 'Tickets and stock', state: 'ok', text: `${e.tickets.length} ticket ${e.tickets.length === 1 ? 'type' : 'types'}, ${stock.toLocaleString('en-US')} for sale. Does the venue hold that many?` },
  e.videoLink
    ? { name: 'Video', state: 'warn', text: 'Hosted on another site. Open it and watch before approving.' }
    : { name: 'Video', state: 'ok', text: 'No video attached.' },
]

export default function EventReviewPage() {
  const { slug } = useParams()
  const ev = useLoad((o) => getStaffEvent(slug, o), [slug])
  const [notice, setNotice] = useState('')
  useTitle(ev.data?.title ?? slug)

    // The server enforces this. Here we only avoid offering a button it would refuse.
  const { session } = useSession()
  const canAct = ['owner', 'admin', 'events'].includes(session.role)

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

  const e = { ...ev.data, images: ev.data.images ?? [] }
  const isPublic = e.status === 'published' || e.status === 'sold_out'
  const lowest = e.tickets.length ? Math.min(...e.tickets.map((t) => t.priceSantim)) : null
  const stock = e.tickets.reduce((sum, t) => sum + (t.quantity ?? 0), 0)

  return (
    <>
      {back}

      <div className={`${card} mt-4 overflow-hidden`}>
        {e.images[0] && <img src={media(e.images[0].url)} alt="" className="h-48 w-full object-cover sm:h-64" />}
        <div className="p-5 sm:p-6">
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
          <dl className={`mt-5 grid grid-cols-2 gap-4 border-t pt-4 lg:grid-cols-4 ${line}`}>
            <Meta name="Starts">{fmtDateTime(e.startsAt)}</Meta>
            <Meta name="Ends">{e.endsAt ? fmtDateTime(e.endsAt) : 'Not given'}</Meta>
            <Meta name="Venue">{e.venue}, {e.city}</Meta>
            <Meta name="Category">{category(e.category)}</Meta>
            <Meta name="Who can attend">{AGE[e.minAge] ?? 'All ages'}</Meta>
            <Meta name="Tickets from">{lowest === null ? 'No tickets' : etb(lowest)}</Meta>
            <Meta name="Total for sale">{stock.toLocaleString('en-US')}</Meta>
            <Meta name="Last changed">{fmtDateTime(e.updatedAt)}</Meta>
          </dl>
        </div>
      </div>

      {notice && (
        <p role="status" className="mt-4 flex items-start gap-2.5 rounded-[10px] bg-navy px-4 py-3 text-sm font-medium text-white dark:bg-white dark:text-navy">
          <Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />{notice}
        </p>
      )}

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
        <div className="grid gap-6">
          <Section icon="camera" title="Photos" aside={`${e.images.length} of 6`}>
            {e.images.length === 0 ? <p className={`px-5 py-4 text-sm ${muted}`}>The organizer uploaded no photos.</p> : (
              <ul className="grid grid-cols-2 gap-3 p-5 sm:grid-cols-3">
                {e.images.map((img, i) => (
                  <li key={img.id}>
                    <a href={media(img.url)} target="_blank" rel="noreferrer" className="relative block aspect-video overflow-hidden rounded-[10px] bg-mist dark:bg-navy-3">
                      <img src={media(img.url)} alt={`Photo ${i + 1}, opens full size`} loading="lazy" className="h-full w-full object-cover" />
                      {i === 0 && <span className="absolute left-2 top-2 rounded-md bg-white px-2 py-0.5 text-xs font-bold text-navy shadow-sm">Cover</span>}
                    </a>
                    <p className={`mt-1 text-xs tabular-nums ${muted}`}>{img.width} × {img.height} px</p>
                  </li>
                ))}
              </ul>
            )}
          </Section>

          <Section icon="info" title="Description" aside={`${e.description.length} characters`}>
            <p className="max-w-2xl whitespace-pre-line px-5 py-4 text-sm leading-relaxed">{e.description || <span className={muted}>The organizer wrote no description.</span>}</p>
            {e.videoLink && (
              <p className={`flex flex-wrap items-center gap-3 border-t px-5 py-3.5 text-sm ${line}`}>
                <span className="font-bold">Video</span>
                <a href={e.videoLink} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate underline underline-offset-2">{e.videoLink}</a>
                <a href={e.videoLink} target="_blank" rel="noreferrer" className={btnGhostSm}><Icon n="eye" className="h-3.5 w-3.5" />Open and watch</a>
              </p>
            )}
          </Section>

          <Section icon="ticket" title="Ticket types and stock" aside="Quantities are hidden from buyers">
            {e.tickets.length === 0 ? <p className={`px-5 py-4 text-sm ${muted}`}>This event has no ticket types yet.</p> : (
              <>
                <div aria-hidden="true" className={`grid grid-cols-[minmax(0,1fr)_7rem_7rem] gap-4 border-b bg-mist/50 px-5 py-2.5 dark:bg-white/5 ${line} ${label}`}>
                  <span>Type</span><span className="text-right">Quantity</span><span className="text-right">Price</span>
                </div>
                <ul className={`px-5 ${divide}`}>
                  {e.tickets.map((t) => (
                    <li key={t.id} className="grid grid-cols-[minmax(0,1fr)_7rem_7rem] items-center gap-4 py-3">
                      <span className="min-w-0">
                        <span className="block text-sm font-bold">{t.name}</span>
                        {t.note && <span className={`block truncate text-xs ${muted}`}>{t.note}</span>}
                      </span>
                      <span className="text-right text-sm tabular-nums">{(t.quantity ?? 0).toLocaleString('en-US')}</span>
                      <span className="text-right text-sm font-bold tabular-nums">{etb(t.priceSantim)}</span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </Section>
        </div>

        <div className="grid gap-6">
          <section className={card}>
            <h2 className={`border-b px-5 py-3.5 text-sm font-bold ${line}`}>Review checklist</h2>
            <ul className={`px-5 ${divide}`}>
              {checklist(e, stock).map((c) => (
                <li key={c.name} className="flex items-start gap-3 py-3">
                  <span className={`mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-md ${CHECK[c.state].tone}`}><Icon n={CHECK[c.state].icon} className="h-3.5 w-3.5" /></span>
                  <span className="min-w-0 text-sm">
                    <span className="block font-bold">{c.name}</span>
                    <span className={`block text-xs ${muted}`}>{c.text}</span>
                  </span>
                </li>
              ))}
            </ul>
          </section>

          {canAct ? <EventActions key={`${e.status}-${e.featured}`} event={e} onDone={onDone} /> : (
            <section className={`${card} p-5`}>
              <h2 className="text-sm font-bold">Actions</h2>
              <p className={`mt-2 text-sm ${muted}`}>Your role can read events but not act on them.</p>
            </section>
          )}

          <section className={`${card} p-5`}>
            <h2 className="text-sm font-bold">History</h2>
            {e.history.length === 0 ? <p className={`mt-2 text-sm ${muted}`}>No action has been taken on this event.</p> : (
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