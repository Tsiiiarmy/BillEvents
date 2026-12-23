import { SERVICE_FEE, FREE_IS_FREE } from '../data/checkout'
import { translate, getLang } from '../hooks/useLanguage'

// 1500 → "1,500"   262.5 → "262.50". Cents appear only when they exist.
function format(value) {
  const n = Math.round((value || 0) * 100) / 100
  const whole = Number.isInteger(n)
  return n.toLocaleString('en-US', { minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: 2 })
}

/** 1500 → "1,500 ETB", or "1,500 ብር", "1,500 Birr" in the current language. */
export function etb(amount) {
  return translate(getLang(), 'card.currency', { amount: format(amount) })
}

/** 1500 → "1,500" (when the unit is shown separately) */
export function amount(value) {
  return format(value)
}

const clamp = (n, lo, hi) => Math.min(hi, Math.max(lo, n))

/**
 * Service fee for ONE ticket at a given price, in birr.
 * Worked out in whole santim, exactly as the server does, so the two always agree.
 * This is only a PREVIEW: the amount charged is the one the server calculates.
 */
export function feeForTicket(price) {
  if (FREE_IS_FREE && price <= 0) return 0
  if (SERVICE_FEE.mode === 'flat') return SERVICE_FEE.flat
  const santim = Math.round(price * 100)
  const fee = Math.round(santim * SERVICE_FEE.rate)
  return clamp(fee, SERVICE_FEE.min * 100, SERVICE_FEE.max * 100) / 100
}

// Adds birr amounts without floating-point crumbs (0.1 + 0.2 = 0.30000000000000004).
const sum = (list, pick) => list.reduce((s, x) => s + Math.round(pick(x) * 100), 0) / 100

/**
 * Totals for a list of line items.
 * items: [{ id, name, price, qty }]
 * → { qty, subtotal, serviceFee, total, lines }
 */
export function calcTotals(items = []) {
  const lines = items
    .filter((i) => i.qty > 0)
    .map((i) => {
      const lineSubtotal = Math.round(i.price * 100) * i.qty / 100
      const lineFee = Math.round(feeForTicket(i.price) * 100) * i.qty / 100
      return { ...i, lineSubtotal, lineFee, lineTotal: Math.round((lineSubtotal + lineFee) * 100) / 100 }
    })

  const qty = lines.reduce((s, l) => s + l.qty, 0)
  const subtotal = sum(lines, (l) => l.lineSubtotal)
  const serviceFee = sum(lines, (l) => l.lineFee)

  return { qty, subtotal, serviceFee, total: Math.round((subtotal + serviceFee) * 100) / 100, lines }
}

/** Turn TicketSelector's { early: 2, vip: 1 } into line items for an event. */
export function itemsFromQty(event, qtyMap = {}) {
  return (event?.tickets || [])
    .map((t) => ({ id: t.id, name: t.name, price: t.price, qty: qtyMap[t.id] || 0 }))
    .filter((i) => i.qty > 0)
}