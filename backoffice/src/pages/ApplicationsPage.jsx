import { Link, useOutletContext, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhost, btnGhostSm, card, label, line, muted, rowHover } from '../components/ui/styles'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { listApplications } from '../api/staff'
import { STATUS, STATUS_ORDER, orgType } from '../data/labels'
import { fmtDate, initials, since } from '../utils/format'

const COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[minmax(0,2.2fr)_minmax(0,1.2fr)_minmax(0,1fr)_7rem_6.5rem_1rem]'
const LATE_AFTER_DAYS = 3 // placeholder until Compliance sets a real review target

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

      <div className={`${card} mt-6 overflow-hidden`}>
        <div role="tablist" aria-label="Filter by status" className={`flex gap-1 overflow-x-auto border-b px-3 [scrollbar-width:none] ${line}`}>
          {STATUS_ORDER.map((s) => {
            const on = s === status
            return (
              <button key={s} type="button" role="tab" aria-selected={on} onClick={() => setParams(s === 'pending' ? {} : { status: s })}
                className={`flex shrink-0 items-center gap-2 border-b-2 px-3 py-3.5 text-sm font-bold transition ${on ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {STATUS[s].label}
                {stats && <span className={`rounded-md px-1.5 py-0.5 text-xs tabular-nums ${on ? 'bg-navy text-white dark:bg-white dark:text-navy' : 'bg-navy/5 dark:bg-white/10'}`}>{stats.applications[s]}</span>}
              </button>
            )
          })}
        </div>

        <div aria-hidden="true" className={`hidden md:grid ${COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
          <span>Applicant</span><span>Type</span><span>City</span><span>Submitted</span>
          <span>{status === 'pending' ? 'Waiting' : 'Age'}</span><span />
        </div>

        {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
          : list.state === 'loading' ? <Loading rows={5} />
          : list.items.length === 0 ? (
            <Empty art={status === 'pending' ? 'clear' : 'sheet'}
              title={status === 'pending' ? 'The queue is clear' : 'Nothing here yet'}
              text={status === 'pending' ? 'New applications appear here the moment an organizer submits one.' : `No applications are marked “${STATUS[status].label}”.`} />
          ) : (
            <ul>
              {list.items.map((a) => {
                const late = status === 'pending' && Date.now() - new Date(a.submittedAt).getTime() > LATE_AFTER_DAYS * 864e5
                return (
                  <li key={a.ref} className={`border-b last:border-0 ${line}`}>
                    <Link to={`/applications/${a.ref}`} className={`group grid ${COLS} py-3.5 ${rowHover}`}>
                      <span className="flex min-w-0 items-center gap-3">
                        <span aria-hidden="true" className={`${avatar} h-9 w-9 text-xs`}>{initials(a.fullName)}</span>
                        <span className="min-w-0">
                          <span className="block truncate text-sm font-bold">{a.fullName}</span>
                          <span className={`block truncate text-xs ${muted}`}>{a.orgName ? `${a.orgName}, ` : ''}{a.ref}</span>
                        </span>
                      </span>
                      <span className="hidden truncate text-sm md:block">{orgType(a.organizerType)}</span>
                      <span className="hidden truncate text-sm md:block">{a.city}</span>
                      <span className={`hidden text-sm md:block ${muted}`}>{fmtDate(a.submittedAt)}</span>
                      <span>
                        <span className={`inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-bold tabular-nums ${late ? 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200' : 'bg-navy/5 dark:bg-white/10'}`}>
                          {late && <Icon n="alert" className="h-3.5 w-3.5" />}{since(a.submittedAt)}
                        </span>
                      </span>
                      <Icon n="arrow" className={`hidden h-4 w-4 opacity-0 transition group-hover:opacity-100 md:block ${muted}`} />
                    </Link>
                  </li>
                )
              })}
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