import { Link, useOutletContext } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { avatar, btnPrimary, card, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import {
  getEventStats, getOrderStats, getUserStats,
  listApplications, listAudit, listEventAudit, listOrders, listStaffEvents,
} from '../api/staff'
import { EVENT_ACTION, STATUS, category, orgType } from '../data/labels'
import { ORDER_STATUS } from '../data/orders'
import { MODULES, ROLES, can, moduleById } from '../data/nav'
import { etb, fmtDate, initials, since } from '../utils/format'

const greeting = () => {
  const h = new Date().getHours()
  return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening'
}
const num = (n) => (n ?? 0).toLocaleString('en-US')
const APP_VERB = { approved: 'approved', changes_required: 'asked for changes on', rejected: 'rejected', pending: 'resubmitted' }
const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const tile = `bg-white dark:bg-navy-2 ${rowHover}`
const chip = 'grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-navy/5 dark:bg-white/10'

// ─── Number cards: one per area this role may open ───

// load is { data, error }. big and small turn the data into the two lines of text.
function Stat({ to, name, icon, load, big, small }) {
  const ready = !!load.data
  return (
    <Link to={to} className={`${card} ${rowHover} block p-5`}>
      <div className="flex items-center justify-between gap-3">
        <span className={label}>{name}</span>
        <span className={chip}><Icon n={icon} className="h-4 w-4" /></span>
      </div>
      <p className="mt-2 truncate text-3xl font-bold tabular-nums tracking-tight">{ready ? big(load.data) : '–'}</p>
      <p className={`mt-1 text-xs ${muted}`}>{load.error ? 'This number didn’t load' : ready ? small(load.data) : ' '}</p>
    </Link>
  )
}

function EventStat() {
  const load = useLoad((o) => getEventStats(o).then((r) => r.events), [])
  return <Stat to="/events" name="Events waiting for review" icon="calendar" load={load}
    big={(e) => num(e.pending_review)}
    small={(e) => `${num(e.published + e.sold_out)} on the website, ${num(e.approved)} approved and not yet published`} />
}

function OrderStats({ ticketsTo }) {
  const load = useLoad((o) => getOrderStats(o), [])
  return (
    <>
      <Stat to="/orders?status=paid" name="Paid orders" icon="ticket" load={load}
        big={(s) => num(s.paidOrders)}
        small={(s) => `${num(s.openHolds)} unpaid ${s.openHolds === 1 ? 'hold' : 'holds'} open right now`} />
      <Stat to="/orders?status=paid" name="Paid by customers" icon="wallet" load={load}
        big={(s) => etb(s.paidSantim)}
        small={(s) => `${etb(s.feeSantim)} of it is service fees. Payment is simulated.`} />
      <Stat to={ticketsTo} name="Tickets issued" icon="scan" load={load}
        big={(s) => num(s.ticketsIssued)}
        small={(s) => `${num(s.ticketsUsed)} checked in at a door`} />
    </>
  )
}

function AccountStat() {
  const load = useLoad((o) => getUserStats(o), [])
  return <Stat to="/accounts" name="Accounts" icon="user" load={load}
    big={(s) => num(s.totalUsers)}
    small={(s) => `${num(s.newThisWeek)} new this week, ${num(s.signedInToday)} signed in today`} />
}

// ─── Lists: what is waiting, and what just happened ───

function Panel({ title, to, linkText, children }) {
  return (
    <section className={`${card} overflow-hidden`}>
      <div className={`flex items-center justify-between border-b px-5 py-4 ${line}`}>
        <h2 className="font-bold">{title}</h2>
        {to && <Link to={to} className="text-sm font-bold underline-offset-4 hover:underline">{linkText}</Link>}
      </div>
      {children}
    </section>
  )
}

// Shows the right thing for each state of a list, so every panel behaves the same.
function Rows({ load, items, empty, children }) {
  if (load.error) return <ErrorState error={load.error} onRetry={load.reload} />
  if (!load.data) return <Loading rows={3} />
  if (items.length === 0) return empty
  return <ul>{items.map(children)}</ul>
}

function ApplicationQueue() {
  const load = useLoad((o) => listApplications({ status: 'pending', limit: 5 }, o), [])
  return (
    <Panel title="Applications waiting" to="/applications" linkText="View all">
      <Rows load={load} items={load.data?.items ?? []}
        empty={<Empty title="The queue is clear" text="New applications appear here the moment an organizer submits one." />}>
        {(a) => (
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
        )}
      </Rows>
    </Panel>
  )
}

function EventQueue() {
  const load = useLoad((o) => listStaffEvents({ status: 'pending_review', limit: 5 }, o), [])
  return (
    <Panel title="Events waiting" to="/events" linkText="View all">
      <Rows load={load} items={load.data?.items ?? []}
        empty={<Empty title="No event is waiting" text="An event appears here when its organizer submits it for review." />}>
        {(e) => (
          <li key={e.id} className={`border-b last:border-0 ${line}`}>
            <Link to={`/events/${e.id}`} className={`flex items-center gap-3 px-5 py-3.5 ${rowHover}`}>
              <span className={chip}><Icon n="calendar" className="h-4 w-4" /></span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-bold">{e.title}</span>
                <span className={`block truncate text-xs ${muted}`}>{category(e.category)}, {e.venue}, {e.city}</span>
              </span>
              <span className={`shrink-0 text-xs tabular-nums ${muted}`}>Starts {fmtDate(e.startsAt)}</span>
            </Link>
          </li>
        )}
      </Rows>
    </Panel>
  )
}

function LatestOrders() {
  const load = useLoad((o) => listOrders({ limit: 5 }, o), [])
  return (
    <Panel title="Latest orders" to="/orders" linkText="View all">
      <Rows load={load} items={load.data?.items ?? []}
        empty={<Empty art="sheet" title="No orders yet" text="The first order appears here when a customer reserves tickets." />}>
        {(o) => {
          const s = ORDER_STATUS[o.status] ?? ORDER_STATUS.pending
          return (
            <li key={o.ref} className={`border-b last:border-0 ${line}`}>
              <Link to={`/orders/${o.ref}`} className={`flex items-center gap-3 px-5 py-3.5 ${rowHover}`}>
                <span className={`grid h-8 w-8 shrink-0 place-items-center rounded-lg ${s.tone}`} title={s.word}><Icon n={s.icon} className="h-4 w-4" /></span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-bold">{o.buyer.name} <span className={`font-medium ${muted}`}>· {s.word}</span></span>
                  <span className={`block truncate text-xs ${muted}`}>{o.ticketCount} {o.ticketCount === 1 ? 'ticket' : 'tickets'} for {o.event.title}</span>
                </span>
                <span className="shrink-0 text-right">
                  <span className="block text-sm font-bold tabular-nums">{etb(o.totalSantim)}</span>
                  <span className={`block text-xs ${muted}`}>{since(o.createdAt)} ago</span>
                </span>
              </Link>
            </li>
          )
        }}
      </Rows>
    </Panel>
  )
}

// One feed from two audit trails (applications and events), newest first.
function LatestActivity({ apps, events, auditLink }) {
  const load = useLoad(async (o) => {
    const [a, e] = await Promise.all([
      apps ? listAudit({ limit: 6 }, o) : { items: [] },
      events ? listEventAudit({ limit: 6 }, o) : { items: [] },
    ])
    return [
      ...a.items.map((r) => ({
        key: `a${r.id}`, at: r.createdAt, who: r.reviewer, verb: APP_VERB[r.toStatus] ?? 'updated', what: `application ${r.ref}`,
        to: `/applications/${r.ref}`, icon: STATUS[r.toStatus]?.icon ?? 'file', tone: STATUS[r.toStatus]?.tone ?? 'bg-navy/5 dark:bg-white/10',
      })),
      ...e.items.map((r) => ({
        key: `e${r.id}`, at: r.createdAt, who: r.reviewer, verb: EVENT_ACTION[r.action] ?? r.action, what: r.title,
        to: `/events/${r.slug}`, icon: 'calendar', tone: 'bg-navy/5 dark:bg-white/10',
      })),
    ].sort((x, y) => new Date(y.at) - new Date(x.at)).slice(0, 8)
  }, [])

  return (
    <Panel title="Latest activity" to={auditLink ? '/audit' : undefined} linkText="Audit log">
      <Rows load={load} items={load.data ?? []}
        empty={<Empty art="sheet" title="Nothing has happened yet" text="Each decision is listed here with the name of the person who made it." />}>
        {(r) => (
          <li key={r.key} className={`border-b last:border-0 ${line}`}>
            <Link to={r.to} className={`flex items-start gap-3 px-5 py-3.5 ${rowHover}`}>
              <span className={`mt-0.5 grid h-7 w-7 shrink-0 place-items-center rounded-lg ${r.tone}`}><Icon n={r.icon} className="h-3.5 w-3.5" /></span>
              <span className="min-w-0 flex-1 text-sm">
                <span className="block"><b>{r.who}</b> {r.verb} <b>{r.what}</b></span>
                <span className={`block text-xs ${muted}`}>{since(r.at)} ago</span>
              </span>
            </Link>
          </li>
        )}
      </Rows>
    </Panel>
  )
}

export default function DashboardPage() {
  const { session } = useSession()
  const { stats } = useOutletContext()
  useTitle('Dashboard')

  // What this role may see decides what this page even asks the server for.
  const may = (id) => can(session.role, moduleById(id))
  const apps = may('applications')
  const events = may('events')
  const orders = may('orders')
  const accounts = may('accounts')
  const counts = stats?.applications
  const modules = MODULES.filter((m) => m.id !== 'dashboard' && can(session.role, m))
  const live = modules.filter((m) => m.live).length

  return (
    <>
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className={`text-sm ${muted}`}>
            {new Date().toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}, signed in as {ROLES[session.role]}
          </p>
          <h1 className="mt-1 text-[2rem] font-bold leading-tight tracking-tight">{greeting()}, {session.name.split(' ')[0]}</h1>
        </div>
        {apps && counts?.pending > 0 && (
          <Link to="/applications" className={btnPrimary}>Review waiting applications<Icon n="arrow" className="h-4 w-4" /></Link>
        )}
      </div>

      <div className="mt-8 grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {apps && (
          <Stat to="/applications" name="Applications waiting for review" icon="file" load={{ data: counts ?? null }}
            big={(c) => num(c.pending)}
            small={(c) => `${num(c.approved)} approved, ${num(c.changes_required)} asked to change, ${num(c.rejected)} not approved`} />
        )}
        {events && <EventStat />}
        {orders && <OrderStats ticketsTo={may('gate') ? '/gate' : '/orders'} />}
        {accounts && <AccountStat />}
      </div>

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-2">
        {apps && <ApplicationQueue />}
        {events && <EventQueue />}
        {orders && <LatestOrders />}
        {(apps || events) && <LatestActivity apps={apps} events={events} auditLink={may('audit')} />}
      </div>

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
              <span className={chip}><Icon n={m.icon} className="h-4 w-4" /></span>
              <span className="min-w-0 flex-1 truncate text-sm font-medium">{m.label}</span>
              <span className={`inline-flex shrink-0 items-center gap-1.5 text-xs font-medium ${m.live ? 'text-emerald-800 dark:text-emerald-300' : muted}`}>
                <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${m.live ? 'bg-emerald-500' : 'border border-current'}`} />{m.live ? 'Live' : 'Planned'}
              </span>
            </Link>
          ))}
        </div>
        <p className={`mt-3 text-xs ${muted}`}>Your role decides this page. The server checks it again on every request.</p>
      </section>
    </>
  )
}