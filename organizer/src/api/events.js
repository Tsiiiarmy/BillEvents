import { api, mediaUrl } from './client'
import { AGES, categoryById, categoryByName } from '../data/eventForm'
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

/** Sends one photo. Uploads can be slow on mobile data, so they get a full minute. */
export function uploadEventPhoto(ref, slug, file) {
  const form = new FormData()
  form.append('file', file)
  return api(`${path(slug)}/images`, { method: 'POST', form, headers: as(ref), timeout: 60000 })
}
export const deleteEventPhoto = (ref, slug, id) =>
  api(`${path(slug)}/images/${encodeURIComponent(id)}`, { method: 'DELETE', headers: as(ref) })

const toUtc = (date, time) => new Date(`${date}T${time}`).toISOString() // your local time, sent as UTC

// Form → API. The ONLY place that knows both shapes.
export function toEventRequest(f) {
  return {
    title: f.title,
    category: categoryByName(f.category)?.id ?? '',
    description: f.description,
    venue: f.venue,
    city: f.city,
    startsAt: toUtc(f.date, f.time),
    endsAt: f.endDate && f.endTime ? toUtc(f.endDate, f.endTime) : '',
    minAge: AGES.find((a) => a.label === f.minAge)?.value ?? 0,
    videoLink: f.videoLink.trim(),
    tickets: f.tickets.map((t) => ({
      name: t.name,
      priceSantim: Math.round(Number(t.price) * 100),
      quantity: Number(t.quantity),
      note: t.note,
    })),
  }
}

// API → form, for editing.
export function toEventForm(e) {
  const start = toLocalParts(e.startsAt)
  const end = e.endsAt ? toLocalParts(e.endsAt) : { date: '', time: '' }
  return {
    title: e.title,
    category: categoryById(e.category).name,
    description: e.description ?? '',
    venue: e.venue,
    city: e.city,
    date: start.date, time: start.time,
    endDate: end.date, endTime: end.time,
    minAge: AGES.find((a) => a.value === e.minAge)?.label ?? 'All ages',
    videoLink: e.videoLink ?? '',
    tickets: e.tickets.map((t) => ({ name: t.name, price: String(t.priceSantim / 100), quantity: String(t.quantity), note: t.note ?? '' })),
  }
}

// API photos → the list the form works with. "key" is only for React.
export const toPhotos = (e) => (e.images ?? []).map((i) => ({ key: i.id, id: i.id, url: mediaUrl(i.url) }))