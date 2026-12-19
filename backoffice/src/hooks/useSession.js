import { useSyncExternalStore } from 'react'

// Who is signed in. Kept in sessionStorage, so it disappears when the tab closes.
const KEY = 'billevents-staff-session'
const listeners = new Set()

function read() {
  try { return JSON.parse(sessionStorage.getItem(KEY)) } catch { return null }
}

let state = read() // { name, key, role } or null
const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => { listeners.add(cb); return () => listeners.delete(cb) }

export const getSession = () => state

export function signIn(session) {
  state = session
  try { sessionStorage.setItem(KEY, JSON.stringify(session)) } catch { /* storage unavailable */ }
  emit()
}

export function signOut() {
  state = null
  try { sessionStorage.removeItem(KEY) } catch { /* storage unavailable */ }
  emit()
}

export default function useSession() {
  return { session: useSyncExternalStore(subscribe, getSession), signIn, signOut }
}