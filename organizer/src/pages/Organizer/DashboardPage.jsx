import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import { Icon } from '../../components/common/Icon'
import { ErrorBox, EventBanner, EventStatusBadge, OrganizerPage, card, muted, primary } from '../../components/events/EventParts'
import useAsync from '../../hooks/useAsync'
import useLive from '../../hooks/useLive'
import { listMyEvents } from '../../api/events'
import { fmtWhen } from '../../utils/eventFormat'
import { mediaUrl } from '../../api/client'

function MyEvents({ appRef }) {
  const { data, error, reload } = useAsync((o) => listMyEvents(appRef, o), [appRef])
  const items = data?.items ?? []
  const count = (...statuses) => items.filter((e) => statuses.includes(e.status)).length

    // While an event is in review, watch for the team's decision.
  useLive(async () => {
    const now = await listMyEvents(appRef)
    const seen = (list) => list.map((x) => `${x.id}:${x.status}`).join()
    if (seen(now.items ?? []) !== seen(items)) reload()
  }, items.some((x) => x.status === 'pending_review'))

  const tiles = [
    ['Drafts', count('draft', 'changes_required'), 'file'],
    ['In review', count('pending_review'), 'clock'],
    ['Approved', count('approved'), 'check'],
    ['Live', count('published', 'sold_out'), 'globe'],
  ]

  useEffect(() => { document.title = 'Your events — BillEvents' }, [])

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-heading text-3xl font-bold sm:text-4xl">Your events</h1>
          <p className={`mt-2 max-w-xl ${muted}`}>Create an event, send it for review, and publish it once the BillEvents team approves.</p>
        </div>
        <Link to="/organizer/events/new" className={primary}><Icon n="plus" className="h-4 w-4" />Create event</Link>
      </div>

      {error ? <div className="mt-8"><ErrorBox title="We couldn’t load your events" error={error} onRetry={reload} /></div>
        : !data ? <p role="status" className={`mt-16 text-center ${muted}`}>Loading your events…</p>
        : items.length === 0 ? (
          <div className={`${card} mt-8 px-6 py-16 text-center`}>
            <span className="mx-auto grid h-20 w-20 place-items-center rounded-full bg-linear-to-br from-navy via-[#3364AA] to-aqua text-white">
              <Icon n="ticket" className="h-9 w-9" />
            </span>
            <h2 className="mt-6 font-heading text-2xl font-bold">Create your first event</h2>
            <p className={`mx-auto mt-2 max-w-md ${muted}`}>Add the details and your ticket types. It takes a few minutes, and you can save a draft and finish later.</p>
            <Link to="/organizer/events/new" className={`${primary} mt-7`}><Icon n="plus" className="h-4 w-4" />Create event</Link>
          </div>
        ) : (
          <>
            <dl className="mt-8 grid grid-cols-2 gap-4 lg:grid-cols-4">
              {tiles.map(([name, n, icon]) => (
                <div key={name} className={`${card} flex items-center gap-4 p-5`}>
                  <span className="grid h-11 w-11 shrink-0 place-items-center rounded-2xl bg-mist text-navy dark:bg-navy dark:text-white"><Icon n={icon} className="h-5 w-5" /></span>
                  <div>
                    <dd className="font-heading text-2xl font-bold tabular-nums">{n}</dd>
                    <dt className={`text-sm ${muted}`}>{name}</dt>
                  </div>
                </div>
              ))}
            </dl>

            <ul className="mt-8 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {items.map((e, i) => (
                <li key={e.id} className="rise" style={{ '--d': `${Math.min(i, 8) * 60}ms` }}>
                  <Link to={`/organizer/events/${e.id}`} className={`${card} group block h-full overflow-hidden transition hover:-translate-y-1 motion-reduce:hover:translate-y-0`}>
                    <EventBanner category={e.category} image={mediaUrl(e.imageUrl)} className="h-36" />
                    <div className="p-5">
                      <EventStatusBadge status={e.status} />
                      <h2 className="mt-3 line-clamp-2 font-heading text-lg font-bold leading-snug">{e.title}</h2>
                      <p className={`mt-3 flex items-center gap-2 text-sm ${muted}`}><Icon n="calendar" className="h-4 w-4 shrink-0" />{fmtWhen(e.startsAt)}</p>
                      <p className={`mt-1.5 flex items-center gap-2 text-sm ${muted}`}><Icon n="pin" className="h-4 w-4 shrink-0" /><span className="truncate">{e.venue}, {e.city}</span></p>
                    </div>
                  </Link>
                </li>
              ))}
            </ul>
          </>
        )}
    </>
  )
}

export default function DashboardPage(props) {
  return <OrganizerPage {...props}>{(ref) => <MyEvents appRef={ref} />}</OrganizerPage>
}