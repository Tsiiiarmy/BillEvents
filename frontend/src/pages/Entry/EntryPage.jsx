import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'

import { Icon } from '../../components/common/Icon'
import { ScannerView } from '../../components/entry/ScannerView'
import useAuth from '../../hooks/useAuth'
import { RECENT_LIMIT } from '../../data/entry'
import { stamp } from '../../data/events'
import { whenLabel } from '../../utils/datetime'
import { undoCheckIn } from '../../utils/entry'
import { API_URL } from '../../api/client'
import { getGate, listGateEvents } from '../../api/gate'
import logoReverse from '../../assets/logo/billevents-logo-reverse.svg'

// Only events that have been on sale can have tickets to scan.
const SCANNABLE = new Set(['published', 'sold_out', 'ended'])
const REFRESH_MS = 15000 // how often the count catches up with the other doors

const hhmm = (iso) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })

/** The organizer's events with their door counts, soonest first. */
async function loadGates() {
  const { items } = await listGateEvents()
  const mine = items.filter((e) => SCANNABLE.has(e.status))
  const counts = await Promise.all(mine.map((e) => getGate(e.id).catch(() => null)))
  return mine
    .map((e, i) => ({
      id: e.id,
      title: e.title,
      date: stamp(new Date(e.startsAt)).date,
      start: e.startsAt,
      venue: e.venue,
      city: e.city,
      image: e.imageUrl ? API_URL + e.imageUrl : null,
      total: counts[i]?.total ?? 0,
      used: counts[i]?.checkedIn ?? 0,
    }))
    .sort((a, b) => new Date(a.start) - new Date(b.start))
}

/** True while the browser believes it has a connection. A door needs one. */
function useOnline() {
  const [online, setOnline] = useState(() => navigator.onLine)
  useEffect(() => {
    const up = () => setOnline(true)
    const down = () => setOnline(false)
    window.addEventListener('online', up)
    window.addEventListener('offline', down)
    return () => {
      window.removeEventListener('online', up)
      window.removeEventListener('offline', down)
    }
  }, [])
  return online
}

function Message({ icon, title, children }) {
  return (
    <div className="mt-8 rounded-3xl border border-white/10 bg-white/5 p-10 text-center">
      <span className="mx-auto grid h-14 w-14 place-items-center rounded-full bg-white/10 text-white/60">
        <Icon n={icon} className="h-7 w-7" />
      </span>
      <h2 className="mt-5 font-heading text-xl font-bold">{title}</h2>
      {children}
    </div>
  )
}

const pill = 'mt-6 inline-flex items-center gap-2 rounded-full bg-aqua px-5 py-2.5 text-sm font-bold text-navy transition hover:-translate-y-0.5'

export default function EntryPage() {
  const { isSignedIn } = useAuth()
  const { pathname } = useLocation()
  const online = useOnline()

  const [view, setView] = useState({ status: 'loading', gates: [] }) // loading | ready | forbidden | error
  const [gate, setGate] = useState(null) // the chosen event's id
  const [door, setDoor] = useState({ used: 0, total: 0 }) // the server's count for that event
  const [session, setSession] = useState({ in: 0, refused: 0 })
  const [recent, setRecent] = useState([]) // this shift's admissions, newest first
  const [confirming, setConfirming] = useState(null) // code awaiting "Yes, undo"
  const [undoing, setUndoing] = useState(false)
  const [notice, setNotice] = useState('')
  const alive = useRef(true)

  useEffect(() => {
    document.title = 'Gate Entry — BillEvents'
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])

  const load = useCallback(async () => {
    setView((v) => ({ ...v, status: 'loading' }))
    try {
      const gates = await loadGates()
      if (alive.current) setView({ status: 'ready', gates })
    } catch (err) {
      if (!alive.current) return
      setView({ status: err.status === 403 || err.status === 401 ? 'forbidden' : 'error', gates: [], message: err.message })
    }
  }, [])

  useEffect(() => {
    if (isSignedIn) load()
  }, [isSignedIn, load])

  // While scanning: keep the count in step with the server, because other doors
  // are letting people in too. Pauses while the tab is hidden.
  useEffect(() => {
    if (!gate) return undefined
    let stopped = false
    const refresh = async () => {
      if (document.hidden) return
      try {
        const g = await getGate(gate)
        if (!stopped) setDoor({ used: g.checkedIn, total: g.total })
      } catch {
        /* offline for a moment: the next scan or tick catches up */
      }
    }
    refresh()
    const tick = setInterval(refresh, REFRESH_MS)
    return () => {
      stopped = true
      clearInterval(tick)
    }
  }, [gate])

  const current = view.gates.find((g) => g.id === gate) ?? null

  const choose = (g) => {
    setDoor({ used: g.used, total: g.total })
    setSession({ in: 0, refused: 0 })
    setRecent([])
    setNotice('')
    setConfirming(null)
    setGate(g.id)
  }

  const leaveGate = () => {
    setGate(null)
    load() // fresh counts for the list
  }

  const forget = (code) => setRecent((list) => list.filter((x) => x.code !== code))

  // Every answer from the scanner arrives here.
  const onResult = (r) => {
    if (Number.isFinite(r.total)) setDoor({ used: r.checkedIn, total: r.total })

    if (r.kind === 'problem') return // nothing was decided about a ticket
    if (r.kind === 'undone') {
      // Undone from the result screen itself.
      if (r.headline === 'Check-in undone') {
        forget(r.code)
        setSession((s) => ({ ...s, in: Math.max(0, s.in - 1) }))
      }
      return
    }
    if (r.kind !== 'ok') {
      setSession((s) => ({ ...s, refused: s.refused + 1 }))
      return
    }

    setSession((s) => ({ ...s, in: s.in + 1 }))
    setNotice('')
    setConfirming(null)
    setRecent((list) =>
      [
        {
          code: r.code,
          name: r.order?.contact?.name || 'Ticket holder',
          tier: r.ticket?.tierName,
          orderRef: r.order?.ref,
          at: r.ticket?.checkedInAt ?? new Date().toISOString(),
        },
        ...list.filter((x) => x.code !== r.code),
      ].slice(0, RECENT_LIMIT),
    )
  }

  // Undo from the list: the server reverses it and writes that in the logbook.
  const undo = async (item) => {
    if (undoing) return
    setUndoing(true)
    const r = await undoCheckIn(item.code, gate)
    if (!alive.current) return
    setUndoing(false)
    setConfirming(null)

    if (r.kind === 'problem') {
      setNotice(`${r.headline}. ${r.sub}`)
      return
    }
    if (Number.isFinite(r.total)) setDoor({ used: r.checkedIn, total: r.total })
    forget(item.code)
    if (r.headline === 'Check-in undone') {
      setSession((s) => ({ ...s, in: Math.max(0, s.in - 1) }))
      setNotice(`Check-in undone for ${item.name}. Ticket ${item.code} can be scanned again.`)
    } else {
      setNotice(`Ticket ${item.code} isn’t checked in any more, so there was nothing to undo.`)
    }
  }

  const left = Math.max(0, door.total - door.used)
  const percent = door.total ? Math.min(100, (door.used / door.total) * 100) : 0

  return (
    <div className="relative isolate min-h-screen overflow-hidden bg-navy text-white">
      {/* Brand atmosphere, same language as the hero and auth panels */}
      <div aria-hidden="true" className="animate-drift absolute -left-32 -top-32 -z-10 h-96 w-96 rounded-full bg-aqua/15 blur-3xl" />
      <div aria-hidden="true" className="animate-float absolute -bottom-40 -right-24 -z-10 h-96 w-96 rounded-full bg-[#3364AA]/25 blur-3xl" />

      <header className="border-b border-white/10">
        <div className="wrap flex h-16 items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <img src={logoReverse} alt="BillEvents" className="h-7 w-auto" />
            <span className="rounded-full bg-aqua/15 px-3 py-1 text-xs font-bold text-aqua">Gate Entry</span>
            {/* A door can't check tickets without a connection: say so at a glance. */}
            <span
              role="status"
              className={`hidden items-center gap-1.5 rounded-full px-3 py-1 text-xs font-bold sm:inline-flex ${
                online ? 'bg-white/10 text-white/70' : 'bg-red-500/20 text-red-200'
              }`}
            >
              <span aria-hidden="true" className={`h-2 w-2 rounded-full ${online ? 'bg-emerald-400' : 'bg-red-400'}`} />
              {online ? 'Online' : 'Offline'}
            </span>
          </div>
          {gate ? (
            <button
              type="button"
              onClick={leaveGate}
              className="inline-flex items-center gap-1.5 text-sm font-bold text-white/70 transition hover:text-aqua"
            >
              <Icon n="arrowleft" className="h-4 w-4" />
              Change event
            </button>
          ) : (
            <Link to="/" className="inline-flex items-center gap-1.5 text-sm font-bold text-white/70 transition hover:text-aqua">
              <Icon n="arrowleft" className="h-4 w-4" />
              Leave
            </Link>
          )}
        </div>
      </header>

      {!online && (
        <p role="alert" className="bg-red-500/20 px-5 py-2.5 text-center text-sm font-bold text-red-100">
          No internet connection. Tickets can’t be checked until it’s back.
        </p>
      )}

      <main id="main" className="wrap py-8 sm:py-12">
        {!gate ? (
          /* ── Step 1: which door are you on ── */
          <div className="mx-auto max-w-2xl">
            <h1 className="font-heading text-3xl font-bold sm:text-4xl">Which event are you on?</h1>
            <p className="mt-2 text-white/65">
              Pick the event you’re checking people into. Tickets for anything else will be turned away.
            </p>

            {!isSignedIn ? (
              <Message icon="lock" title="Sign in to open the gate">
                <p className="mx-auto mt-2 max-w-sm text-sm text-white/60">
                  Use the organizer account that created the event. Tickets are checked against BillEvents, so the gate needs to know who is scanning.
                </p>
                <Link to={`/signin?next=${encodeURIComponent(pathname)}`} className={pill}>
                  Sign in <Icon n="arrow" className="h-4 w-4" />
                </Link>
              </Message>
            ) : view.status === 'loading' ? (
              <ul className="mt-8 grid gap-3" aria-label="Loading your events">
                {[0, 1, 2].map((i) => (
                  <li key={i} className="flex items-center gap-4 rounded-2xl border border-white/10 bg-white/5 p-4">
                    <span className="h-16 w-16 shrink-0 animate-pulse rounded-xl bg-white/10 motion-reduce:animate-none" />
                    <span className="grid flex-1 gap-2">
                      <span className="h-4 w-2/3 animate-pulse rounded bg-white/10 motion-reduce:animate-none" />
                      <span className="h-3 w-1/2 animate-pulse rounded bg-white/10 motion-reduce:animate-none" />
                    </span>
                  </li>
                ))}
              </ul>
            ) : view.status === 'forbidden' ? (
              <Message icon="lock" title="This account can’t open a gate">
                <p className="mx-auto mt-2 max-w-sm text-sm text-white/60">
                  Only an approved organizer can scan tickets, and only for their own events. Sign in with the account that created the event.
                </p>
                <Link to="/" className={pill}>
                  Back to BillEvents
                </Link>
              </Message>
            ) : view.status === 'error' ? (
              <Message icon="alert" title="We couldn’t load your events">
                <p className="mx-auto mt-2 max-w-sm text-sm text-white/60">{view.message}</p>
                <button type="button" onClick={load} className={pill}>
                  <Icon n="refresh" className="h-4 w-4" /> Try again
                </button>
              </Message>
            ) : view.gates.length === 0 ? (
              <Message icon="ticket" title="No events on sale yet">
                <p className="mx-auto mt-2 max-w-sm text-sm text-white/60">
                  An event appears here once it has been approved and published. Publish it from the organizer portal, then come back.
                </p>
                <button type="button" onClick={load} className={pill}>
                  <Icon n="refresh" className="h-4 w-4" /> Check again
                </button>
              </Message>
            ) : (
              <ul className="mt-8 grid gap-3">
                {view.gates.map((g) => {
                  const when = whenLabel({ eventStart: g.start })
                  return (
                    <li key={g.id}>
                      <button
                        type="button"
                        onClick={() => choose(g)}
                        className="flex w-full items-center gap-4 rounded-2xl border border-white/10 bg-white/5 p-4 text-left transition hover:-translate-y-0.5 hover:border-aqua/60 hover:bg-white/10"
                      >
                        <span className="grid h-16 w-16 shrink-0 place-items-center overflow-hidden rounded-xl bg-linear-to-br from-navy to-aqua">
                          {g.image ? <img src={g.image} alt="" className="h-full w-full object-cover" /> : <Icon n="ticket" className="h-6 w-6" />}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block font-heading text-lg font-bold leading-snug">{g.title}</span>
                          <span className="mt-1 block text-sm text-white/60">
                            {g.date} · {g.venue}
                          </span>
                          <span className="mt-2 flex flex-wrap items-center gap-2 text-xs font-bold">
                            <span className="rounded-full bg-aqua/15 px-2.5 py-1 text-aqua">
                              {g.used.toLocaleString('en-US')} / {g.total.toLocaleString('en-US')} checked in
                            </span>
                            {when && <span className="rounded-full bg-white/10 px-2.5 py-1 text-white/70">{when}</span>}
                          </span>
                        </span>
                        <Icon n="arrow" className="h-5 w-5 shrink-0 text-aqua" />
                      </button>
                    </li>
                  )
                })}
              </ul>
            )}
          </div>
        ) : (
          /* ── Step 2: scanning ── */
          <div className="mx-auto grid max-w-5xl gap-8 lg:grid-cols-[minmax(0,480px)_1fr] lg:items-start">
            <div>
              <ScannerView gateEventId={gate} onResult={onResult} />
            </div>

            <div className="grid gap-6">
              <div>
                <p className="text-sm font-bold uppercase tracking-widest text-aqua">Now scanning</p>
                <h1 className="mt-1 font-heading text-2xl font-bold leading-tight sm:text-3xl">{current?.title ?? 'Your event'}</h1>
                {current && (
                  <p className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-white/65">
                    <span className="flex items-center gap-1.5">
                      <Icon n="calendar" className="h-4 w-4" />
                      {current.date}
                    </span>
                    <span className="flex items-center gap-1.5">
                      <Icon n="pin" className="h-4 w-4" />
                      {current.venue}, {current.city}
                    </span>
                  </p>
                )}
              </div>

              {/* Door progress: the server's count, across every door */}
              <div className="rounded-2xl border border-white/10 bg-white/5 p-5">
                <div className="flex items-end justify-between gap-3">
                  <div>
                    <p className="text-sm text-white/60">Checked in</p>
                    <p className="font-heading text-3xl font-bold" aria-live="polite">
                      {door.used.toLocaleString('en-US')}
                      <span className="text-lg text-white/50"> / {door.total.toLocaleString('en-US')}</span>
                    </p>
                  </div>
                  <p className="text-sm font-bold text-aqua">
                    {door.total === 0 ? 'No tickets sold yet' : left === 0 ? 'Everyone is in' : `${left.toLocaleString('en-US')} still to arrive`}
                  </p>
                </div>
                <div className="mt-4 h-2 overflow-hidden rounded-full bg-white/10">
                  <div className="h-full rounded-full bg-aqua transition-all duration-700" style={{ width: `${percent}%` }} />
                </div>
                <p className="mt-3 text-xs text-white/45">All doors together. Updates with every scan.</p>
              </div>

              {/* This shift, on this device */}
              <div className="grid grid-cols-2 gap-3">
                <div className="rounded-2xl border border-white/10 bg-white/5 p-4">
                  <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-white/50">
                    <Icon n="check" className="h-3.5 w-3.5" />
                    Let in here
                  </p>
                  <p className="mt-1 font-heading text-2xl font-bold text-aqua">{session.in}</p>
                </div>
                <div className="rounded-2xl border border-white/10 bg-white/5 p-4">
                  <p className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-white/50">
                    <Icon n="alert" className="h-3.5 w-3.5" />
                    Turned away
                  </p>
                  <p className="mt-1 font-heading text-2xl font-bold">{session.refused}</p>
                </div>
              </div>

              {/* Recently let in: the undo lives here */}
              <section aria-labelledby="recent-heading" className="rounded-2xl border border-white/10 bg-white/5 p-5">
                <h2 id="recent-heading" className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-white/50">
                  <Icon n="clock" className="h-3.5 w-3.5" />
                  Recently let in
                </h2>

                {recent.length === 0 ? (
                  <p className="mt-3 text-sm text-white/55">People you let in this shift appear here, so a mistake can be undone.</p>
                ) : (
                  <ul className="mt-3 divide-y divide-white/10">
                    {recent.map((r) => (
                      <li key={r.code} className="py-3 first:pt-0 last:pb-0">
                        <div className="flex items-center gap-3">
                          <div className="min-w-0 flex-1">
                            <p className="truncate font-bold">{r.name}</p>
                            <p className="mt-0.5 truncate text-xs text-white/60">
                              {r.tier}
                              {r.orderRef && <> · Order {r.orderRef}</>} · {hhmm(r.at)}
                            </p>
                            <p className="mt-1 font-mono text-xs tracking-wider text-white/50">{r.code}</p>
                          </div>
                          {confirming !== r.code && (
                            <button
                              type="button"
                              onClick={() => {
                                setNotice('')
                                setConfirming(r.code)
                              }}
                              aria-label={`Undo check-in for ${r.name}, ticket ${r.code}`}
                              className="shrink-0 rounded-full border border-white/20 px-3.5 py-1.5 text-xs font-bold text-white/80 transition hover:border-amber-400 hover:text-amber-400"
                            >
                              Undo
                            </button>
                          )}
                        </div>

                        {confirming === r.code && (
                          <div role="group" aria-label={`Confirm undo for ${r.name}`} className="mt-3 rounded-xl bg-amber-400/10 p-3 ring-1 ring-amber-400/40">
                            <p className="flex items-start gap-2 text-sm text-white/85">
                              <Icon n="alert" className="mt-0.5 h-4 w-4 shrink-0 text-amber-400" />
                              <span>Undo this check-in? The ticket becomes valid again and must be scanned to get in.</span>
                            </p>
                            <div className="mt-3 flex gap-2">
                              <button
                                type="button"
                                autoFocus
                                disabled={undoing}
                                onClick={() => undo(r)}
                                className="rounded-full bg-amber-400 px-4 py-2 text-xs font-bold text-navy transition hover:bg-amber-300 disabled:opacity-60"
                              >
                                {undoing ? 'Undoing…' : 'Yes, undo'}
                              </button>
                              <button
                                type="button"
                                disabled={undoing}
                                onClick={() => setConfirming(null)}
                                className="rounded-full px-4 py-2 text-xs font-bold text-white/70 transition hover:text-white"
                              >
                                Keep
                              </button>
                            </div>
                          </div>
                        )}
                      </li>
                    ))}
                  </ul>
                )}

                <p aria-live="polite" className="mt-3 text-sm font-bold text-aqua empty:hidden">
                  {notice}
                </p>
              </section>

              <div className="rounded-2xl border border-white/10 bg-white/5 p-5 text-sm text-white/65">
                <p className="flex items-start gap-2">
                  <Icon n="shield" className="mt-0.5 h-4 w-4 shrink-0 text-aqua" />
                  <span>
                    <span className="font-bold text-white">Checked by BillEvents.</span> Every scan is verified on the server, each ticket admits one person, and every scan is logged. A copied or home-made QR is turned away.
                  </span>
                </p>
              </div>
            </div>
          </div>
        )}
      </main>
    </div>
  )
}