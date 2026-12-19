import { Link } from 'react-router-dom'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { btnGhost, card, line, muted } from '../components/ui/styles'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { listAudit } from '../api/staff'
import { fmtDateTime } from '../utils/format'

const COLS = 'items-start gap-4 px-5 grid-cols-1 md:grid-cols-[10rem_9rem_7rem_10rem_minmax(0,1fr)]'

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
        <div aria-hidden="true" className={`hidden md:grid ${COLS} border-b py-3 text-xs font-bold ${line} ${muted}`}>
          <span>When</span><span>Reviewer</span><span>Application</span><span>Decision</span><span>Note</span>
        </div>

        {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
          : list.state === 'loading' ? <Loading rows={5} />
          : list.items.length === 0 ? <Empty title="Nothing recorded yet" text="The first decision on an application will appear here." />
          : (
            <ul>
              {list.items.map((r) => (
                <li key={r.id} className={`grid ${COLS} border-b py-3.5 text-sm last:border-0 ${line}`}>
                  <span className={muted}>{fmtDateTime(r.createdAt)}</span>
                  <span className="truncate font-bold">{r.reviewer}</span>
                  <Link to={`/applications/${r.ref}`} className="font-bold underline underline-offset-2">{r.ref}</Link>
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