import { Link, useOutletContext } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { avatar, btnPrimary, card, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import { listApplications, listAudit } from '../api/staff'
import { STATUS, STATUS_ORDER, orgType } from '../data/labels'
import { MODULES, ROLES, can, moduleById } from '../data/nav'
import { initials, since } from '../utils/format'

const greeting = () => {
  const h = new Date().getHours()
  return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}
const VERB = { approved: 'approved', changes_required: 'asked for changes on', rejected: 'rejected' }
const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const tile = `bg-white dark:bg-navy-2 ${rowHover}`

function ReviewQueue({ onOldest }) {
  const queue = useLoad((o) => listApplications({ status: 'pending', limit: 5 }, o).then((r) => { onOldest(r.items[0] ?? null); return r }), [])
  return (
    <section className={`${card} overflow-hidden`}>
      <div className={`flex items-center justify-between border-b px-5 py-4 ${line}`}>
        <h2 className="font-bold">Review queue</h2>
        <Link to="/applications" className="text-sm font-bold underline-offset-4 hover:underline">View all</Link>
      </div>
      {queue.error ? <ErrorState error={queue.error} onRetry={queue.reload} />
        : !queue.data ? <Loading rows={3} />
        : queue.data.items.length === 0 ? <Empty title="The queue is clear" text="New applications appear here the moment an organizer submits one." />
        : (
          <ul>
            {queue.data.items.map((a) => (
              <li key={a.ref} className={`border-b last:border-0 ${line}`}>
                <Link to={`/applications/${a.ref}`} className={`flex items-center gap-3 px-5 py-3.5 ${rowHover}`}>
                  <span aria-hidden="true" className={`${avatar} h-9 w-9 text-xs`}>{initials(a.fullName)}</span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-bold">{a.fullName}</span>
                    <span className={`block truncate text-xs ${muted}`}>{orgType(a.organizerType)}, {a.city}</span>
                  </span>
                  <span className="shrink-0 rounded-md bg-navy/5 px-2 py-1 text-xs font-bold tabular-nums dark:bg-white/10">{since(a.submittedAt)}</span>
                </Link>
              </li>
            ))}
          </ul>
        )}
    </section>
  )
}

function LatestDecisions() {
  const recent = useLoad((o) => listAudit({ limit: 6 }, o), [])
  return (
    <section className={`${card} overflow-hidden`}>
      <div className={`flex items-center justify-between border-b px-5 py-4 ${line}`}>
        <h2 className="font-bold">Latest decisions</h2>
        <Link to="/audit" className="text-sm font-bold underline-offset-4 hover:underline">Audit log</Link>
      </div>
      {recent.error ? <ErrorState error={recent.error} onRetry={recent.reload} />
        : !recent.data ? <Loading rows={3} />
        : recent.data.items.length === 0 ? <Empty art="sheet" title="No decisions yet" text="Each decision is listed here with the reviewer’s name." />
        : (
          <ul>
            {recent.data.items.map((r) => (
              <li key={r.id} className={`border-b last:border-0 ${line}`}>
                <Link to={`/applications/${r.ref}`} className={`flex items-start gap-3 px-5 py-3.5 ${rowHover}`}>
                  <span className={`mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-lg ${STATUS[r.toStatus]?.tone ?? ''}`}><Icon n={STATUS[r.toStatus]?.icon ?? 'info'} className="h-3.5 w-3.5" /></span>
                  <span className="min-w-0 flex-1 text-sm">
                    <span className="block"><b>{r.reviewer}</b> {VERB[r.toStatus] ?? 'updated'} <b>{r.ref}</b></span>
                    <span className={`block text-xs ${muted}`}>{since(r.createdAt)} ago</span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
    </section>
  )
}

export default function DashboardPage() {
  const { session } = useSession()
  const { stats } = useOutletContext()
  useTitle('Dashboard')

  // What this role may see decides what this page even asks the server for.
  const canApplications = can(session.role, moduleById('applications'))
  const canAudit = can(session.role, moduleById('audit'))
  const counts = stats?.applications
  const modules = MODULES.filter((m) => m.id !== 'dashboard' && can(session.role, m))
  const live = modules.filter((m) => m.live).length

  // The queue tells us its oldest item; a plain variable inside state would re-fetch, so use the outlet's stats instead.
  const oldestRef = { current: null }

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className={`text-sm ${muted}`}>
            {new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}, signed in as {ROLES[session.role]}
          </p>
          <h1 className="mt-1 text-[2rem] font-bold leading-tight tracking-tight">{greeting()}, {session.name.split(' ')[0]}</h1>
        </div>
        {canApplications && counts?.pending > 0 && (
          <Link to="/applications" className={btnPrimary}>Review waiting applications<Icon n="arrow" className="h-4 w-4" /></Link>
        )}
      </div>

      <div className={`${tiles} mt-8 sm:grid-cols-2 xl:grid-cols-4`}>
        {STATUS_ORDER.map((s) => {
          const inner = (
            <>
              <div className="flex items-center justify-between gap-3">
                <span className={label}>{STATUS[s].label}</span>
                <span className={`grid h-8 w-8 place-items-center rounded-lg ${STATUS[s].tone}`}><Icon n={STATUS[s].icon} className="h-4 w-4" /></span>
              </div>
              <p className="mt-2 text-4xl font-bold tabular-nums tracking-tight">{counts ? counts[s] : '–'}</p>
              <p className={`mt-1 text-xs ${muted}`}>Organizer applications</p>
            </>
          )
          return canApplications
            ? <Link key={s} to={s === 'pending' ? '/applications' : `/applications?status=${s}`} className={`${tile} p-5`}>{inner}</Link>
            : <div key={s} className="bg-white p-5 dark:bg-navy-2">{inner}</div>
        })}
      </div>

      {(canApplications || canAudit) && (
        <div className={`mt-6 grid items-start gap-6 ${canApplications && canAudit ? 'xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]' : ''}`}>
          {canApplications && <ReviewQueue onOldest={(a) => { oldestRef.current = a }} />}
          {canAudit && <LatestDecisions />}
        </div>
      )}

      <section className="mt-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="font-bold">What you can open</h2>
          <div className="flex items-center gap-3">
            <span className={`text-sm ${muted}`}>{live} of {modules.length} connected to real data</span>
            <span aria-hidden="true" className="h-1.5 w-28 overflow-hidden rounded-full bg-navy/10 dark:bg-white/10">
              <span className="block h-full rounded-full bg-navy dark:bg-white" style={{ width: `${modules.length ? (live / modules.length) * 100 : 0}%` }} />
            </span>
          </div>
        </div>
        <div className={`${tiles} mt-3 sm:grid-cols-2`}>
          {modules.map((m) => (
            <Link key={m.id} to={m.path} className={`${tile} flex items-center gap-3 px-4 py-3`}>
              <span className="grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n={m.icon} className="h-4 w-4" /></span>
              <span className="min-w-0 flex-1 truncate text-sm font-medium">{m.label}</span>
              <span className={`inline-flex shrink-0 items-center gap-1.5 text-xs font-medium ${m.live ? 'text-emerald-800 dark:text-emerald-300' : muted}`}>
                <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${m.live ? 'bg-emerald-500' : 'border border-current'}`} />{m.live ? 'Live' : 'Planned'}
              </span>
            </Link>
          ))}
        </div>
        <p className={`mt-3 text-xs ${muted}`}>Your role decides this list. The server checks it again on every request.</p>
      </section>
    </>
  )
}