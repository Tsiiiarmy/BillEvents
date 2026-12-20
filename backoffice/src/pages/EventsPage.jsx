import { Link, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { btnGhost, btnGhostSm, card, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { getEventStats, listStaffEvents } from '../api/staff'
import { EVENT_STATUS, EVENT_STATUS_ORDER, category } from '../data/labels'
import { fmtDateTime } from '../utils/format'

const COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[minmax(0,2.2fr)_minmax(0,1fr)_minmax(0,1.4fr)_11rem_1rem]'

export default function EventsPage() {
  const [params, setParams] = useSearchParams()
  const status = EVENT_STATUS[params.get('status')] ? params.get('status') : 'pending_review'
  const stats = useLoad((o) => getEventStats(o), [status])
  const list = usePaged(
    (cursor, o) => listStaffEvents({ status, cursor }, o).then((r) => ({ items: r.items, next: r.nextCursor })),
    [status],
  )
  useTitle('Events')

  return (
    <>
      <PageHeader title="Events"
        text="Every event is reviewed before customers can see it. Soonest first, because those are the most urgent."
        right={<button type="button" onClick={() => { list.reload(); stats.reload() }} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh</button>} />

      <div className={`${card} mt-6 overflow-hidden`}>
        <div role="tablist" aria-label="Filter by status" className={`flex gap-1 overflow-x-auto border-b px-3 [scrollbar-width:none] ${line}`}>
          {EVENT_STATUS_ORDER.map((s) => {
            const on = s === status
            return (
              <button key={s} type="button" role="tab" aria-selected={on} onClick={() => setParams(s === 'pending_review' ? {} : { status: s })}
                className={`flex shrink-0 items-center gap-2 border-b-2 px-3 py-3.5 text-sm font-bold transition ${on ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {EVENT_STATUS[s].label}
                {stats.data && <span className={`rounded-md px-1.5 py-0.5 text-xs tabular-nums ${on ? 'bg-navy text-white dark:bg-white dark:text-navy' : 'bg-navy/5 dark:bg-white/10'}`}>{stats.data.events[s]}</span>}
              </button>
            )
          })}
        </div>

        <div aria-hidden="true" className={`hidden md:grid ${COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
          <span>Event</span><span>Category</span><span>Venue</span><span>Starts</span><span />
        </div>

        {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
          : list.state === 'loading' ? <Loading rows={5} />
          : list.items.length === 0 ? (
            <Empty art={status === 'pending_review' ? 'clear' : 'sheet'}
              title={status === 'pending_review' ? 'No events are waiting' : 'Nothing here yet'}
              text={status === 'pending_review' ? 'Events appear here when an organizer submits one for review.' : `No events are marked “${EVENT_STATUS[status].label}”.`} />
          ) : (
            <ul>
              {list.items.map((e) => (
                <li key={e.id} className={`border-b last:border-0 ${line}`}>
                  <Link to={`/events/${e.id}`} className={`group grid ${COLS} py-3.5 ${rowHover}`}>
                    <span className="min-w-0">
                      <span className="flex items-center gap-2">
                        <span className="truncate text-sm font-bold">{e.title}</span>
                        {e.featured && <Icon n="star" className="h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-300" />}
                        {e.featured && <span className="sr-only">featured</span>}
                      </span>
                      <span className={`block truncate text-xs ${muted}`}>{e.id}</span>
                    </span>
                    <span className="hidden truncate text-sm md:block">{category(e.category)}</span>
                    <span className="hidden truncate text-sm md:block">{e.venue}, {e.city}</span>
                    <span className={`text-right text-sm tabular-nums md:text-left ${muted}`}>{fmtDateTime(e.startsAt)}</span>
                    <Icon n="arrow" className={`hidden h-4 w-4 opacity-0 transition group-hover:opacity-100 md:block ${muted}`} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
      </div>

      {list.state !== 'error' && list.error && <ErrorState error={list.error} onRetry={list.more} />}
      {list.hasMore && (
        <div className="mt-5 text-center">
          <button type="button" onClick={list.more} disabled={list.state === 'more'} className={btnGhost}>
            {list.state === 'more' ? 'Loading…' : 'Show more'}
          </button>
        </div>
      )}
    </>
  )
}