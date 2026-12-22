import { api } from './client'

// "0911 234 567" → "+251911234567", the form the server stores.
function toE164(phone) {
  const d = String(phone ?? '').replace(/[\s()-]/g, '')
  if (/^[79]\d{8}$/.test(d)) return `+251${d}`
  if (/^0[79]\d{8}$/.test(d)) return `+251${d.slice(1)}`
  if (/^251[79]\d{8}$/.test(d)) return `+${d}`
  return d
}

/** GET /auth/me → who the session cookie belongs to. A 401 here just means "nobody". */
export const fetchMe = () => api('/auth/me', { quiet: true })

/** id is an email or a phone. Staff sessions last 12 hours: never "remember me" on a work screen. */
export const signInRequest = ({ id, password }) =>
  api('/auth/signin', {
    method: 'POST',
    quiet: true,
    body: { id: id.includes('@') ? id.trim() : toE164(id), password, remember: false },
  })

export const signOutRequest = () => api('/auth/signout', { method: 'POST', quiet: true })