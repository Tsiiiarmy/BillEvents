import { Link } from 'react-router-dom'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhost, card, label, line, muted, rowHover } from '../components/ui/styles'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { listAudit } from '../api/staff'
import { fmtDateTime, initials } from '../utils/format'

const COLS = 'items-center gap-x-4 gap-y-1.5 px-5 grid-cols-1 md:grid-cols-[10.5rem_minmax(0,11rem)_7.5rem_10.5rem_minmax(0,1fr)]'

export default function AuditPage() {
  const list = usePaged(
    (before, o) => listAudit({ before }, o).then((r) => ({ items: r.items, next: r.nextBefore })),
    [],
  )
  useTitle('Audit log')

  return (
    <>
      <PageHeader title="Audit log"
        text="Who decided what, and when. The database refuses any attempt to change or delete these lines." />

      <div className={`${card} mt-6 overflow-hidden`}>
        <div aria-hidden="true" className={`hidden md:grid ${COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
          <span>When</span><span>Reviewer</span><span>Application</span><span>Decision</span><span>Note</span>
        </div>

        {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
          : list.state === 'loading' ? <Loading rows={5} />
          : list.items.length === 0 ? <Empty art="sheet" title="Nothing recorded yet" text="The first decision on an application will appear here." />
          : (
            <ul>
              {list.items.map((r) => (
                <li key={r.id} className={`grid ${COLS} border-b py-3 text-sm last:border-0 ${line} ${rowHover}`}>
                  <span className={`tabular-nums ${muted}`}>{fmtDateTime(r.createdAt)}</span>
                  <span className="flex min-w-0 items-center gap-2.5">
                    <span aria-hidden="true" className={`${avatar} h-7 w-7 text-[11px]`}>{initials(r.reviewer)}</span>
                    <span className="truncate font-bold">{r.reviewer}</span>
                  </span>
                  <Link to={`/applications/${r.ref}`} className="font-bold underline-offset-4 hover:underline">{r.ref}</Link>
                  <span><StatusPill status={r.toStatus} /></span>
                  <span className={r.note ? '' : muted}>{r.note || 'No note'}</span>
                </li>
              ))}
            </ul>
          )}
      </div>

      {list.state !== 'error' && list.error && <ErrorState error={list.error} onRetry={list.more} />}
      {list.hasMore && (
        <div className="mt-5 text-center">
          <button type="button" onClick={list.more} disabled={list.state === 'more'} className={btnGhost}>
            {list.state === 'more' ? 'Loading…' : 'Show older'}
          </button>
        </div>
      )}
    </>
  )
}