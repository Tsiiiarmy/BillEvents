import { useSyncExternalStore } from 'react'
import { onUnauthorized } from '../api/client'
import { fetchMe, signInRequest, signOutRequest } from '../api/auth'

/**
 * Who is signed in to the organizer portal: { id, name, email, phone, role } or null.
 * Kept in memory only. The proof is a cookie this page can't read, so on every load
 * we simply ask the server.
 */
let user = null
let ready = false // has the server answered "who am I?" yet

const listeners = new Set() // React components
const watchers = new Set()  // other modules that must react when the account changes

const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => { listeners.add(cb); return () => listeners.delete(cb) }

function set(next) {
  user = next
  ready = true
  emit()
  watchers.forEach((w) => w(user))
}

export const getUser = () => user
/** fn(user) runs once the first check finishes, and again whenever the account changes. */
export const subscribeAuth = (fn) => { watchers.add(fn) }

// A request came back 401: the session ended somewhere else.
onUnauthorized(() => { if (user) set(null) })

/** Sign in with { id, password, remember }. Throws ApiError (401 wrong, 429 too many). */
export async function signIn(credentials) {
  const me = await signInRequest(credentials)
  set(me)
  return me
}

export function signOut() {
  set(null)
  return signOutRequest().catch(() => { /* offline: the session expires by itself */ })
}

// Ask once at start-up.
fetchMe().then(set).catch(() => set(null))

export default function useAuth() {
  const current = useSyncExternalStore(subscribe, getUser)
  const isReady = useSyncExternalStore(subscribe, () => ready)
  return { user: current, ready: isReady, signIn, signOut }
}