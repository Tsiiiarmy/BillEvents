import { useSyncExternalStore } from 'react'
import { ApiError, onUnauthorized } from '../api/client'
import { fetchMe, signInRequest, signOutRequest } from '../api/auth'
import { ROLES } from '../data/nav'

/**
 * The signed-in staff member: { id, name, email, phone, role }.
 *
 * The real proof is a session cookie this page cannot read. We keep a copy of the
 * profile in sessionStorage only so the screen doesn't flash "sign in" on reload;
 * the server is asked on every load, and its answer wins.
 */
const KEY = 'billevents-staff'
const listeners = new Set()

// The old version stored the shared staff key here. Make sure it is gone.
try { sessionStorage.removeItem('billevents-staff-session') } catch { /* storage unavailable */ }

function read() {
  try { return JSON.parse(sessionStorage.getItem(KEY)) } catch { return null }
}

let state = read()
let checked = false // has the server confirmed (or denied) the session yet?

const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => { listeners.add(cb); return () => listeners.delete(cb) }

const isStaff = (user) => !!user && Object.hasOwn(ROLES, user.role)

function set(user) {
  state = user
  try {
    if (user) sessionStorage.setItem(KEY, JSON.stringify(user))
    else sessionStorage.removeItem(KEY)
  } catch { /* storage unavailable */ }
  emit()
}

// Any request that comes back 401 means the session ended: show the sign-in screen.
onUnauthorized(() => set(null))

/** Asks the server who the cookie belongs to. Runs once when the app starts. */
export function refreshSession() {
  return fetchMe()
    .then((user) => set(isStaff(user) ? user : null))
    .catch((err) => {
      if (err.status === 401 || err.status === 403) set(null)
      // offline or server down: keep the last known user; requests will fail visibly
    })
    .finally(() => { checked = true; emit() })
}
refreshSession()

export const getSession = () => state

/** Sign in with { id, password }. Throws ApiError (401 wrong, 403 not staff, 429 too many). */
export async function signIn(credentials) {
  const user = await signInRequest(credentials)
  if (!isStaff(user)) {
    throw new ApiError(403, { error: 'This account has no staff access. Ask an owner to give it a role.' })
  }
  set(user)
  return user
}

/** Ends the session on the server too, so the cookie is worthless afterwards. */
export function signOut() {
  set(null)
  return signOutRequest().catch(() => { /* offline: the session expires by itself within 12 hours */ })
}

export default function useSession() {
  const session = useSyncExternalStore(subscribe, getSession)
  const ready = useSyncExternalStore(subscribe, () => checked)
  return { session, ready, signIn, signOut }
}