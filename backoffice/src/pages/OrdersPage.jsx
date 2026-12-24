import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhost, btnGhostSm, card, input, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { getOrderStats, listOrders } from '../api/staff'
import { ORDER_STATUS, ORDER_TABS } from '../data/orders'
import { birr, etb } from '../utils/birr'
import { fmtDateTime, initials, since } from '../utils/format'

const count = (n) => (n ?? 0).toLocaleString('en-US')

// [title, the big number, the small line under it, icon]
const TILES = [
  ['Paid orders', (s) => count(s.paidOrders), (s) => `${count(s.openHolds)} more awaiting payment`, 'check'],
  ['Collected', (s) => birr(s.paidSantim), () => 'ETB, ticket prices plus fees', 'wallet'],
  ['Service fees', (s) => birr(s.feeSantim), () => 'ETB, the BillEvents share', 'chart'],
  ['Tickets issued', (s) => count(s.ticketsIssued), (s) => `${count(s.ticketsUsed)} checked in at a door`, 'ticket'],
]
const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[9.5rem_minmax(0,1.4fr)_minmax(0,1.2fr)_4.5rem_7.5rem_10.5rem]'

export function OrderStatus({ status }) {
  const s = ORDER_STATUS[status] ?? { word: status, icon: 'info', tone: 'bg-navy/5 dark:bg-white/10' }
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-bold ${s.tone}`}>
      <Icon n={s.icon} className="h-3.5 w-3.5" />{s.word}
    </span>
  )
}

function OrderList({ status, q }) {
  const list = usePaged(
    (cursor, o) => listOrders({ status, q, cursor }, o).then((r) => ({ items: r.items, next: r.nextCursor })),
    [status, q],
  )

  if (list.state === 'error') return <ErrorState error={list.error} onRetry={list.reload} />
  if (list.state === 'loading') return <Loading rows={6} />
  if (list.items.length === 0) {
    return q
      ? <Empty art="sheet" title="No order matches that search" text="Try the order reference (BE-…), the full ticket number, or the buyer’s email or phone." />
      : <Empty art="sheet" title="No orders here yet" text="Orders appear the moment a customer reserves tickets on the public site." />
  }

  return (
    <>
      <div aria-hidden="true" className={`hidden lg:grid ${COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
        <span>Order</span><span>Buyer</span><span>Event</span><span className="text-right">Tickets</span><span className="text-right">Total</span><span>Status</span>
      </div>
      <ul>
        {list.items.map((o) => (
          <li key={o.ref} className={`border-b last:border-0 ${line}`}>
            <Link to={`/orders/${o.ref}`} className={`grid ${COLS} py-3.5 ${rowHover}`}>
              <span className="min-w-0">
                <span className="block text-sm font-bold tabular-nums">{o.ref}</span>
                <span className={`block text-xs ${muted}`} title={fmtDateTime(o.createdAt)}>{since(o.createdAt)} ago</span>
              </span>
              <span className="hidden min-w-0 items-center gap-3 lg:flex">
                <span aria-hidden="true" className={`${avatar} h-9 w-9 text-xs`}>{initials(o.buyer.name)}</span>
                <span className="min-w-0">
                  <span className="block truncate text-sm font-bold">{o.buyer.name}</span>
                  <span className={`block truncate text-xs ${muted}`}>{o.buyer.email}</span>
                </span>
              </span>
              <span className="hidden truncate text-sm lg:block">{o.event.title}</span>
              <span className="hidden text-right text-sm tabular-nums lg:block">{o.ticketCount}</span>
              <span className="hidden text-right text-sm font-bold tabular-nums lg:block">{etb(o.totalSantim)}</span>
              <span className="text-right lg:text-left"><OrderStatus status={o.status} /></span>
              {/* On small screens the hidden columns fold into one line */}
              <span className={`col-span-2 -mt-2 truncate text-xs lg:hidden ${muted}`}>
                {o.buyer.name} · {o.event.title} · {etb(o.totalSantim)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <div className="px-5 pb-1">
        {list.error && <ErrorState error={list.error} onRetry={list.more} />}
        {list.hasMore && (
          <div className="my-5 text-center">
            <button type="button" onClick={list.more} disabled={list.state === 'more'} className={btnGhost}>
              {list.state === 'more' ? 'Loading…' : 'Show older orders'}
            </button>
          </div>
        )}
      </div>
    </>
  )
}

export default function OrdersPage() {
  const [params, setParams] = useSearchParams()
  const status = ORDER_TABS.some(([id]) => id === params.get('status')) ? params.get('status') : ''
  const q = params.get('q') ?? ''
  const [typed, setTyped] = useState(q)
  const stats = useLoad((o) => getOrderStats(o), [])
  useTitle('Orders and tickets')

  // The address bar holds the filter, so a search can be bookmarked or sent to a colleague.
  const go = (next) => {
    const p = {}
    if (next.status) p.status = next.status
    if (next.q) p.q = next.q
    setParams(p)
  }
  const search = (e) => { e.preventDefault(); go({ status, q: typed.trim() }) }
  const clear = () => { setTyped(''); go({ status }) }

  return (
    <>
      <PageHeader title="Orders and tickets"
        text="Every order placed on BillEvents. Find one when a customer asks for help. This screen reads; it changes nothing."
        right={<button type="button" onClick={stats.reload} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh numbers</button>} />

      <dl className={`${tiles} mt-6 sm:grid-cols-2 xl:grid-cols-4`}>
        {TILES.map(([name, big, small, icon]) => (
          <div key={name} className="bg-white p-5 dark:bg-navy-2">
            <div className="flex items-center justify-between gap-3">
              <dt className={label}>{name}</dt>
              <span className="grid h-8 w-8 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n={icon} className="h-4 w-4" /></span>
            </div>
            <dd className="mt-2 text-4xl font-bold tabular-nums tracking-tight">{stats.data ? big(stats.data) : '–'}</dd>
            <p className={`mt-1 text-xs ${muted}`}>{stats.data ? small(stats.data) : ' '}</p>
          </div>
        ))}
      </dl>
      {stats.error && <p role="alert" className="mt-2 text-sm font-medium text-red-700 dark:text-red-300">The numbers didn’t load: {stats.error.message}</p>}

      <div className={`${card} mt-6 overflow-hidden`}>
        <div className={`flex flex-wrap items-center justify-between gap-3 border-b px-3 ${line}`}>
          <div role="tablist" aria-label="Order status" className="flex gap-1 overflow-x-auto">
            {ORDER_TABS.map(([id, name]) => (
              <button key={id || 'all'} type="button" role="tab" aria-selected={status === id} onClick={() => go({ status: id, q })}
                className={`whitespace-nowrap border-b-2 px-3 py-3.5 text-sm font-bold transition ${status === id ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {name}
              </button>
            ))}
          </div>
          <form onSubmit={search} role="search" className="flex items-center gap-2 py-2 pr-2">
            <div className="relative">
              <Icon n="search" className={`pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 ${muted}`} />
              <input value={typed} onChange={(e) => setTyped(e.target.value)} maxLength={100}
                aria-label="Search by order reference, ticket number, buyer or event"
                placeholder="Reference, ticket, buyer or event" className={`${input} w-64 py-2 pl-9`} />
            </div>
            <button type="submit" className={btnGhostSm}>Search</button>
            {q && <button type="button" onClick={clear} className={btnGhostSm}>Clear</button>}
          </form>
        </div>

        <OrderList status={status} q={q} />
      </div>

      <p className={`mt-4 max-w-3xl text-xs ${muted}`}>
        Payments are simulated until BillPay is connected, so “Collected” is not real money yet.
        An order awaiting payment holds its tickets for 30 minutes, then expires and returns them to sale.
      </p>
    </>
  )
}