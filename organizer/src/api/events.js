import { api } from './client'
import { categoryById, categoryByName } from '../data/eventForm'
import { toLocalParts } from '../utils/eventFormat'

// TEMPORARY: the application ref stands in for a login until accounts exist.
const as = (ref) => ({ 'X-Application-Ref': ref })
const path = (slug) => `/organizer/events/${encodeURIComponent(slug)}`

export const listMyEvents = (ref, opts) => api('/organizer/events', { ...opts, headers: as(ref) })
export const getMyEvent = (ref, slug, opts) => api(path(slug), { ...opts, headers: as(ref) })
export const createEvent = (ref, form) => api('/organizer/events', { method: 'POST', body: toEventRequest(form), headers: as(ref) })
export const updateEvent = (ref, slug, form) => api(path(slug), { method: 'PUT', body: toEventRequest(form), headers: as(ref) })
/** action: "submit" or "publish" */
export const eventAction = (ref, slug, action) => api(`${path(slug)}/${action}`, { method: 'POST', headers: as(ref) })

// Form → API. The ONLY place that knows both shapes.
export function toEventRequest(f) {
  return {
    title: f.title,
    category: categoryByName(f.category)?.id ?? '',
    description: f.description,
    venue: f.venue,
    city: f.city,
    startsAt: new Date(`${f.date}T${f.time}`).toISOString(), // your local time, sent as UTC
    tickets: f.tickets.map((t) => ({ name: t.name, priceSantim: Math.round(Number(t.price) * 100), note: t.note })),
  }
}

// API → form, for editing.
export function toEventForm(e) {
  return {
    title: e.title,
    category: categoryById(e.category).name,
    description: e.description ?? '',
    venue: e.venue,
    city: e.city,
    ...toLocalParts(e.startsAt),
    tickets: e.tickets.map((t) => ({ name: t.name, price: String(t.priceSantim / 100), note: t.note ?? '' })),
  }
}