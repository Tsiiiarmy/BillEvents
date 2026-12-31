import { api } from './client'

// "0911 234 567", "911234567" or "251911234567" → "+251911234567" (what the server stores).
export function toE164(phone) {
  const d = String(phone ?? '').replace(/[\s()-]/g, '')
  if (/^[79]\d{8}$/.test(d)) return `+251${d}`
  if (/^0[79]\d{8}$/.test(d)) return `+251${d.slice(1)}`
  if (/^251[79]\d{8}$/.test(d)) return `+${d}`
  return d
}

// API user → the shape this site already uses. The phone loses its +251 because
// every phone box here shows "+251" as a fixed prefix in front of the number.
const toUser = (a) => ({
  id: a.id,
  name: a.name,
  email: a.email,
  phone: a.phone.replace(/^\+251/, ''),
  role: a.role,
  joinedAt: a.joinedAt,
})

/** GET /auth/me → who the session cookie belongs to (401 when signed out) */
export const fetchMe = (opts) => api('/auth/me', opts).then(toUser)

export const signUpRequest = ({ name, email, phone, password }) =>
  api('/auth/signup', { method: 'POST', body: { name, email, phone: toE164(phone), password } }).then(toUser)

/** id is an email or a phone number */
export const signInRequest = ({ id, password, remember }) =>
  api('/auth/signin', {
    method: 'POST',
    body: { id: id.includes('@') ? id.trim() : toE164(id), password, remember: !!remember },
  }).then(toUser)

export const signOutRequest = () => api('/auth/signout', { method: 'POST' })

/** Asks for a password link. The answer is the same whether or not the account exists. */
export const forgotRequest = (id) =>
  api("/auth/forgot", { method: "POST", body: { id: id.includes("@") ? id.trim() : toE164(id) } })

export const resetRequest = (token, password) =>
  api("/auth/reset", { method: "POST", body: { token, password } })

export const updateMeRequest = ({ name, email, phone }) =>
  api('/auth/me', { method: 'PUT', body: { name, email, phone: toE164(phone) } }).then(toUser)

export const changePasswordRequest = (current, next) =>
  api('/auth/password', { method: 'POST', body: { current, new: next } })