import { Link, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { btnGhostSm, card, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import { listGateEvents, listGateScans } from '../api/staff'
import { SCAN_RESULT } from '../data/orders'
import { fmtDateTime, since } from '../utils/format'

const count = (n) => (n ?? 0).toLocaleString('en-US')
const sum = (list, key) => list.reduce((s, x) => s + x[key], 0)

const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const EVENT_COLS = 'items-center gap-4 px-5 grid-cols-1 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1.3fr)_6rem_8.5rem]'
const SCAN_COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[13rem_minmax(0,1fr)_9rem_7.5rem_9.5rem]'

// Is the door likely open? From an hour before the start until twelve hours after.
function doorState(startsAt) {
  const start = new Date(startsAt).getTime()
  const now = Date.now()
  if (now < start - 3_600_000) return { word: 'Not started', tone: 'bg-navy/5 text-mortar dark:bg-white/10 dark:text-white/60', icon: 'clock' }
  if (now < start + 12 * 3_600_000) return { word: 'Doors open', tone: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200', icon: 'scan' }
  return { word: 'Finished', tone: 'bg-navy/5 text-mortar dark:bg-white/10 dark:text-white/60', icon: 'check' }
}

const Pill = ({ kind }) => (
  <span className={`inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-bold ${kind.tone}`}>
    <Icon n={kind.icon} className="h-3.5 w-3.5" />{kind.word}
  </span>
)

function Events({ load }) {
  if (load.error) return <ErrorState error={load.error} onRetry={load.reload} />
  if (!load.data) return <Loading rows={4} />
  const events = load.data.items
  if (events.length === 0) {
    return <Empty art="sheet" title="No event has tickets yet" text="An event appears here as soon as its first ticket is issued." />
  }
  return (
    <>
      <div aria-hidden="true" className={`hidden lg:grid ${EVENT_COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
        <span>Event</span><span>Checked in</span><span className="text-right">Refused</span><span>Last scan</span>
      </div>
      <ul>
        {events.map((e) => {
          const percent = e.issued ? Math.min(100, Math.round((e.checkedIn / e.issued) * 100)) : 0
          return (
            <li key={e.id} className={`grid ${EVENT_COLS} border-b py-4 last:border-0 ${line}`}>
              <span className="min-w-0">
                <span className="block truncate text-sm font-bold">{e.title}</span>
                <span className={`block truncate text-xs ${muted}`}>{fmtDateTime(e.startsAt)} · {e.venue}, {e.city}</span>
                <span className="mt-1.5 block"><Pill kind={doorState(e.startsAt)} /></span>
              </span>
              <span className="min-w-0">
                <span className="flex items-baseline justify-between gap-3 text-sm">
                  <span className="font-bold tabular-nums">{count(e.checkedIn)} <span className={`font-medium ${muted}`}>of {count(e.issued)}</span></span>
                  <span className={`text-xs tabular-nums ${muted}`}>{percent}%</span>
                </span>
                <span role="progressbar" aria-label={`Checked in at ${e.title}`} aria-valuemin={0} aria-valuemax={e.issued} aria-valuenow={e.checkedIn}
                  className="mt-1.5 block h-2 overflow-hidden rounded-full bg-navy/10 dark:bg-white/10">
                  <span className="block h-full rounded-full bg-navy transition-all duration-500 dark:bg-white" style={{ width: `${percent}%` }} />
                </span>
                <span className={`mt-1 block text-xs ${muted}`}>{count(e.issued - e.checkedIn)} still to arrive</span>
              </span>
              <span className="text-sm tabular-nums lg:text-right">
                {e.refused > 0 ? <b className="font-bold">{count(e.refused)}</b> : <span className={muted}>0</span>}
                <span className={`lg:hidden ${muted}`}> refused</span>
              </span>
              <span className={`text-sm ${muted}`} title={e.lastScanAt ? fmtDateTime(e.lastScanAt) : undefined}>
                {e.lastScanAt ? `${since(e.lastScanAt)} ago` : 'No scans yet'}
              </span>
            </li>
          )
        })}
      </ul>
    </>
  )
}

function Scans({ load }) {
  if (load.error) return <ErrorState error={load.error} onRetry={load.reload} />
  if (!load.data) return <Loading rows={5} />
  const scans = load.data.items
  if (scans.length === 0) {
    return <Empty art="sheet" title="Nobody has scanned a ticket yet" text="Every admission, every refused second try and every undo appears here." />
  }
  return (
    <>
      <div aria-hidden="true" className={`hidden lg:grid ${SCAN_COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
        <span>Result</span><span>Event</span><span>Ticket</span><span>Order</span><span>When</span>
      </div>
      <ul>
        {scans.map((s, i) => (
          <li key={`${s.at}-${i}`} className={`grid ${SCAN_COLS} border-b py-3.5 last:border-0 ${line} ${rowHover}`}>
            <span className="min-w-0">
              <Pill kind={SCAN_RESULT[s.result] ?? SCAN_RESULT.undone} />
              <span className={`mt-1 block truncate text-xs ${muted}`}>by {s.by}</span>
            </span>
            <span className="hidden truncate text-sm lg:block">{s.event.title}</span>
            <span className="hidden font-mono text-sm lg:block">{s.ticket}</span>
            <span className="hidden lg:block">
              <Link to={`/orders/${s.orderRef}`} className="text-sm font-bold tabular-nums underline underline-offset-2">{s.orderRef}</Link>
            </span>
            <span className={`text-right text-sm tabular-nums lg:text-left ${muted}`} title={`${since(s.at)} ago`}>{fmtDateTime(s.at)}</span>
          </li>
        ))}
      </ul>
    </>
  )
}

export default function GatePage() {
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'scans' ? 'scans' : 'events'
  const events = useLoad((o) => listGateEvents(o), [])
  const scans = useLoad((o) => listGateScans(o), [])
  useTitle('Gate access')

  const list = events.data?.items ?? []
  const TILES = [
    ['Events with tickets', count(list.length), `${count(list.filter((e) => doorState(e.startsAt).word === 'Doors open').length)} with doors open now`, 'calendar'],
    ['Tickets issued', count(sum(list, 'issued')), 'Across those events', 'ticket'],
    ['Checked in', count(sum(list, 'checkedIn')), `${count(sum(list, 'issued') - sum(list, 'checkedIn'))} still to arrive`, 'check'],
    ['Refused scans', count(sum(list, 'refused')), 'A ticket shown a second time', 'alert'],
  ]
  const refresh = () => { events.reload(); scans.reload() }

  return (
    <>
      <PageHeader title="Gate access"
        text="How every door is going: who has arrived, and every ticket that was turned away. This screen reads; scanning happens at the event."
        right={<button type="button" onClick={refresh} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh</button>} />

      <dl className={`${tiles} mt-6 sm:grid-cols-2 xl:grid-cols-4`}>
        {TILES.map(([name, big, small, icon]) => (
          <div key={name} className="bg-white p-5 dark:bg-navy-2">
            <div className="flex items-center justify-between gap-3">
              <dt className={label}>{name}</dt>
              <span className="grid h-8 w-8 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n={icon} className="h-4 w-4" /></span>
            </div>
            <dd className="mt-2 text-4xl font-bold tabular-nums tracking-tight">{events.data ? big : '–'}</dd>
            <p className={`mt-1 text-xs ${muted}`}>{events.data ? small : ' '}</p>
          </div>
        ))}
      </dl>

      <div className={`${card} mt-6 overflow-hidden`}>
        <div className={`flex items-center border-b px-3 ${line}`}>
          <div role="tablist" aria-label="What to show" className="flex gap-1">
            {[['events', 'By event'], ['scans', 'Latest scans']].map(([id, name]) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setParams(id === 'scans' ? { tab: 'scans' } : {})}
                className={`border-b-2 px-3 py-3.5 text-sm font-bold transition ${tab === id ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {name}
              </button>
            ))}
          </div>
        </div>
        {tab === 'events' ? <Events load={events} /> : <Scans load={scans} />}
      </div>

      <p className={`mt-4 max-w-3xl text-xs ${muted}`}>
        Numbers are as of the last refresh; press Refresh during an event. “Doors open” is a guess from the start time, not a signal from the venue.
        Still planned: letting an organizer assign gate staff to an event. Today only the organizer’s own account can scan.
      </p>
    </>
  )
}