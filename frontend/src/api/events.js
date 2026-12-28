import { api, API_URL } from './client'
import { allEvents, stamp } from '../data/events'

// What the API doesn't hold yet (colours, map pin, organizer), looked up by id.
const looks = new Map(allEvents.map((e) => [String(e.id), e]))

// Category ids (what the server stores) → what this site shows.
const CATEGORY = {
  music: { category: 'Music', cat: 'Music', icon: 'music' },
  festivals: { category: 'Festivals', cat: 'Festival', icon: 'flag' },
  shows: { category: 'Shows', cat: 'Show', icon: 'mic' },
  exhibitions: { category: 'Exhibitions', cat: 'Exhibition', icon: 'frame' },
  outdoor: { category: 'Outdoor', cat: 'Outdoor', icon: 'mountain' },
  comedy: { category: 'Comedy', cat: 'Comedy', icon: 'smile' },
  arts_culture: { category: 'Arts & Culture', cat: 'Arts & Culture', icon: 'palette' },
  food_drink: { category: 'Food & Drink', cat: 'Food & Drink', icon: 'fork' },
}

// "Food & Drink" → "food_drink". Names are for people; ids are for the server.
export const toCategoryId = (name) =>
  String(name).toLowerCase().trim().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '')

const birr = (santim) => santim / 100 // the server counts in santim; screens show birr

// "/media/abc.jpg" (what the API sends) → a full address the browser can load.
const media = (path) => (path ? API_URL + path : null)

// Translates one API event into the shape every component here already uses.
// This is the ONLY place that knows both shapes.
export function toEvent(a) {
  const look = looks.get(a.id) ?? {}
  const kind = CATEGORY[a.category] ?? { category: a.category, cat: a.category, icon: 'calendar' }
  const tickets = a.tickets?.map((t) => ({ id: t.id, name: t.name, price: birr(t.priceSantim), note: t.note, soldOut: !!t.soldOut }))

  const when = stamp(new Date(a.startsAt)) // start + date, in the visitor's own time zone
  const [startDay] = when.date.split(' · ')
  // "11:00 PM" when it ends the same day, otherwise "Jan 09, 2027, 2:00 AM"
  let ends = null
  if (a.endsAt) {
    const [endDay, endTime] = stamp(new Date(a.endsAt)).date.split(' · ')
    ends = endDay === startDay ? endTime : `${endDay}, ${endTime}`
  }

  return {
    ...look, // grad, lat, lng, organizer, refundPolicy (until the API has them)
    id: a.id,
    featured: a.featured,
    soldOut: a.soldOut,
    title: a.title,
    ...kind,
    venue: a.venue,
    city: a.city,
    ...when,
    ends,
    minAge: a.minAge ?? 0,
    price: tickets?.length ? Math.min(...tickets.map((t) => t.price)) : birr(a.priceFromSantim ?? 0),
    description: a.description ?? look.description ?? '',
    // The organizer's uploaded cover wins; sample events fall back to their built-in photo.
    image: media(a.imageUrl) ?? look.image ?? null,
    images: (a.images ?? []).map((i) => ({ id: i.id, url: media(i.url) })),
    videoLink: a.videoLink ?? null,
    grad: look.grad ?? 'from-navy via-[#3364AA] to-aqua',
    organizer: look.organizer ?? { name: 'BillEvents organizer', verified: false },
    tickets: tickets ?? look.tickets ?? [],
  }
}

/** GET /events → { events, nextCursor } */
export async function listEvents({ category, city, featured, limit = 50 } = {}, opts) {
  const p = new URLSearchParams({ limit })
  if (category && category !== 'All') p.set('category', toCategoryId(category))
  if (city && city !== 'All') p.set('city', city)
  if (featured) p.set('featured', 'true')
  const res = await api(`/events?${p}`, opts)
  return { events: res.items.map(toEvent), nextCursor: res.nextCursor }
}

/** GET /events/:id → one event with its real ticket tiers */
export const getEvent = async (id, opts) => toEvent(await api(`/events/${encodeURIComponent(id)}`, opts))