import { useSyncExternalStore } from 'react'
import { ApiError } from '../api/client'
import { changePasswordRequest, fetchMe, signInRequest, signOutRequest, signUpRequest, updateMeRequest } from '../api/auth'

/**
 * Who is signed in.
 *
 * The REAL proof is a session cookie that this page cannot read (HttpOnly).
 * What we keep in localStorage is only a copy of the profile, so the navbar can
 * show your name at once. It is not a secret and proves nothing: on every load
 * we ask the server, and the server's answer wins.
 */
const KEY = 'billevents-user'
const listeners = new Set()

function read() {
  try {
    return JSON.parse(localStorage.getItem(KEY))
  } catch {
    return null
  }
}

// One shared object so every component sees the same user instantly
let state = read() ?? null
let checked = false // has the server confirmed (or denied) the session yet?

const emit = () => listeners.forEach((l) => l())
const subscribe = (cb) => {
  listeners.add(cb)
  return () => listeners.delete(cb)
}
const getSnapshot = () => state
const getChecked = () => checked

function setUser(user) {
  state = user
  try {
    if (state) localStorage.setItem(KEY, JSON.stringify(state))
    else localStorage.removeItem(KEY)
  } catch {
    /* storage unavailable */
  }
  emit()
}

/** Asks the server who the cookie belongs to. Runs once when the app starts. */
export function refreshUser() {
  return fetchMe()
    .then(setUser)
    .catch((err) => {
      if (err.status === 401) setUser(null) // the session ended: forget the copy
      // any other failure (offline, server down): keep showing the last known user
    })
    .finally(() => {
      checked = true
      emit()
    })
}
refreshUser()

/** Sign in with { id, password, remember }. id is an email or a phone. Throws ApiError. */
export async function signIn(credentials = {}) {
  if (!credentials.id || !credentials.password) {
    throw new ApiError(401, { error: 'Sign in with your email or phone and your password.' })
  }
  const user = await signInRequest(credentials)
  setUser(user)
  return user
}

/** Create an account with { name, email, phone, password }. Signs you in too. Throws ApiError. */
export async function signUp(details) {
  const user = await signUpRequest(details)
  setUser(user)
  return user
}

/** Signs this browser out. The screen updates at once; the server is told in the background. */
export function signOut() {
  setUser(null)
  return signOutRequest().catch(() => {
    /* offline: the cookie stays until it expires, but this device shows signed out */
  })
}

/** Saves changes to name, email or phone on the server. Throws ApiError (422 or 409). */
export async function updateUser(patch = {}) {
  if (!state) return null
  const user = await updateMeRequest({ ...state, ...patch })
  setUser(user)
  return user
}

/** Changes the password. Every OTHER browser is signed out by the server. Throws ApiError. */
export const changePassword = (current, next) => changePasswordRequest(current, next)

/** Returns { user, isSignedIn, ready, signIn, signUp, signOut, updateUser, changePassword }. */
export default function useAuth() {
  const user = useSyncExternalStore(subscribe, getSnapshot)
  const ready = useSyncExternalStore(subscribe, getChecked)
  return { user, isSignedIn: Boolean(user), ready, signIn, signUp, signOut, updateUser, changePassword }
}