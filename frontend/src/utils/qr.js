/**
 * What goes inside the QR square.
 *
 * The SERVER makes it: "BE1.<ticket code>.<signature>". The signature can only be
 * produced with a secret key the server holds, so a ticket cannot be forged, and
 * the gate asks the server to check it. Nothing here can create a valid one.
 */
export const QR_VERSION = 'BE1'

/** → "BE1.4JTN-9QKD-2MR7.Xk3…" (the server's signed text for this ticket) */
export function ticketPayload(order, ticket) {
  // A ticket copied to this browser before signing existed has no signed text yet:
  // show its plain code, which the gate treats like a code typed by hand.
  return ticket.qr ?? ticket.code
}

/** Reads the ticket code out of a scanned QR. Returns null if it isn't ours. */
export function parseTicketPayload(text = '') {
  const [version, code, signature] = String(text).trim().split('.')
  if (version !== QR_VERSION || !code || !signature) return null
  return { ref: null, code }
}