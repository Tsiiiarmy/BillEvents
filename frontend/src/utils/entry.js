import { parseTicketPayload } from './qr'
import { scanTicket, undoScan } from '../api/gate'

// The server's words → the names this screen already uses (keys of OUTCOMES).
const KIND = {
  admitted: 'ok',
  already_used: 'used',
  wrong_event: 'wrong_event',
  void: 'void',
  unknown: 'unknown',
  invalid: 'invalid',
  undone: 'undone',
  not_used: 'undone',
}

// What to print when there is no ticket to show: the code, never a long signed text.
const shown = (raw) => parseTicketPayload(raw)?.code ?? String(raw).trim().slice(0, 40)

function toVerdict(res, raw) {
  const tk = res.ticket
  const verdict = {
    kind: KIND[res.result] ?? 'invalid',
    code: tk?.code ?? shown(raw),
    checkedIn: res.checkedIn, // the door's running total, straight from the server
    total: res.total,
  }
  if (res.result === 'undone') Object.assign(verdict, { headline: 'Check-in undone', sub: 'This ticket can be scanned again.', icon: 'refresh' })
  if (res.result === 'not_used') Object.assign(verdict, { headline: 'Nothing to undo', sub: 'This ticket wasn’t checked in.', icon: 'info' })
  if (tk) {
    verdict.order = { ref: tk.orderRef, contact: { name: tk.holder }, eventId: res.event.id, eventTitle: res.event.title }
    verdict.ticket = { code: tk.code, tierName: tk.tierName, checkedInAt: tk.usedAt }
  }
  return verdict
}

// Not a verdict about the ticket: something stopped us from asking.
function problem(err, raw) {
  const say = (headline, sub, icon = 'alert') => ({ kind: 'problem', code: shown(raw), headline, sub, icon })
  if (err.status === 0) return say('No connection', 'The ticket was NOT checked. Check the internet and scan again.', 'wifi')
  if (err.status === 401) return say('Signed out', 'Sign in again to keep scanning.', 'lock')
  if (err.status === 404) return say('Not your event', 'Only the organizer’s account can scan tickets for this event.', 'lock')
  if (err.status === 429) return say('Too fast', 'Wait a few seconds, then scan again.', 'clock')
  return say('Something went wrong', 'The ticket was NOT checked. Try again.')
}

async function ask(action, raw, gateEventId) {
  if (!gateEventId) {
    return { kind: 'problem', code: '', headline: 'Choose an event', sub: 'Pick the event you’re scanning for first.', icon: 'calendar' }
  }
  const text = String(raw ?? '').trim()
  // A real ticket QR is about 40 characters. Anything huge isn't ours: don't even send it.
  if (!text || text.length > 200) return { kind: 'invalid', code: text.slice(0, 40) }
  try {
    return toVerdict(await action(gateEventId, text), text)
  } catch (err) {
    return problem(err, text)
  }
}

/**
 * Asks the SERVER whether this ticket may come in, and if so marks it used there.
 * This browser decides nothing: it only shows the answer.
 *
 * Returns { kind, code, order?, ticket?, checkedIn?, total?, headline?, sub?, icon? }.
 * kind is a key of OUTCOMES, or 'problem' / 'undone' (which carry their own words).
 */
export const verifyAndCheckIn = (raw, gateEventId = null) => ask(scanTicket, raw, gateEventId)

/** Reverses a check-in made by mistake. Same answer shape as above. */
export const undoCheckIn = (code, gateEventId = null) => ask(undoScan, code, gateEventId)