import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom'
import { Icon } from '../../components/common/Icon'
import { Field, SelectField, TextareaField } from '../../components/common/FormField'
import { ErrorBox, EventBanner, OrganizerPage, card, ghost, muted, primary } from '../../components/events/EventParts'
import useAsync from '../../hooks/useAsync'
import { mediaUrl } from '../../api/client'
import { createEvent, deleteEventPhoto, eventAction, getMyEvent, toEventForm, toPhotos, updateEvent, uploadEventPhoto } from '../../api/events'
import {
  AGES, CATEGORIES, EMPTY_EVENT, EMPTY_TICKET, MAX_PHOTOS, MAX_TICKETS, MIN_DESCRIPTION,
  PHOTO_MAX_MB, PHOTO_TYPES, categoryByName,
} from '../../data/eventForm'
import { CITIES } from '../../data/organizer'
import { fmtWhen } from '../../utils/eventFormat'

const len = (s) => [...s.trim()].length
const isPrice = (v) => v !== '' && /^\d+(\.\d{1,2})?$/.test(v) && Number(v) <= 10_000_000
const isQuantity = (v) => /^\d+$/.test(v) && Number(v) >= 1 && Number(v) <= 100_000
const VIDEO = /^https:\/\/(www\.|m\.)?(youtube\.com|youtu\.be|vimeo\.com)\//i
const at = (date, time) => new Date(`${date}T${time}`).getTime()

const GOOD_DESCRIPTION = [
  'What happens, and in what order',
  'Who is performing or hosting',
  'What the ticket includes',
  'What to bring, and what isn’t allowed',
]

// The same rules the server checks. Here for a friendly message; there for safety.
function validate(f) {
  const e = {}
  if (len(f.title) < 3 || len(f.title) > 120) e.title = 'Give your event a name, 3 to 120 characters.'
  if (!categoryByName(f.category)) e.category = 'Choose a category.'
  if (len(f.description) < MIN_DESCRIPTION) e.description = `Write at least ${MIN_DESCRIPTION} characters. Buyers decide from this.`
  if (len(f.venue) < 2) e.venue = 'Where does it take place?'
  if (len(f.city) < 2) e.city = 'Which city?'
  if (!f.date) e.date = 'Choose a date.'
  if (!f.time) e.time = 'Choose a start time.'
  if (f.date && f.time && at(f.date, f.time) < Date.now() + 3600_000) e.date = 'The event must start at least one hour from now.'
  if (!!f.endDate !== !!f.endTime) e.endDate = 'Fill in both the end date and the end time, or leave both empty.'
  else if (f.endDate && f.date && f.time && at(f.endDate, f.endTime) <= at(f.date, f.time)) e.endDate = 'The end must be after the start.'
  if (f.videoLink.trim() && !VIDEO.test(f.videoLink.trim())) e.videoLink = 'Use a YouTube or Vimeo link that starts with https://'
  const names = new Set()
  f.tickets.forEach((t, i) => {
    const name = t.name.trim().toLowerCase()
    if (!name) e[`tickets.${i}.name`] = 'Name this ticket type.'
    else if (names.has(name)) e[`tickets.${i}.name`] = 'Two ticket types have the same name.'
    names.add(name)
    if (!isPrice(t.price.trim())) e[`tickets.${i}.price`] = 'Enter a price, or 0 for free.'
    if (!isQuantity(t.quantity.trim())) e[`tickets.${i}.quantity`] = 'How many can you sell?'
  })
  return e
}

// The server names fields its own way: translate them to this form's names.
const SERVER_NAME = { startsAt: 'date', endsAt: 'endDate' }
const fromServer = (fields) =>
  Object.fromEntries(Object.entries(fields).map(([k, v]) => [SERVER_NAME[k] ?? k.replace('.priceSantim', '.price'), v]))

const Section = ({ icon, title, text, children }) => (
  <section className="border-t border-navy/10 pt-8 first:border-0 first:pt-0 dark:border-white/10">
    <h2 className="flex items-center gap-3 font-heading text-xl font-bold">
      <span className="grid h-9 w-9 place-items-center rounded-xl bg-mist text-navy dark:bg-navy dark:text-white"><Icon n={icon} className="h-4 w-4" /></span>
      {title}
    </h2>
    {text && <p className={`mt-2 text-sm ${muted}`}>{text}</p>}
    <div className="mt-5 grid gap-5">{children}</div>
  </section>
)

function EventForm({ appRef, slug, initial, initialPhotos = [] }) {
  const navigate = useNavigate()
  const [form, setForm] = useState(initial)
  const [photos, setPhotos] = useState(initialPhotos) // saved: { key, id, url }   new: { key, file, preview }
  const [removed, setRemoved] = useState([])           // ids of saved photos to delete on the next save
  const [photoError, setPhotoError] = useState('')
  const [errors, setErrors] = useState({})
  const [serverError, setServerError] = useState(null)
  const [busy, setBusy] = useState('') // '' | 'save' | 'submit'
  const inFlight = useRef(false)
  const saved = useRef(slug ?? null) // once created, later saves UPDATE it: never two drafts
  const fileInput = useRef(null)
  const previews = useRef(new Set())

  useEffect(() => { document.title = `${slug ? 'Edit event' : 'Create event'} — BillEvents` }, [slug])
  // Leaving the page: release the memory held by local photo previews.
  useEffect(() => () => previews.current.forEach((u) => URL.revokeObjectURL(u)), [])

  const set = (key) => (value) => {
    setForm((f) => ({ ...f, [key]: value }))
    setErrors((e) => ({ ...e, [key]: undefined }))
  }
  const setTicket = (i, key) => (value) => {
    setForm((f) => ({ ...f, tickets: f.tickets.map((t, n) => (n === i ? { ...t, [key]: value } : t)) }))
    setErrors((e) => ({ ...e, [`tickets.${i}.${key}`]: undefined }))
  }
  const addTicket = () => setForm((f) => ({ ...f, tickets: [...f.tickets, EMPTY_TICKET] }))
  const removeTicket = (i) => { setForm((f) => ({ ...f, tickets: f.tickets.filter((_, n) => n !== i) })); setErrors({}) }

  // Photos are only chosen here. They travel to the server when you save.
  const addPhotos = (files) => {
    const next = []
    let problem = ''
    for (const file of files) {
      if (photos.length + next.length >= MAX_PHOTOS) { problem = `An event can have at most ${MAX_PHOTOS} photos.`; break }
      if (!PHOTO_TYPES.includes(file.type)) { problem = `“${file.name}” isn’t a JPG or PNG image.`; continue }
      if (file.size > PHOTO_MAX_MB * 1024 * 1024) { problem = `“${file.name}” is larger than ${PHOTO_MAX_MB} MB.`; continue }
      const preview = URL.createObjectURL(file)
      previews.current.add(preview)
      next.push({ key: preview, file, preview })
    }
    setPhotoError(problem)
    if (next.length) setPhotos((p) => [...p, ...next])
  }
  const removePhoto = (p) => {
    if (p.id) setRemoved((r) => [...r, p.id])
    if (p.preview) { URL.revokeObjectURL(p.preview); previews.current.delete(p.preview) }
    setPhotos((list) => list.filter((x) => x.key !== p.key))
    setPhotoError('')
  }

  // Bring the server's photos in line with the form: delete the removed, upload the new.
  // Each success is recorded at once, so a retry never uploads the same photo twice.
  const syncPhotos = async (target) => {
    let list = photos
    let gone = removed
    try {
      for (const id of removed) {
        try { await deleteEventPhoto(appRef, target, id) } catch (err) { if (err.status !== 404) throw err }
        gone = gone.filter((x) => x !== id)
      }
      for (const p of photos) {
        if (!p.file) continue
        const res = await uploadEventPhoto(appRef, target, p.file)
        URL.revokeObjectURL(p.preview); previews.current.delete(p.preview)
        list = list.map((x) => (x.key === p.key ? { key: res.id, id: res.id, url: mediaUrl(res.url) } : x))
      }
    } finally {
      setPhotos(list); setRemoved(gone)
    }
  }

  const save = async (thenSubmit) => {
    if (inFlight.current) return
    const found = validate(form)
    setErrors(found)
    if (Object.keys(found).length) {
      requestAnimationFrame(() => document.querySelector('[aria-invalid="true"]')?.focus())
      return
    }
    inFlight.current = true
    setBusy(thenSubmit ? 'submit' : 'save'); setServerError(null)
    let step = 'details'
    try {
      const res = saved.current ? await updateEvent(appRef, saved.current, form) : await createEvent(appRef, form)
      saved.current = res.id
      step = 'photos'
      await syncPhotos(res.id)
      step = 'submit'
      if (thenSubmit) await eventAction(appRef, res.id, 'submit')
      navigate(`/organizer/events/${res.id}`, { replace: true, state: thenSubmit ? { justSubmitted: true } : null })
    } catch (err) {
      if (step === 'details' && err.status === 422) setErrors(fromServer(err.fields))
      setServerError({ step, err })
      setBusy('')
      inFlight.current = false
      requestAnimationFrame(() => document.getElementById('server-error')?.focus())
    }
  }

  const prices = form.tickets.map((t) => t.price.trim()).filter(isPrice).map(Number)
  const capacity = form.tickets.map((t) => t.quantity.trim()).filter(isQuantity).reduce((sum, q) => sum + Number(q), 0)
  const when = form.date && form.time ? fmtWhen(new Date(`${form.date}T${form.time}`).toISOString()) : 'Date and time'
  const cover = photos[0]?.preview ?? photos[0]?.url
  const written = len(form.description)
  const back = saved.current ? `/organizer/events/${saved.current}` : '/organizer/dashboard'

  const failure = serverError && {
    details: { title: 'We couldn’t save your event', message: serverError.err.status === 422 ? 'Some fields need attention. They are marked above.' : serverError.err.message },
    photos: { title: 'Your event is saved, but a photo didn’t upload', message: `${serverError.err.message}. Fix or remove that photo, then save again.` },
    submit: { title: 'Your event is saved, but it wasn’t submitted', message: `${serverError.err.message}. Press submit again.` },
  }[serverError.step]

  return (
    <>
      <Link to={back} className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}><Icon n="arrowleft" className="h-4 w-4" />Back</Link>
      <h1 className="mt-4 font-heading text-3xl font-bold sm:text-4xl">{slug ? 'Edit your event' : 'Create an event'}</h1>
      <p className={`mt-2 max-w-xl ${muted}`}>You decide what customers see. The BillEvents team reviews every event before it goes live.</p>

      <form noValidate onSubmit={(e) => { e.preventDefault(); save(false) }} className="mt-8 grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className={`${card} grid gap-8 p-6 sm:p-10`}>
          <Section icon="star" title="The basics">
            <Field id="title" label="Event name" value={form.title} onChange={set('title')} error={errors.title} maxLength={120} placeholder="Addis Jazz Night" />
            <div className="grid gap-5 sm:grid-cols-2">
              <SelectField id="category" label="Category" value={form.category} onChange={set('category')} error={errors.category} options={CATEGORIES.map((c) => c.name)} />
              <SelectField id="minAge" label="Who can attend" value={form.minAge} onChange={set('minAge')} error={errors.minAge} options={AGES.map((a) => a.label)} />
            </div>
          </Section>

          <Section icon="file" title="Tell people about it" text="This is your sales page. People buy a ticket because of what they read and see here.">
            <div className="rounded-2xl bg-mist p-4 text-sm dark:bg-navy">
              <p className="font-bold">A description that sells answers these:</p>
              <ul className="mt-2 grid gap-1.5 sm:grid-cols-2">
                {GOOD_DESCRIPTION.map((line) => (
                  <li key={line} className={`flex items-start gap-2 ${muted}`}><Icon n="check" className="mt-0.5 h-4 w-4 shrink-0 text-teal dark:text-aqua" />{line}</li>
                ))}
              </ul>
            </div>
            <TextareaField id="description" label="About the event" value={form.description} onChange={set('description')} error={errors.description} max={5000} rows={9}
              hint={written < MIN_DESCRIPTION ? `${MIN_DESCRIPTION - written} more characters to reach the minimum.` : 'Use short paragraphs. Your line breaks are kept.'}
              placeholder={'Doors open at 6 pm. The first band plays at 7.\n\nYour ticket includes…'} />
            <Field id="videoLink" label="Video link" icon="globe" optional value={form.videoLink} onChange={set('videoLink')} error={errors.videoLink} maxLength={300}
              placeholder="https://www.youtube.com/watch?v=…" hint="A YouTube or Vimeo link. Buyers can play it on your event page." />
          </Section>

          <Section icon="camera" title="Photos" text={`Up to ${MAX_PHOTOS} photos. The first one is the cover, shown on cards and at the top of your event page.`}>
            <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3">
              {photos.map((p, i) => (
                <li key={p.key} className="relative aspect-video overflow-hidden rounded-2xl bg-mist dark:bg-navy">
                  <img src={p.preview ?? p.url} alt={`Photo ${i + 1}`} className="h-full w-full object-cover" />
                  {i === 0 && <span className="absolute left-2 top-2 rounded-full bg-white px-2.5 py-0.5 text-xs font-bold text-navy shadow-sm">Cover</span>}
                  <button type="button" onClick={() => removePhoto(p)} aria-label={`Remove photo ${i + 1}`} className="absolute right-2 top-2 grid h-8 w-8 place-items-center rounded-full bg-navy/80 text-white transition hover:bg-navy">
                    <Icon n="x" className="h-4 w-4" />
                  </button>
                </li>
              ))}
              {photos.length < MAX_PHOTOS && (
                <li>
                  <button type="button" onClick={() => fileInput.current?.click()} className="grid aspect-video w-full place-items-center rounded-2xl border-2 border-dashed border-navy/25 text-sm font-bold transition hover:border-navy hover:bg-navy/5 dark:border-white/25 dark:hover:border-white dark:hover:bg-white/10">
                    <span className="grid justify-items-center gap-1.5"><Icon n="upload" className="h-5 w-5" />{photos.length ? 'Add more' : 'Add photos'}</span>
                  </button>
                </li>
              )}
            </ul>
            <input ref={fileInput} type="file" accept={PHOTO_TYPES.join(',')} multiple className="sr-only" tabIndex={-1} aria-hidden="true"
              onChange={(e) => { addPhotos(e.target.files); e.target.value = '' }} />
            {photoError && <p role="alert" className="text-sm font-medium text-red-600 dark:text-red-400">{photoError}</p>}
            <p className={`text-xs ${muted}`}>JPG or PNG, up to {PHOTO_MAX_MB} MB each, at least 600 × 300 pixels. Wide photos look best. Photos are uploaded when you save.</p>
          </Section>

          <Section icon="calendar" title="When and where">
            <div className="grid gap-5 sm:grid-cols-2">
              <Field id="date" label="Start date" type="date" value={form.date} onChange={set('date')} error={errors.date} />
              <Field id="time" label="Start time" type="time" value={form.time} onChange={set('time')} error={errors.time} />
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <Field id="endDate" label="End date" type="date" optional value={form.endDate} onChange={set('endDate')} error={errors.endDate} />
              <Field id="endTime" label="End time" type="time" optional value={form.endTime} onChange={set('endTime')} error={errors.endTime} />
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <Field id="venue" label="Venue" icon="pin" value={form.venue} onChange={set('venue')} error={errors.venue} maxLength={120} placeholder="Fendika Cultural Center" />
              <Field id="city" label="City" value={form.city} onChange={set('city')} error={errors.city} maxLength={100} list="city-list" placeholder="Addis Ababa" />
            </div>
            <datalist id="city-list">{CITIES.filter((c) => c !== 'Other').map((c) => <option key={c} value={c} />)}</datalist>
          </Section>

          <Section icon="ticket" title="Tickets" text="Add each kind of ticket you will sell, its price and how many exist. Use 0 for a free ticket. The BillEvents service fee is added on top at checkout.">
            {errors.tickets && <p role="alert" className="text-sm font-medium text-red-600 dark:text-red-400">{errors.tickets}</p>}
            {form.tickets.map((t, i) => (
              <div key={i} className="rounded-2xl bg-mist p-4 dark:bg-navy">
                <div className="mb-3 flex items-center justify-between">
                  <p className="text-sm font-bold">Ticket type {i + 1}</p>
                  {form.tickets.length > 1 && (
                    <button type="button" onClick={() => removeTicket(i)} className="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-bold text-red-700 transition hover:bg-red-100 dark:text-red-300 dark:hover:bg-red-500/20">
                      <Icon n="trash" className="h-3.5 w-3.5" />Remove
                    </button>
                  )}
                </div>
                <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_9.5rem_8rem]">
                  <Field id={`t${i}-name`} label="Name" value={t.name} onChange={setTicket(i, 'name')} error={errors[`tickets.${i}.name`]} maxLength={60} placeholder="Regular" />
                  <Field id={`t${i}-price`} label="Price" prefix="ETB" inputMode="decimal" value={t.price} onChange={setTicket(i, 'price')} error={errors[`tickets.${i}.price`]} placeholder="350" />
                  <Field id={`t${i}-quantity`} label="Quantity" inputMode="numeric" value={t.quantity} onChange={setTicket(i, 'quantity')} error={errors[`tickets.${i}.quantity`]} placeholder="200" />
                </div>
                <div className="mt-4">
                  <Field id={`t${i}-note`} label="Short note" optional value={t.note} onChange={setTicket(i, 'note')} error={errors[`tickets.${i}.note`]} maxLength={120} placeholder="General admission" />
                </div>
              </div>
            ))}
            <div className="flex flex-wrap items-center justify-between gap-3">
              {form.tickets.length < MAX_TICKETS
                ? <button type="button" onClick={addTicket} className={ghost}><Icon n="plus" className="h-4 w-4" />Add another ticket type</button>
                : <span />}
              <p className={`flex items-center gap-2 text-sm ${muted}`}>
                <Icon n="eyeoff" className="h-4 w-4" />
                <span>Total for sale: <b className="text-navy dark:text-white">{capacity.toLocaleString('en-US')}</b>. Buyers never see quantities.</span>
              </p>
            </div>
          </Section>

          {failure && (
            <div id="server-error" tabIndex={-1} className="outline-none">
              <ErrorBox title={failure.title} error={{ message: failure.message }} />
            </div>
          )}

          <div className="flex flex-wrap items-center justify-end gap-3 border-t border-navy/10 pt-6 dark:border-white/10">
            <button type="submit" disabled={!!busy} className={ghost}>{busy === 'save' ? 'Saving…' : 'Save as draft'}</button>
            <button type="button" onClick={() => save(true)} disabled={!!busy} className={primary}>
              {busy === 'submit' ? 'Submitting…' : 'Save and submit for review'}{!busy && <Icon n="arrow" className="h-4 w-4" />}
            </button>
          </div>
        </div>

        <aside aria-label="Preview" className="lg:sticky lg:top-24">
          <p className={`mb-3 text-sm font-bold ${muted}`}>How customers will see it</p>
          <div className={`${card} overflow-hidden`}>
            <EventBanner category={categoryByName(form.category)?.id} image={cover} className="h-40" />
            <div className="p-5">
              <p className={`font-heading text-lg font-bold leading-snug ${form.title.trim() ? '' : muted}`}>{form.title.trim() || 'Your event name'}</p>
              <p className={`mt-3 flex items-center gap-2 text-sm ${muted}`}><Icon n="calendar" className="h-4 w-4 shrink-0" />{when}</p>
              <p className={`mt-1.5 flex items-center gap-2 text-sm ${muted}`}><Icon n="pin" className="h-4 w-4 shrink-0" />{[form.venue.trim(), form.city.trim()].filter(Boolean).join(', ') || 'Venue, city'}</p>
              {form.minAge !== 'All ages' && <p className={`mt-1.5 flex items-center gap-2 text-sm ${muted}`}><Icon n="user" className="h-4 w-4 shrink-0" />{form.minAge}</p>}
              <p className="mt-4 border-t border-navy/10 pt-4 font-heading font-bold dark:border-white/10">
                {prices.length === 0 ? <span className={muted}>Ticket price</span> : Math.min(...prices) === 0 ? 'Free' : `From ETB ${Math.min(...prices).toLocaleString('en-US')}`}
              </p>
            </div>
          </div>
          <ul className={`mt-4 grid gap-2 text-sm ${muted}`}>
            {[[photos.length > 0, 'A cover photo'], [written >= MIN_DESCRIPTION, 'A description'], [prices.length > 0 && capacity > 0, 'Tickets with a price and quantity'], [!!(form.date && form.time && form.venue.trim()), 'Date, time and venue']].map(([ok, name]) => (
              <li key={name} className="flex items-center gap-2">
                <span className={`grid h-5 w-5 place-items-center rounded-full ${ok ? 'bg-navy text-white dark:bg-white dark:text-navy' : 'border border-navy/25 dark:border-white/25'}`}>{ok && <Icon n="check" className="h-3 w-3" />}</span>
                {name}{!ok && name === 'A cover photo' && <span className="text-xs">(recommended)</span>}
              </li>
            ))}
          </ul>
        </aside>
      </form>
    </>
  )
}

// Editing: load the event first, and refuse if it can no longer be edited.
function EditEvent({ appRef, slug }) {
  const { data, error, reload } = useAsync((o) => getMyEvent(appRef, slug, o), [appRef, slug])
  if (error) return <ErrorBox title="We couldn’t load this event" error={error} onRetry={reload} />
  if (!data) return <p role="status" className={`py-16 text-center ${muted}`}>Loading…</p>
  if (data.status !== 'draft' && data.status !== 'changes_required') return <Navigate to={`/organizer/events/${slug}`} replace />
  return <EventForm appRef={appRef} slug={slug} initial={toEventForm(data)} initialPhotos={toPhotos(data)} />
}

export default function EventFormPage(props) {
  const { slug } = useParams()
  return (
    <OrganizerPage {...props}>
      {(ref) => (slug ? <EditEvent appRef={ref} slug={slug} /> : <EventForm appRef={ref} initial={EMPTY_EVENT} />)}
    </OrganizerPage>
  )
}