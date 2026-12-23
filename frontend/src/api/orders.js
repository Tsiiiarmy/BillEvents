import { api } from './client'

/**
 * A fresh idempotency key: one per checkout ATTEMPT.
 * Keep it and send the same one again if the request has to be retried:
 * the server then returns the first order instead of making a second.
 */
export const newCheckoutKey = () =>
  (crypto.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`)

/**
 * POST /orders: reserves the tickets for 30 minutes.
 * items: [{ tierId: 'regular', quantity: 2 }]   contact: { name, email, phone }
 * Notice there are no prices: the server works out every amount itself.
 */
export const createOrder = ({ eventId, items, contact }, key) =>
  api('/orders', {
    method: 'POST',
    headers: { 'Idempotency-Key': key },
    body: { eventId, items, contact },
  })

/** GET /orders → { items: [...] } my orders, newest first */
export const listOrders = (opts) => api('/orders', opts)

/** GET /orders/:ref → one of my orders, with its tickets */
export const getOrder = (ref, opts) => api(`/orders/${encodeURIComponent(ref)}`, opts)

// The website's name for a payment method → the server's.
const SERVER_METHOD = { cbebirr: 'cbe_birr' }
// ...and back again.
export const siteMethodId = (id) => (id === 'cbe_birr' ? 'cbebirr' : id)

/** POST /orders/:ref/pay: SIMULATED until BillPay is connected. */
export const payOrder = (ref, methodId) =>
  api(`/orders/${encodeURIComponent(ref)}/pay`, { method: 'POST', body: { method: SERVER_METHOD[methodId] ?? methodId } })

/** POST /orders/:ref/cancel: gives the reserved tickets back */
export const cancelOrder = (ref) =>
  api(`/orders/${encodeURIComponent(ref)}/cancel`, { method: 'POST' })