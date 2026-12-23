import { useEffect, useMemo, useSyncExternalStore } from 'react'
import useAuth from './useAuth'
import { getOrder, listOrders, siteMethodId } from '../api/orders'
import { PAYMENT_METHODS } from '../data/checkout'

/**
 * The signed-in person's PAID orders and their tickets.
 *
 * The server owns them. This file keeps a copy in the browser so screens open
 * instantly, and translates the server's shape into the one the ticket screens
 * already use. That is why those screens didn't have to change.
 */
const KEY = 'billevents-orders'
const listeners = new Set()

function read() {
  try {
    const parsed = JSON.parse(localStorage.getItem(KEY))
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

let state = read()

const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => {
  listeners.add(cb)
  return () => listeners.delete(cb)
}
const getSnapshot = () => state

function persist() {
  try {
    localStorage.setItem(KEY, JSON.stringify(state))
  } catch {
    /* storage unavailable */
  }
  emit()
}

// → "Dec 24, 2026 · 7:00 PM", the same text the event page shows.
const eventDateText = (d) =>
  `${d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })} · ${d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}`

/**
 * Server order → the shape the ticket screens use.
 * known: what this browser already remembers about the order (the event photo it
 * saw at checkout, a check-in done at the gate on this device), which is kept.
 */
function toOrder(o, userId, known = {}) {
  const start = new Date(o.event.startsAt)
  const items = o.items.map((i) => ({ id: i.name, name: i.name, price: i.unitPriceSantim / 100, qty: i.quantity }))
  const methodId = o.paymentMethod ? siteMethodId(o.paymentMethod) : null
  const method = PAYMENT_METHODS.find((m) => m.id === methodId)

  const count = {}
  const tickets = o.tickets.map((tk) => {
    const item = items.find((i) => i.name === tk.tierName)
    count[tk.tierName] = (count[tk.tierName] ?? 0) + 1
    const was = known.tickets?.find((k) => k.code === tk.code)
    // The gate still runs in the browser, so a check-in made on this device is remembered here.
    const used = tk.status === 'used' || was?.status === 'used'
    return {
      code: tk.code,
      tierId: tk.tierName,
      tierName: tk.tierName,
      price: item?.price ?? 0,
      seat: `${count[tk.tierName]} of ${item?.qty ?? 1}`,
      qr: tk.qr ?? was?.qr ?? null, // the server's signed text for the QR
      status: used ? 'used' : tk.status,
      checkedInAt: tk.usedAt ?? was?.checkedInAt ?? null,
      eventId: o.event.id,
    }
  })

  return {
    ref: o.ref,
    status: o.status,
    paidAt: o.paidAt,
    method: methodId ? { id: methodId, name: method?.name ?? methodId } : null,
    userId,
    contact: o.contact ?? null,

    eventId: o.event.id,
    eventTitle: o.event.title,
    eventDate: known.eventDate ?? eventDateText(start),
    eventStart: known.eventStart ?? o.event.startsAt,
    eventVenue: o.event.venue,
    eventCity: o.event.city,
    eventImage: known.eventImage ?? null,
    eventGrad: known.eventGrad ?? null,

    items,
    subtotal: o.subtotalSantim / 100,
    serviceFee: o.feeSantim / 100,
    total: o.totalSantim / 100,
    quantity: items.reduce((s, i) => s + i.qty, 0),

    tickets,
  }
}

let loading = null // the request in flight, so five components asking at once make one request
let lastLoad = { uid: null, at: 0 }

/** Reads the person's paid orders from the server and replaces the browser's copy. */
export function refreshOrders(uid, { force = false } = {}) {
  if (!uid) return Promise.resolve()
  if (loading) return loading
  if (!force && lastLoad.uid === uid && Date.now() - lastLoad.at < 5000) return Promise.resolve()

  loading = (async () => {
    try {
      const { items } = await listOrders()
      const paid = items.filter((o) => o.status === 'paid').slice(0, 25)
      const details = await Promise.all(paid.map((o) => getOrder(o.ref)))
      state = details.map((o) => toOrder(o, uid, state.find((k) => k.ref === o.ref && k.userId === uid)))
      lastLoad = { uid, at: Date.now() }
      persist()
    } catch {
      /* offline or signed out: keep showing the copy we have */
    } finally {
      loading = null
    }
  })()
  return loading
}

/**
 * Called the moment a payment is confirmed: adds the new order straight away,
 * with the event photo and date the checkout already had.
 */
export function addPaidOrder(serverOrder, draft, userId) {
  const order = toOrder(serverOrder, userId, {
    eventDate: draft?.eventDate,
    eventStart: draft?.eventStart,
    eventImage: draft?.eventImage ?? null,
    eventGrad: draft?.eventGrad ?? null,
  })
  state = [order, ...state.filter((o) => o.ref !== order.ref)]
  persist()
  return order
}

/**
 * Applies `change` to the one ticket with this code, but only if `when(ticket)`
 * is true. Saves and notifies only if something actually changed.
 */
function updateTicket(code, when, change) {
  let changed = false
  const next = state.map((order) => {
    if (!order.tickets.some((t) => t.code === code && when(t))) return order
    return {
      ...order,
      tickets: order.tickets.map((t) => {
        if (t.code !== code || !when(t)) return t
        changed = true
        return { ...t, ...change() }
      }),
    }
  })
  if (changed) {
    state = next
    persist()
  }
  return changed
}

// The gate screen is still browser-only: these work on this device's copy.
// They move to the server with signed QR codes (the next stage).
export function findOrder(ref) {
  return state.find((o) => o.ref === ref) ?? null
}

export function findTicket(code) {
  for (const order of state) {
    const ticket = order.tickets.find((t) => t.code === code)
    if (ticket) return { order, ticket }
  }
  return null
}

/** Marks a valid ticket as used. Returns true if it changed. */
export function checkInTicket(code) {
  return updateTicket(
    code,
    (t) => t.status === 'valid',
    () => ({ status: 'used', checkedInAt: new Date().toISOString() }),
  )
}

/** Reverses a check-in made by mistake: used → valid, so it can be scanned again. */
export function undoCheckIn(code) {
  return updateTicket(
    code,
    (t) => t.status === 'used',
    () => ({ status: 'valid', checkedInAt: null }),
  )
}

/** Forgets this browser's COPY. The orders are safe on the server and come back on the next load. */
export function clearOrders() {
  state = []
  lastLoad = { uid: null, at: 0 }
  persist()
}

/**
 * Returns {
 *   orders,      ← the signed-in person's paid orders
 *   allOrders,   ← every order copied to this device (the gate uses this)
 *   refresh, findOrder, findTicket, checkInTicket, undoCheckIn, clearOrders, clearMyOrders
 * }
 */
export default function useOrders() {
  const all = useSyncExternalStore(subscribe, getSnapshot)
  const { user } = useAuth()
  const uid = user?.id ?? null

  // Signed in (or switched account): ask the server for this person's orders.
  useEffect(() => {
    if (uid) refreshOrders(uid)
  }, [uid])

  const orders = useMemo(() => (uid ? all.filter((o) => o.userId === uid) : []), [all, uid])

  return {
    orders,
    allOrders: all,
    refresh: () => refreshOrders(uid, { force: true }),
    findOrder,
    findTicket,
    checkInTicket,
    undoCheckIn,
    clearOrders,
    clearMyOrders: clearOrders,
  }
}