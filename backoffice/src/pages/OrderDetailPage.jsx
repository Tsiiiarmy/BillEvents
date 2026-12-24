import { Link, useParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { avatar, btnGhostSm, card, divide, label, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import { getOrder } from '../api/staff'
import { PAYMENT_METHOD, SCAN_RESULT, TICKET_STATUS } from '../data/orders'
import { etb } from '../utils/birr'
import { fmtDateTime, initials } from '../utils/format'
import { OrderStatus } from './OrdersPage'

const Row = ({ name, children }) => (
  <div className="grid gap-1 py-3 sm:grid-cols-[11rem_1fr] sm:gap-4">
    <dt className={`text-sm ${muted}`}>{name}</dt>
    <dd className="break-words text-sm font-medium">{children || <span className={muted}>Not given</span>}</dd>
  </div>
)

const Section = ({ icon, title, aside, flush, children }) => (
  <section className={`${card} overflow-hidden`}>
    <h2 className={`flex items-center gap-2.5 border-b px-5 py-3.5 text-sm font-bold ${line}`}>
      <Icon n={icon} className={`h-4 w-4 ${muted}`} /><span className="flex-1">{title}</span>
      {aside && <span className={`font-medium ${muted}`}>{aside}</span>}
    </h2>
    {flush ? children : <div className="px-5 py-1">{children}</div>}
  </section>
)

const Meta = ({ name, children }) => (
  <div><dt className={label}>{name}</dt><dd className="mt-0.5 text-sm font-bold">{children}</dd></div>
)

const Pill = ({ kind }) => (
  <span className={`inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-bold ${kind.tone}`}>
    <Icon n={kind.icon} className="h-3.5 w-3.5" />{kind.word}
  </span>
)

const Amount = ({ name, santim, strong }) => (
  <div className={`flex items-baseline justify-between gap-4 py-2 text-sm ${strong ? 'font-bold' : ''}`}>
    <dt className={strong ? '' : muted}>{name}</dt>
    <dd className="tabular-nums">{etb(santim)}</dd>
  </div>
)

// One plain sentence about where the order stands, for whoever is on the phone with the buyer.
function standing(o) {
  const used = o.tickets.filter((t) => t.status === 'used').length
  switch (o.status) {
    case 'paid':
      return used === 0
        ? `Paid. ${o.tickets.length === 1 ? 'The ticket has' : `All ${o.tickets.length} tickets have`} not been used yet.`
        : `Paid. ${used} of ${o.tickets.length} ${o.tickets.length === 1 ? 'ticket' : 'tickets'} checked in at the door.`
    case 'pending':
      return `Not paid yet. The tickets are held until ${fmtDateTime(o.expiresAt)}, then they return to sale.`
    case 'expired':
      return 'Never paid. The 30-minute hold ran out and the tickets returned to sale. No tickets were issued.'
    case 'cancelled':
      return 'The buyer left checkout before paying. The tickets returned to sale. No tickets were issued.'
    default:
      return 'The payment did not go through. No tickets were issued.'
  }
}

export default function OrderDetailPage() {
  const { ref } = useParams()
  const order = useLoad((o) => getOrder(ref, o), [ref])
  useTitle(ref.toUpperCase())

  const back = (
    <Link to="/orders" className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}>
      <Icon n="arrowleft" className="h-4 w-4" />All orders
    </Link>
  )

  if (order.error?.status === 404) return <>{back}<div className={`${card} mt-4`}><Empty art="sheet" title="No order has this reference" text={`Check the reference ${ref} and try again. An order reference looks like BE-7KQ2MX.`} /></div></>
  if (order.error) return <>{back}<div className={`${card} mt-4`}><ErrorState error={order.error} onRetry={order.reload} /></div></>
  if (!order.data) return <>{back}<div className={`${card} mt-4`}><Loading rows={6} /></div></>

  const o = order.data
  const sameEmail = o.contact.email === o.account.email

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {back}
        <button type="button" onClick={order.reload} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh</button>
      </div>

      <div className={`${card} mt-4 p-5 sm:p-6`}>
        <div className="flex flex-wrap items-center gap-4">
          <span aria-hidden="true" className={`${avatar} h-12 w-12 text-base`}>{initials(o.contact.name)}</span>
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-2xl font-bold tabular-nums tracking-tight">{o.ref}</h1>
            <p className={`truncate text-sm ${muted}`}>{o.contact.name}, {o.event.title}</p>
          </div>
          <OrderStatus status={o.status} />
        </div>
        <p className={`mt-4 border-l-2 pl-3 text-sm ${line}`}>{standing(o)}</p>
        <dl className={`mt-5 grid grid-cols-2 gap-4 border-t pt-4 sm:grid-cols-4 ${line}`}>
          <Meta name="Placed">{fmtDateTime(o.createdAt)}</Meta>
          <Meta name="Paid">{o.paidAt ? fmtDateTime(o.paidAt) : '–'}</Meta>
          <Meta name="Paid with">{o.paymentMethod ? `${PAYMENT_METHOD[o.paymentMethod] ?? o.paymentMethod} (simulated)` : '–'}</Meta>
          <Meta name="Total">{etb(o.totalSantim)}</Meta>
        </dl>
      </div>

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
        <div className="grid gap-6">
          <Section icon="ticket" title="Tickets" aside={o.tickets.length ? `${o.tickets.length} issued` : undefined} flush>
            {o.tickets.length === 0 ? (
              <p className={`px-5 py-6 text-sm ${muted}`}>No tickets. Tickets are issued only when an order is paid.</p>
            ) : (
              <ul>
                {o.tickets.map((t) => (
                  <li key={t.code} className={`flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3.5 last:border-0 ${line}`}>
                    <span className="min-w-0">
                      <span className="block font-mono text-sm font-bold tracking-wider">{t.code}</span>
                      <span className={`block text-xs ${muted}`}>{t.tierName}{t.usedAt ? `, checked in ${fmtDateTime(t.usedAt)}` : ''}</span>
                    </span>
                    <Pill kind={TICKET_STATUS[t.status] ?? TICKET_STATUS.void} />
                  </li>
                ))}
              </ul>
            )}
          </Section>

          <Section icon="scan" title="At the door" aside={o.scans.length ? `${o.scans.length} ${o.scans.length === 1 ? 'scan' : 'scans'}` : undefined} flush>
            {o.scans.length === 0 ? (
              <p className={`px-5 py-6 text-sm ${muted}`}>Nobody has scanned a ticket from this order.</p>
            ) : (
              <ol>
                {o.scans.map((s, i) => (
                  <li key={`${s.at}-${i}`} className={`flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3.5 last:border-0 ${line}`}>
                    <span className="min-w-0">
                      <Pill kind={SCAN_RESULT[s.result] ?? SCAN_RESULT.undone} />
                      <span className={`mt-1.5 block text-xs ${muted}`}>Ticket <span className="font-mono">{s.ticket}</span>, scanned by <b className="font-bold">{s.by}</b></span>
                    </span>
                    <span className={`text-sm tabular-nums ${muted}`}>{fmtDateTime(s.at)}</span>
                  </li>
                ))}
              </ol>
            )}
          </Section>

          <Section icon="calendar" title="Event">
            <dl className={divide}>
              <Row name="Event">{o.event.title}</Row>
              <Row name="Starts">{fmtDateTime(o.event.startsAt)}</Row>
              <Row name="Venue">{o.event.venue}, {o.event.city}</Row>
            </dl>
          </Section>
        </div>

        <div className="grid gap-6">
          <section className={`${card} p-5`}>
            <h2 className="text-sm font-bold">Amounts</h2>
            <ul className={`mt-3 ${divide}`}>
              {o.items.map((it) => (
                <li key={it.name} className="flex items-baseline justify-between gap-4 py-2 text-sm">
                  <span className="min-w-0 truncate">{it.name} <span className={muted}>× {it.quantity}</span></span>
                  <span className="tabular-nums">{etb(it.unitPriceSantim * it.quantity)}</span>
                </li>
              ))}
            </ul>
            <dl className={`mt-2 border-t pt-2 ${line}`}>
              <Amount name="Subtotal" santim={o.subtotalSantim} />
              <Amount name="BillEvents service fee" santim={o.feeSantim} />
              <Amount name="Total" santim={o.totalSantim} strong />
            </dl>
          </section>

          <section className={card}>
            <h2 className={`border-b px-5 py-3.5 text-sm font-bold ${line}`}>Buyer</h2>
            <dl className={`px-5 ${divide}`}>
              <Row name="Name on the order">{o.contact.name}</Row>
              <Row name="Email"><a href={`mailto:${o.contact.email}`} className="underline underline-offset-2">{o.contact.email}</a></Row>
              <Row name="Phone"><a href={`tel:${o.contact.phone}`} className="underline underline-offset-2">{o.contact.phone}</a></Row>
              <Row name="Bought with account">
                {o.account.name}
                {!sameEmail && <span className={`block text-xs ${muted}`}>{o.account.email}</span>}
              </Row>
            </dl>
            {!sameEmail && (
              <p className={`border-t px-5 py-3 text-xs ${line} ${muted}`}>
                The order’s contact email differs from the account’s. Confirm you’re speaking to the account holder before sharing details.
              </p>
            )}
          </section>

          <section className={`${card} p-5`}>
            <h2 className="flex items-center gap-2 text-sm font-bold"><Icon n="shield" className={`h-4 w-4 ${muted}`} />What you can’t see, and why</h2>
            <p className={`mt-2 text-xs ${muted}`}>
              Ticket numbers show only their last four characters, and the QR code is never sent to the back office. That’s enough to confirm a ticket with a caller, and not enough to get through a door.
            </p>
            <p className={`mt-2 text-xs ${muted}`}>
              Cancelling, refunding and voiding aren’t available yet. They wait for BillPay and an agreed refund policy.
            </p>
          </section>
        </div>
      </div>
    </>
  )
}