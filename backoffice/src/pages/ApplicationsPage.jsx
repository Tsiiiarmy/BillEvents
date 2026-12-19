import { Link, useOutletContext, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { btnGhost, btnGhostSm, card, line, muted } from '../components/ui/styles'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { listApplications } from '../api/staff'
import { STATUS, STATUS_ORDER, orgType } from '../data/labels'
import { fmtDate, since } from '../utils/format'

const COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[minmax(0,2fr)_minmax(0,1.2fr)_minmax(0,1fr)_7rem_6rem]'

export default function ApplicationsPage() {
  const [params, setParams] = useSearchParams()
  const status = STATUS[params.get('status')] ? params.get('status') : 'pending' // the filter lives in the URL
  const { stats } = useOutletContext()
  const list = usePaged(
    (cursor, o) => listApplications({ status, cursor }, o).then((r) => ({ items: r.items, next: r.nextCursor })),
    [status],
  )
  useTitle('Organizer applications')

  return (
    <>
      <PageHeader title="Organizer applications"
        text="Oldest first, so nobody waits longer than they should. Open one to read it and decide."
        right={<button type="button" onClick={list.reload} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh</button>} />

      <div className="mt-6 flex gap-2 overflow-x-auto pb-1">
        {STATUS_ORDER.map((s) => (
          <button key={s} type="button" aria-pressed={s === status} onClick={() => setParams(s === 'pending' ? {} : { status: s })}
            className={`inline-flex shrink-0 items-center gap-2 rounded-full px-4 py-2 text-sm font-bold transition ${s === status ? 'bg-navy text-white dark:bg-white dark:text-navy' : 'border border-navy/15 hover:bg-navy/5 dark:border-white/20 dark:hover:bg-white/10'}`}>
            {STATUS[s].label}
            {stats && <span className={`text-xs tabular-nums ${s === status ? 'opacity-70' : muted}`}>{stats.applications[s]}</span>}
          </button>
        ))}
      </div>

      <div className={`${card} mt-4 overflow-hidden`}>
        <div aria-hidden="true" className={`hidden md:grid ${COLS} border-b py-3 text-xs font-bold ${line} ${muted}`}>
          <span>Applicant</span><span>Type</span><span>City</span><span>Submitted</span>
          <span className="text-right">{status === 'pending' ? 'Waiting' : 'Age'}</span>
        </div>

        {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
          : list.state === 'loading' ? <Loading rows={5} />
          : list.items.length === 0 ? (
            <Empty title={status === 'pending' ? 'The queue is clear' : 'Nothing here'}
              text={status === 'pending' ? 'New applications appear here the moment an organizer submits one.' : `No applications are marked “${STATUS[status].label}”.`} />
          ) : (
            <ul>
              {list.items.map((a) => (
                <li key={a.ref} className={`border-b last:border-0 ${line}`}>
                  <Link to={`/applications/${a.ref}`} className={`grid ${COLS} py-4 transition hover:bg-navy/5 dark:hover:bg-white/5`}>
                    <span className="min-w-0">
                      <span className="block truncate font-bold">{a.fullName}</span>
                      <span className={`block truncate text-xs ${muted}`}>{a.orgName ? `${a.orgName}, ` : ''}{a.ref}</span>
                    </span>
                    <span className="hidden truncate text-sm md:block">{orgType(a.organizerType)}</span>
                    <span className="hidden truncate text-sm md:block">{a.city}</span>
                    <span className={`hidden text-sm md:block ${muted}`}>{fmtDate(a.submittedAt)}</span>
                    <span className="text-right text-sm font-bold tabular-nums">{since(a.submittedAt)}</span>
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