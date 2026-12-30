import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import { Icon } from '../../components/common/Icon'
import { Confetti, LiveNote, StatusMark } from '../../components/common/Moments'
import { ErrorBox, EventBanner, EventStatusBadge, OrganizerPage, card, ghost, muted, primary } from '../../components/events/EventParts'
import useAsync from '../../hooks/useAsync'
import useLive from '../../hooks/useLive'
import { mediaUrl } from '../../api/client'
import { eventAction, getMyEvent } from '../../api/events'
import { AGES, EVENT_STATUS } from '../../data/eventForm'
import { publicUrl } from '../../data/links'
import { etb, fmtWhen } from '../../utils/eventFormat'

const STEPS = ['Draft', 'In review', 'Approved', 'Live']
const AT = { draft: 0, changes_required: 0, pending_review: 1, rejected: 1, approved: 2, published: 3, sold_out: 3, ended: 3 }
const NOTE_TITLE = { changes_required: 'What the team asked you to change', rejected: 'Why it was not approved', approved: 'Message from the team' }

// Shown once, at the moment the status changes in front of the organizer.
const MOMENT = {
  pending_review: { title: 'Sent for review', text: 'The BillEvents team will check your event before it goes live.' },
  approved: { title: 'Your event is approved', text: 'Publish it when you’re ready to start selling tickets.', party: true },
  published: { title: 'Your event is live', text: 'Customers can now find it on BillEvents and buy tickets.', party: true },
  changes_required: { title: 'The team asked for changes', text: 'Read their message, edit your event, then submit it again.', icon: 'file', tone: 'bg-orange-100 text-orange-900 dark:bg-orange-400/20 dark:text-orange-200' },
  rejected: { title: 'Your event wasn’t approved', text: 'The reason is in the message from the team.', icon: 'x', tone: 'bg-red-100 text-red-900 dark:bg-red-400/20 dark:text-red-200' },
}

function EventView({ appRef, slug }) {
  const { data: e, error, reload } = useAsync((o) => getMyEvent(appRef, slug, o), [appRef, slug])
  const location = useLocation()
  const navigate = useNavigate()
  const [busy, setBusy] = useState('')
  const [actionError, setActionError] = useState(null)
  const [moment, setMoment] = useState(location.state?.justSubmitted ? 'pending_review' : null)
  const inFlight = useRef(false)
  const before = useRef(null) // the last status we showed

  useEffect(() => { document.title = `${e?.title ?? 'Event'} — BillEvents` }, [e?.title])

  // Forget "just submitted", so a refresh doesn't celebrate again.
  useEffect(() => {
    if (location.state?.justSubmitted) navigate(location.pathname, { replace: true, state: null })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const status = e?.status
  useEffect(() => {
    if (!status) return
    if (before.current && before.current !== status) setMoment(status)
    before.current = status
  }, [status])

  // While the team is reviewing: look quietly, and reload only when something changed.
  useLive(async () => {
    const now = await getMyEvent(appRef, slug)
    if (now.status !== status) reload()
  }, status === 'pending_review')

  const run = async (action) => {
    if (inFlight.current) return
    inFlight.current = true
    setBusy(action); setActionError(null)
    try {
      await eventAction(appRef, slug, action)
      window.scrollTo({ top: 0, behavior: 'smooth' }) // the good news appears at the top
    } catch (err) {
      // 409 = the status changed since this page loaded; the reload below shows the truth
      if (err.status !== 409) setActionError(err)
    }
    reload()
    setBusy('')
    inFlight.current = false
  }

  const back = <Link to="/organizer/dashboard" className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}><Icon n="arrowleft" className="h-4 w-4" />Your events</Link>

  if (error) {
    return <>{back}<div className="mt-6"><ErrorBox title={error.status === 404 ? 'We couldn’t find this event' : 'We couldn’t load this event'} error={error.status === 404 ? { message: 'It may have been removed, or it belongs to another organizer.' } : error} onRetry={error.status === 404 ? undefined : reload} /></div></>
  }
  if (!e) return <>{back}<p role="status" className={`py-16 text-center ${muted}`}>Loading…</p></>

  const meta = EVENT_STATUS[e.status] ?? EVENT_STATUS.draft
  const at = AT[e.status] ?? 0
  const live = at === 3
  const stopped = e.status === 'rejected' || e.status === 'changes_required'
  const editable = e.status === 'draft' || e.status === 'changes_required'
  const images = e.images ?? []
  const total = e.tickets.reduce((sum, t) => sum + t.quantity, 0)
  const news = moment === e.status ? MOMENT[moment] : null
  const facts = [
    ['calendar', 'Starts', fmtWhen(e.startsAt)],
    e.endsAt && ['clock', 'Ends', fmtWhen(e.endsAt)],
    ['pin', 'Where', `${e.venue}, ${e.city}`],
    ['user', 'Who can attend', AGES.find((a) => a.value === e.minAge)?.label ?? 'All ages'],
  ].filter(Boolean)

  return (
    <>
      {back}

      {news && (
        <div key={moment} role="status" className={`${card} rise relative mt-5 flex flex-col items-center gap-5 p-6 text-center sm:flex-row sm:p-8 sm:text-left`}>
          {news.party && <Confetti />}
          <StatusMark icon={news.icon} tone={news.tone} className="" />
          <div>
            <p className="font-heading text-2xl font-bold">{news.title}</p>
            <p className={`mt-1 ${muted}`}>{news.text}</p>
          </div>
        </div>
      )}

      <div className="mt-5 grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className={`${card} overflow-hidden`}>
          <EventBanner category={e.category} image={mediaUrl(images[0]?.url)} className="h-48 sm:h-64" />
          <div className="p-6 sm:p-10">
            <EventStatusBadge status={e.status} />
            <h1 className="mt-3 font-heading text-3xl font-bold leading-tight sm:text-4xl">{e.title}</h1>

            <div className="mt-6 grid gap-4 sm:grid-cols-2">
              {facts.map(([icon, name, value]) => (
                <div key={name} className="flex items-start gap-3 rounded-2xl bg-mist p-4 dark:bg-navy">
                  <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-white text-teal dark:bg-navy-2 dark:text-aqua"><Icon n={icon} /></span>
                  <div className="min-w-0">
                    <p className={`text-xs ${muted}`}>{name}</p>
                    <p className="font-heading font-bold leading-snug">{value}</p>
                  </div>
                </div>
              ))}
            </div>

            <h2 className="mt-10 font-heading text-xl font-bold">About the event</h2>
            <p className={`mt-3 max-w-2xl whitespace-pre-line leading-relaxed ${muted}`}>{e.description}</p>
            {e.videoLink && (
              <a href={e.videoLink} target="_blank" rel="noreferrer" className={`${ghost} mt-5`}><Icon n="globe" className="h-4 w-4" />Watch the video</a>
            )}

            <h2 className="mt-10 font-heading text-xl font-bold">Photos</h2>
            {images.length === 0 ? (
              <p className={`mt-3 text-sm ${muted}`}>No photos yet.{editable ? ' Add a cover photo from Edit event.' : ''}</p>
            ) : (
              <ul className="mt-4 grid grid-cols-2 gap-4 sm:grid-cols-3">
                {images.map((img, i) => (
                  <li key={img.id} className="relative aspect-video overflow-hidden rounded-2xl bg-mist dark:bg-navy">
                    <a href={mediaUrl(img.url)} target="_blank" rel="noreferrer"><img src={mediaUrl(img.url)} alt={`Photo ${i + 1}`} loading="lazy" className="h-full w-full object-cover transition hover:scale-105 motion-reduce:hover:scale-100" /></a>
                    {i === 0 && <span className="absolute left-2 top-2 rounded-full bg-white px-2.5 py-0.5 text-xs font-bold text-navy shadow-sm">Cover</span>}
                  </li>
                ))}
              </ul>
            )}

            <div className="mt-10 flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="font-heading text-xl font-bold">Tickets</h2>
              <p className={`flex items-center gap-2 text-sm ${muted}`}><Icon n="eyeoff" className="h-4 w-4" />{total.toLocaleString('en-US')} for sale. Buyers never see quantities.</p>
            </div>
            <ul className="mt-4 grid gap-3">
              {e.tickets.map((t) => (
                <li key={t.id} className="flex items-center justify-between gap-4 rounded-2xl border border-navy/10 p-4 dark:border-white/10">
                  <div className="min-w-0">
                    <p className="font-heading font-bold">{t.name}</p>
                    <p className={`text-sm ${muted}`}>{[t.note, `${t.quantity.toLocaleString('en-US')} available`].filter(Boolean).join(', ')}</p>
                  </div>
                  <p className="shrink-0 font-heading font-bold tabular-nums">{etb(t.priceSantim)}</p>
                </li>
              ))}
            </ul>
          </div>
        </div>

        <aside className="grid gap-6 lg:sticky lg:top-24">
          <div className={`${card} p-6`}>
            <ol aria-label="Event progress" className="flex items-start">
              {STEPS.map((name, i) => {
                const done = i < at || live
                const current = i === at && !live
                return (
                  <li key={name} className="relative flex-1 text-center">
                    {i > 0 && <span aria-hidden="true" className={`absolute -left-1/2 top-4 h-0.5 w-full transition-colors duration-700 ${i <= at ? 'bg-navy dark:bg-white' : 'bg-navy/15 dark:bg-white/15'}`} />}
                    <span className={`relative z-10 mx-auto grid h-8 w-8 place-items-center rounded-full text-xs font-bold transition-colors duration-700 ${
                      done ? 'bg-navy text-white dark:bg-white dark:text-navy'
                      : current ? (stopped ? 'bg-orange-100 text-orange-900 ring-4 ring-orange-200 dark:bg-orange-400/20 dark:text-orange-200 dark:ring-orange-400/20' : 'bg-white text-navy ring-4 ring-navy/20 dark:bg-navy dark:text-white dark:ring-white/25')
                      : 'bg-mist text-mortar dark:bg-navy dark:text-white/50'}`}>
                      {done ? <Icon n="check" className="h-4 w-4" /> : current && stopped ? <Icon n={meta.icon} className="h-4 w-4" /> : i + 1}
                    </span>
                    <span className="mt-1.5 block text-xs font-bold">{name}</span>
                  </li>
                )
              })}
            </ol>

            <p className={`mt-6 text-sm ${muted}`}>{meta.text}</p>
            {e.status === 'pending_review' && <div className="mt-3"><LiveNote /></div>}

            {e.reviewNote && NOTE_TITLE[e.status] && (
              <div role="note" className="mt-4 rounded-xl border-l-4 border-orange-500 bg-orange-50 p-4 text-sm dark:bg-orange-400/10">
                <p className="font-bold">{NOTE_TITLE[e.status]}</p>
                <p className={`mt-1 ${muted}`}>{e.reviewNote}</p>
              </div>
            )}

            <div className="mt-6 grid gap-3">
              {editable && (
                <button type="button" onClick={() => run('submit')} disabled={!!busy} className={primary}>
                  {busy === 'submit' ? 'Submitting…' : e.status === 'draft' ? 'Submit for review' : 'Submit again'}{!busy && <Icon n="send" className="h-4 w-4" />}
                </button>
              )}
              {editable && <Link to={`/organizer/events/${e.id}/edit`} className={ghost}>Edit event</Link>}
              {e.status === 'approved' && (
                <button type="button" onClick={() => run('publish')} disabled={!!busy} className={primary}>
                  {busy === 'publish' ? 'Publishing…' : 'Publish event'}{!busy && <Icon n="globe" className="h-4 w-4" />}
                </button>
              )}
              {(e.status === 'published' || e.status === 'sold_out') && (
                <a href={publicUrl(`/events/${e.id}`)} target="_blank" rel="noreferrer" className={primary}><Icon n="eye" className="h-4 w-4" />See it on BillEvents</a>
              )}
            </div>

            {actionError && <div className="mt-4"><ErrorBox title="That didn’t work" error={actionError} /></div>}
          </div>

          <Link to="/organizer/events/new" className={ghost}><Icon n="plus" className="h-4 w-4" />Create another event</Link>
        </aside>
      </div>
    </>
  )
}

export default function EventViewPage(props) {
  const { slug } = useParams()
  return <OrganizerPage {...props}>{(ref) => <EventView appRef={ref} slug={slug} />}</OrganizerPage>
}