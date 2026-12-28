import { api, apiBlob } from './client'

// Builds "?a=1&b=2", leaving out empty values.
const qs = (params) => {
  const p = new URLSearchParams()
  Object.entries(params).forEach(([k, v]) => { if (v !== undefined && v !== null && v !== '') p.set(k, v) })
  const s = p.toString()
  return s ? `?${s}` : ''
}

// ─── Organizer applications ───
const refPath = (ref) => `/staff/applications/${encodeURIComponent(ref)}`

export const getStats = (opts) => api('/staff/stats', opts)
export const listApplications = ({ status, cursor, limit = 20 }, opts) =>
  api(`/staff/applications${qs({ status, cursor, limit })}`, opts)
export const getApplication = (ref, opts) => api(refPath(ref), opts)
export const decideApplication = (ref, decision, note) =>
  api(`${refPath(ref)}/decision`, { method: 'POST', body: { decision, note } })
export const listAudit = ({ ref, before, limit = 50 } = {}, opts) =>
  api(`/staff/audit${qs({ ref, before, limit })}`, opts)

// ─── KYC documents (private: staff only) ───
export const listDocuments = (ref, opts) => api(`${refPath(ref)}/documents`, opts)
export const getDocumentBlob = (ref, id) => apiBlob(`${refPath(ref)}/documents/${encodeURIComponent(id)}`)

// ─── Events ───
const eventPath = (slug) => `/staff/events/${encodeURIComponent(slug)}`

export const getEventStats = (opts) => api('/staff/event-stats', opts)
export const listStaffEvents = ({ status, cursor, limit = 20 }, opts) =>
  api(`/staff/events${qs({ status, cursor, limit })}`, opts)
export const getStaffEvent = (slug, opts) => api(eventPath(slug), opts)
export const actOnEvent = (slug, action, note) =>
  api(`${eventPath(slug)}/action`, { method: 'POST', body: { action, note } })
export const listEventAudit = ({ before, limit = 50 } = {}, opts) =>
  api(`/staff/event-audit${qs({ before, limit })}`, opts)
// ─── Accounts ───
export const getUserStats = (opts) => api('/staff/user-stats', opts)
export const listUsers = ({ q, cursor, limit = 20 } = {}, opts) =>
  api(`/staff/users${qs({ q, cursor, limit })}`, opts)
export const listSignIns = ({ before, limit = 50 } = {}, opts) =>
  api(`/staff/sign-ins${qs({ before, limit })}`, opts)

// ─── Staff and roles (Owner only) ───
export const listTeam = (opts) => api('/staff/team', opts)
/** role is a staff role, or "customer" to take staff access away */
export const setStaffRole = (email, role) => api('/staff/team', { method: 'POST', body: { email, role } })
export const signOutStaff = (id) => api(`/staff/team/${encodeURIComponent(id)}/signout`, { method: 'POST' })
export const listRoleChanges = (opts) => api('/staff/role-changes', opts)


// ─── Orders and tickets (read-only) ───
export const getOrderStats = (opts) => api('/staff/order-stats', opts)
export const listOrders = ({ status, q, cursor, limit = 25 } = {}, opts) =>
  api(`/staff/orders${qs({ status, q, cursor, limit })}`, opts)
export const getOrder = (ref, opts) => api(`/staff/orders/${encodeURIComponent(ref)}`, opts)


// ─── Gate access and organizers (read-only) ───
export const listGateEvents = (opts) => api('/staff/gate', opts)
export const listGateScans = (opts) => api('/staff/gate/scans', opts)
export const listOrganizers = (opts) => api('/staff/organizers', opts)