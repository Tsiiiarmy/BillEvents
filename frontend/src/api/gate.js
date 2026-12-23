import { api } from './client'

const path = (eventId) => `/gate/${encodeURIComponent(eventId)}`

/** GET /gate/:event → { event: { id, title }, checkedIn, total } (only for the event's owner) */
export const getGate = (eventId, opts) => api(path(eventId), opts)

/**
 * POST /gate/:event/scan: asks the server to admit this ticket.
 * code is exactly what the camera read, or what was typed.
 * A door can't wait 15 seconds, so this gives up after 8.
 */
export const scanTicket = (eventId, code) =>
  api(`${path(eventId)}/scan`, { method: 'POST', body: { code }, timeout: 8000 })

/** POST /gate/:event/undo: reverses a check-in made by mistake */
export const undoScan = (eventId, code) =>
  api(`${path(eventId)}/undo`, { method: 'POST', body: { code }, timeout: 8000 })


/**
 * GET /organizer/events → { items: [...] } the signed-in organizer's events.
 * 401 = not signed in, 403 = this account isn't an approved organizer.
 */
export const listGateEvents = (opts) => api('/organizer/events', opts)