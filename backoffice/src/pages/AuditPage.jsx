import { Link, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhost, card, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import usePaged from '../hooks/usePaged'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import { listAudit, listEventAudit, listGateScans, listRoleChanges } from '../api/staff'
import { EVENT_ACTION, humanize } from '../data/labels'
import { ACCOUNT_ROLE, can, moduleById } from '../data/nav'
import { SCAN_RESULT } from '../data/orders'
import { fmtDateTime, initials } from '../utils/format'

const head = `border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`
const row = `border-b py-3 text-sm last:border-0 ${line} ${rowHover}`
const link = 'font-bold underline-offset-4 hover:underline'

const Who = ({ name }) => (
  <span className="flex min-w-0 items-center gap-2.5">
    <span aria-hidden="true" className={`${avatar} h-7 w-7 text-[11px]`}>{initials(name)}</span>
    <span className="truncate font-bold">{name}</span>
  </span>
)
const When = ({ at }) => <span className={`tabular-nums ${muted}`}>{fmtDateTime(at)}</span>
const Note = ({ text }) => <span className={text ? '' : muted}>{text || 'No note'}</span>

// The body of a page-by-page list, plus its "Show older" button.
function Paged({ list, empty, children }) {
  return (
    <>
      {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
        : list.state === 'loading' ? <Loading rows={5} />
        : list.items.length === 0 ? empty
        : <ul>{list.items.map(children)}</ul>}
      {list.state !== 'error' && list.error && <ErrorState error={list.error} onRetry={list.more} />}
      {list.hasMore && (
        <div className={`border-t py-4 text-center ${line}`}>
          <button type="button" onClick={list.more} disabled={list.state === 'more'} className={btnGhost}>
            {list.state === 'more' ? 'Loading…' : 'Show older'}
          </button>
        </div>
      )}
    </>
  )
}

// ─── Decisions on organizer applications ───
const APP_COLS = 'grid items-center gap-x-4 gap-y-1.5 px-5 grid-cols-1 md:grid-cols-[10.5rem_minmax(0,11rem)_7.5rem_10.5rem_minmax(0,1fr)]'

function Applications() {
  const list = usePaged((before, o) => listAudit({ before }, o).then((r) => ({ items: r.items, next: r.nextBefore })), [])
  return (
    <>
      <div aria-hidden="true" className={`hidden md:grid ${APP_COLS} ${head}`}>
        <span>When</span><span>Who</span><span>Application</span><span>Became</span><span>Note</span>
      </div>
      <Paged list={list} empty={<Empty art="sheet" title="Nothing recorded yet" text="The first decision on an application will appear here." />}>
        {(r) => (
          <li key={r.id} className={`${APP_COLS} ${row}`}>
            <When at={r.createdAt} />
            <Who name={r.reviewer} />
            <Link to={`/applications/${r.ref}`} className={link}>{r.ref}</Link>
            <span><StatusPill status={r.toStatus} /></span>
            <Note text={r.note} />
          </li>
        )}
      </Paged>
    </>
  )
}

// ─── Actions on events: by organizers (submit, publish) and by staff ───
const EVENT_COLS = 'grid items-center gap-x-4 gap-y-1.5 px-5 grid-cols-1 md:grid-cols-[10.5rem_minmax(0,10rem)_minmax(0,1.2fr)_10.5rem_minmax(0,1fr)]'

function Events() {
  const list = usePaged((before, o) => listEventAudit({ before }, o).then((r) => ({ items: r.items, next: r.nextBefore })), [])
  return (
    <>
      <div aria-hidden="true" className={`hidden md:grid ${EVENT_COLS} ${head}`}>
        <span>When</span><span>Who</span><span>What they did</span><span>Became</span><span>Note</span>
      </div>
      <Paged list={list} empty={<Empty art="sheet" title="Nothing recorded yet" text="The first time an event is submitted or reviewed, it appears here." />}>
        {(r) => (
          <li key={r.id} className={`${EVENT_COLS} ${row}`}>
            <When at={r.createdAt} />
            <Who name={r.reviewer} />
            <span className="min-w-0">
              <span className={muted}>{humanize(EVENT_ACTION[r.action] ?? r.action)} </span>
              <Link to={`/events/${r.slug}`} className={link}>{r.title}</Link>
            </span>
            <span><StatusPill kind="event" status={r.toStatus} /></span>
            <Note text={r.note} />
          </li>
        )}
      </Paged>
    </>
  )
}

// ─── Staff role changes (Owner only) ───
const ROLE_COLS = 'grid items-center gap-x-4 gap-y-1.5 px-5 grid-cols-1 md:grid-cols-[10.5rem_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.2fr)]'
const roleName = (id) => ACCOUNT_ROLE[id] ?? humanize(id)

function Roles() {
  const load = useLoad((o) => listRoleChanges(o), [])
  if (load.error) return <ErrorState error={load.error} onRetry={load.reload} />
  if (!load.data) return <Loading rows={4} />
  if (load.data.items.length === 0) return <Empty art="sheet" title="No role has changed yet" text="Every time someone is given, or loses, a staff role, it appears here." />
  return (
    <>
      <div aria-hidden="true" className={`hidden md:grid ${ROLE_COLS} ${head}`}>
        <span>When</span><span>Account</span><span>Change</span><span>Changed by</span>
      </div>
      <ul>
        {load.data.items.map((r) => (
          <li key={r.id} className={`${ROLE_COLS} ${row}`}>
            <When at={r.at} />
            <span className="min-w-0">
              <span className="block truncate font-bold">{r.name}</span>
              <span className={`block truncate text-xs ${muted}`}>{r.email}</span>
            </span>
            <span className="flex flex-wrap items-center gap-1.5">
              <span className={muted}>{roleName(r.fromRole)}</span>
              <Icon n="arrow" className={`h-3.5 w-3.5 ${muted}`} />
              <b>{roleName(r.toRole)}</b>
            </span>
            <span className="truncate" title={r.changedBy}>{r.changedBy}</span>
          </li>
        ))}
      </ul>
    </>
  )
}

// ─── What happened at the doors ───
const SCAN_COLS = 'grid items-center gap-x-4 gap-y-1.5 px-5 grid-cols-1 md:grid-cols-[10.5rem_13rem_minmax(0,1fr)_9rem_7rem_minmax(0,9rem)]'

function Scans() {
  const load = useLoad((o) => listGateScans(o), [])
  if (load.error) return <ErrorState error={load.error} onRetry={load.reload} />
  if (!load.data) return <Loading rows={5} />
  if (load.data.items.length === 0) return <Empty art="sheet" title="Nobody has scanned a ticket yet" text="Every admission, every refused second try and every undo appears here." />
  return (
    <>
      <div aria-hidden="true" className={`hidden md:grid ${SCAN_COLS} ${head}`}>
        <span>When</span><span>Result</span><span>Event</span><span>Ticket</span><span>Order</span><span>Scanned by</span>
      </div>
      <ul>
        {load.data.items.map((s, i) => {
          const kind = SCAN_RESULT[s.result] ?? SCAN_RESULT.undone
          return (
            <li key={`${s.at}-${i}`} className={`${SCAN_COLS} ${row}`}>
              <When at={s.at} />
              <span>
                <span className={`inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-bold ${kind.tone}`}>
                  <Icon n={kind.icon} className="h-3.5 w-3.5" />{kind.word}
                </span>
              </span>
              <span className="truncate">{s.event.title}</span>
              <span className="font-mono">{s.ticket}</span>
              <Link to={`/orders/${s.orderRef}`} className={`${link} tabular-nums`}>{s.orderRef}</Link>
              <span className="truncate">{s.by}</span>
            </li>
          )
        })}
      </ul>
      <p className={`border-t px-5 py-3 text-xs ${line} ${muted}`}>These are the latest scans. The full door history of one order is on that order’s page.</p>
    </>
  )
}

const TABS = {
  applications: { name: 'Organizer applications', Body: Applications },
  events: { name: 'Events', Body: Events },
  roles: { name: 'Staff roles', Body: Roles },
  scans: { name: 'Door scans', Body: Scans },
}

export default function AuditPage() {
  const { session } = useSession()
  const [params, setParams] = useSearchParams()
  useTitle('Audit log')

  // Each trail has its own readers. The server enforces this; here we only hide tabs it would refuse.
  const may = (id) => can(session.role, moduleById(id))
  const open = [
    may('applications') && 'applications',
    may('events') && 'events',
    session.role === 'owner' && 'roles',
    may('gate') && 'scans',
  ].filter(Boolean)
  const tab = open.includes(params.get('tab')) ? params.get('tab') : open[0]
  const Body = TABS[tab]?.Body

  return (
    <>
      <PageHeader title="Audit log"
        text="Who did what, and when: applications, events, staff roles and the doors. The database refuses any attempt to change or delete these lines." />

      <div className={`${card} mt-6 overflow-hidden`}>
        <div className={`flex items-center overflow-x-auto border-b px-3 ${line}`}>
          <div role="tablist" aria-label="Which record to show" className="flex gap-1">
            {open.map((id) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setParams(id === open[0] ? {} : { tab: id })}
                className={`whitespace-nowrap border-b-2 px-3 py-3.5 text-sm font-bold transition ${tab === id ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {TABS[id].name}
              </button>
            ))}
          </div>
        </div>
        {Body ? <Body key={tab} /> : <Empty art="sheet" title="Nothing your role can read here" text="Ask an Owner if you need access to an audit trail." />}
      </div>
    </>
  )
}