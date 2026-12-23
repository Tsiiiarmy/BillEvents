import { useSyncExternalStore } from 'react'
import { getUser, subscribeAuth } from './useAuth'
import { getMyApplication } from '../api/applications'

/**
 * Where the signed-in account stands as an organizer.
 *
 * The SERVER decides the status. This browser additionally remembers the form it
 * filled in (answers, document names), so the status page can show a summary.
 * That local copy is tagged with the account it belongs to and is thrown away the
 * moment a different account signs in.
 */
const KEY = 'billevents-organizer'
const listeners = new Set()
const NOBODY = { status: 'none' }

function read() {
  try { return JSON.parse(localStorage.getItem(KEY)) } catch { return null }
}

let state = read() ?? NOBODY // { userId, status, application, review }
let checked = false          // has the server answered for the current account yet

const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => { listeners.add(cb); return () => listeners.delete(cb) }

function save(next) {
  state = next
  try {
    if (next === NOBODY) localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, JSON.stringify(next))
  } catch { /* storage unavailable */ }
  emit()
}

// The team's decision, in the shape the status page already understands.
function toReview(a) {
  if (!a.reviewedAt) return null
  return {
    reason: a.reviewNote,
    reviewedAt: a.reviewedAt,
    canResubmit: a.status === 'rejected', // a rejected applicant may apply again
    changes: a.status === 'changes_required' && a.reviewNote
      ? [{ step: 0, title: 'Requested by BillEvents', note: a.reviewNote }]
      : [],
  }
}

/** Asks the server where this account stands. Runs at start-up and whenever the account changes. */
export async function refreshOrganizer() {
  const user = getUser()
  if (!user) { checked = true; save(NOBODY); return }

  // A different account than the one our local copy belongs to: forget it first.
  if (state.userId !== user.id) { checked = false; save({ userId: user.id, status: 'none' }) }

  try {
    const { application: a } = await getMyApplication()
    if (!a) {
      save({ userId: user.id, status: 'none' })
    } else {
      // Keep the locally remembered form only if it is for this very application.
      const local = state.application?.id === a.ref ? state.application : {}
      save({
        userId: user.id,
        status: a.status,
        review: toReview(a),
        application: { ...local, id: a.ref, submittedAt: a.submittedAt, server: a.answers, documents: a.documents ?? [] },
      })
    }
  } catch {
    /* offline or server down: keep showing the last known state for this account */
  }
  checked = true
  emit()
}
subscribeAuth(refreshOrganizer)

/** Used right after submitting, to remember the form that was just sent. */
export function setOrganizer(next) {
  save({ ...state, ...next, userId: getUser()?.id })
}

export function resetOrganizer() {
  save(NOBODY)
}

/** Returns { status, application, review, ready, refresh, setOrganizer, resetOrganizer }. */
export default function useOrganizer() {
  const data = useSyncExternalStore(subscribe, () => state)
  const ready = useSyncExternalStore(subscribe, () => checked)
  return { ...data, ready, refresh: refreshOrganizer, setOrganizer, resetOrganizer }
}