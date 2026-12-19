import { Link, useOutletContext } from 'react-router-dom'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { btnPrimary, card, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import { listApplications, listAudit } from '../api/staff'
import { STATUS, STATUS_ORDER, orgType } from '../data/labels'
import { MODULES } from '../data/nav'
import { fmtDateTime, since } from '../utils/format'

const greeting = () => {
  const h = new Date().getHours()
  return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}

export default function DashboardPage() {
  const { session } = useSession()
  const { stats } = useOutletContext()
  const queue = useLoad((o) => listApplications({ status: 'pending', limit: 5 }, o), [])
  const recent = useLoad((o) => listAudit({ limit: 5 }, o), [])
  useTitle('Dashboard')

  const counts = stats?.applications
  const oldest = queue.data?.items[0]
  const live = MODULES.filter((m) => m.live).length

  return (
    <>
      <h1 className="font-heading text-3xl font-bold sm:text-4xl">{greeting()}, {session.name.split(' ')[0]}.</h1>

      <p className="mt-3 max-w-2xl text-lg">
        {!counts ? 'Checking the queue…'
          : counts.pending === 0 ? 'Nobody is waiting for a review. The queue is clear.'
          : <>{counts.pending} {counts.pending === 1 ? 'application is' : 'applications are'} waiting for review.{oldest && <> The oldest has waited <b>{since(oldest.submittedAt)}</b>.</>}</>}
      </p>
      {oldest && <Link to={`/applications/${oldest.ref}`} className={`${btnPrimary} mt-5`}>Review the oldest</Link>}

      <dl className="mt-10 flex flex-wrap gap-x-12 gap-y-5">
        {STATUS_ORDER.map((s) => (
          <Link key={s} to={s === 'pending' ? '/applications' : `/applications?status=${s}`} className="group">
            <dd className="font-heading text-3xl font-bold tabular-nums">{counts ? counts[s] : '–'}</dd>
            <dt className={`mt-0.5 text-sm group-hover:underline ${muted}`}>{STATUS[s].label}</dt>
          </Link>
        ))}
      </dl>

      <div className="mt-10 grid gap-6 lg:grid-cols-2">
        <section className={card}>
          <h2 className={`border-b px-5 py-4 font-heading font-bold ${line}`}>Waiting longest</h2>
          {queue.error ? <ErrorState error={queue.error} onRetry={queue.reload} />
            : !queue.data ? <Loading rows={3} />
            : queue.data.items.length === 0 ? <Empty title="Nothing to review" text="New applications appear here the moment an organizer submits one." />
            : (
              <ul>
                {queue.data.items.map((a) => (
                  <li key={a.ref} className={`border-b last:border-0 ${line}`}>
                    <Link to={`/applications/${a.ref}`} className="flex items-center justify-between gap-4 px-5 py-3.5 transition hover:bg-navy/5 dark:hover:bg-white/5">
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-bold">{a.fullName}</span>
                        <span className={`block truncate text-xs ${muted}`}>{orgType(a.organizerType)}, {a.city}</span>
                      </span>
                      <span className="shrink-0 text-sm font-bold tabular-nums">{since(a.submittedAt)}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            )}
        </section>

        <section className={card}>
          <h2 className={`border-b px-5 py-4 font-heading font-bold ${line}`}>Latest decisions</h2>
          {recent.error ? <ErrorState error={recent.error} onRetry={recent.reload} />
            : !recent.data ? <Loading rows={3} />
            : recent.data.items.length === 0 ? <Empty title="No decisions yet" text="Each approval, change request and rejection is listed here with the reviewer’s name." />
            : (
              <ul>
                {recent.data.items.map((r) => (
                  <li key={r.id} className={`border-b last:border-0 ${line}`}>
                    <Link to={`/applications/${r.ref}`} className="flex items-center justify-between gap-4 px-5 py-3.5 transition hover:bg-navy/5 dark:hover:bg-white/5">
                      <span className="min-w-0">
                        <span className="block truncate text-sm"><b>{r.reviewer}</b> decided {r.ref}</span>
                        <span className={`block text-xs ${muted}`}>{fmtDateTime(r.createdAt)}</span>
                      </span>
                      <StatusPill status={r.toStatus} />
                    </Link>
                  </li>
                ))}
              </ul>
            )}
        </section>
      </div>

      <p className={`mt-10 max-w-2xl text-sm ${muted}`}>
        {live} of {MODULES.length} back office modules work with real data today. The others are in the menu, marked “planned”, and each one says what it is waiting for.
      </p>
    </>
  )
}