import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom'
import { Icon } from '../../components/common/Icon'
import { Field, SelectField, TextareaField } from '../../components/common/FormField'
import { ErrorBox, EventBanner, OrganizerPage, card, ghost, muted, primary } from '../../components/events/EventParts'
import useAsync from '../../hooks/useAsync'
import { createEvent, eventAction, getMyEvent, toEventForm, updateEvent } from '../../api/events'
import { CATEGORIES, EMPTY_EVENT, EMPTY_TICKET, MAX_TICKETS, categoryByName } from '../../data/eventForm'
import { CITIES } from '../../data/organizer'
import { fmtWhen } from '../../utils/eventFormat'

const len = (s) => [...s.trim()].length
const isPrice = (v) => v !== '' && /^\d+(\.\d{1,2})?$/.test(v) && Number(v) <= 10_000_000

// The same rules the server checks. Here for a friendly message; there for safety.
function validate(f) {
  const e = {}
  if (len(f.title) < 3 || len(f.title) > 120) e.title = 'Give your event a name, 3 to 120 characters.'
  if (!categoryByName(f.category)) e.category = 'Choose a category.'
  if (len(f.venue) < 2) e.venue = 'Where does it take place?'
  if (len(f.city) < 2) e.city = 'Which city?'
  if (!f.date) e.date = 'Choose a date.'
  if (!f.time) e.time = 'Choose a start time.'
  if (f.date && f.time && new Date(`${f.date}T${f.time}`).getTime() < Date.now() + 3600_000) e.date = 'The event must start at least one hour from now.'
  const names = new Set()
  f.tickets.forEach((t, i) => {
    const name = t.name.trim().toLowerCase()
    if (!name) e[`tickets.${i}.name`] = 'Name this ticket type.'
    else if (names.has(name)) e[`tickets.${i}.name`] = 'Two ticket types have the same name.'
    names.add(name)
    if (!isPrice(t.price.trim())) e[`tickets.${i}.price`] = 'Enter a price, or 0 for free.'
  })
  return e
}

// The server names fields its own way: translate them to this form's names.
const fromServer = (fields) =>
  Object.fromEntries(Object.entries(fields).map(([k, v]) => [k === 'startsAt' ? 'date' : k.replace('.priceSantim', '.price'), v]))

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

function EventForm({ appRef, slug, initial }) {
  const navigate = useNavigate()
  const [form, setForm] = useState(initial)
  const [errors, setErrors] = useState({})
  const [serverError, setServerError] = useState(null)
  const [busy, setBusy] = useState('') // '' | 'save' | 'submit'
  const inFlight = useRef(false)
  const saved = useRef(slug ?? null) // once created, later saves UPDATE it: never two drafts

  useEffect(() => { document.title = `${slug ? 'Edit event' : 'Create event'} — BillEvents` }, [slug])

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
    try {
      const res = saved.current ? await updateEvent(appRef, saved.current, form) : await createEvent(appRef, form)
      saved.current = res.id
      if (thenSubmit) await eventAction(appRef, res.id, 'submit')
      navigate(`/organizer/events/${res.id}`, { replace: true })
    } catch (err) {
      if (err.status === 422) setErrors(fromServer(err.fields))
      setServerError(err)
      setBusy('')
      inFlight.current = false
      requestAnimationFrame(() => document.getElementById('server-error')?.focus())
    }
  }

  const prices = form.tickets.map((t) => t.price.trim()).filter(isPrice).map(Number)
  const when = form.date && form.time ? fmtWhen(new Date(`${form.date}T${form.time}`).toISOString()) : 'Date and time'
  const back = saved.current ? `/organizer/events/${saved.current}` : '/organizer/dashboard'

  return (
    <>
      <Link to={back} className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}><Icon n="arrowleft" className="h-4 w-4" />Back</Link>
      <h1 className="mt-4 font-heading text-3xl font-bold sm:text-4xl">{slug ? 'Edit your event' : 'Create an event'}</h1>
      <p className={`mt-2 max-w-xl ${muted}`}>Fill in what customers need to know. The BillEvents team reviews every event before it goes live.</p>

      <form noValidate onSubmit={(e) => { e.preventDefault(); save(false) }} className="mt-8 grid items-start gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className={`${card} grid gap-8 p-6 sm:p-10`}>
          <Section icon="star" title="The basics">
            <Field id="title" label="Event name" value={form.title} onChange={set('title')} error={errors.title} maxLength={120} placeholder="Addis Jazz Night" />
            <SelectField id="category" label="Category" value={form.category} onChange={set('category')} error={errors.category} options={CATEGORIES.map((c) => c.name)} />
            <TextareaField id="description" label="About the event" optional value={form.description} onChange={set('description')} error={errors.description} max={2000} rows={6} hint="What will happen, who it is for, what to bring." />
          </Section>

          <Section icon="calendar" title="When and where">
            <div className="grid gap-5 sm:grid-cols-2">
              <Field id="date" label="Date" type="date" value={form.date} onChange={set('date')} error={errors.date} />
              <Field id="time" label="Start time" type="time" value={form.time} onChange={set('time')} error={errors.time} />
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <Field id="venue" label="Venue" icon="pin" value={form.venue} onChange={set('venue')} error={errors.venue} maxLength={120} placeholder="Fendika Cultural Center" />
              <Field id="city" label="City" value={form.city} onChange={set('city')} error={errors.city} maxLength={100} list="city-list" placeholder="Addis Ababa" />
            </div>
            <datalist id="city-list">{CITIES.filter((c) => c !== 'Other').map((c) => <option key={c} value={c} />)}</datalist>
          </Section>

          <Section icon="ticket" title="Tickets" text="Add each kind of ticket you will sell. Use 0 for a free ticket. The BillEvents service fee is added on top at checkout.">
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
                <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_10rem]">
                  <Field id={`t${i}-name`} label="Name" value={t.name} onChange={setTicket(i, 'name')} error={errors[`tickets.${i}.name`]} maxLength={60} placeholder="Regular" />
                  <Field id={`t${i}-price`} label="Price" prefix="ETB" inputMode="decimal" value={t.price} onChange={setTicket(i, 'price')} error={errors[`tickets.${i}.price`]} placeholder="350" />
                </div>
                <div className="mt-4">
                  <Field id={`t${i}-note`} label="Short note" optional value={t.note} onChange={setTicket(i, 'note')} error={errors[`tickets.${i}.note`]} maxLength={120} placeholder="General admission" />
                </div>
              </div>
            ))}
            {form.tickets.length < MAX_TICKETS && (
              <button type="button" onClick={addTicket} className={`${ghost} justify-self-start`}><Icon n="plus" className="h-4 w-4" />Add another ticket type</button>
            )}
          </Section>

          {serverError && (
            <div id="server-error" tabIndex={-1} className="outline-none">
              <ErrorBox title="We couldn’t save your event" error={serverError.status === 422 ? { message: 'Some fields need attention. They are marked above.' } : serverError} />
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
            <EventBanner category={categoryByName(form.category)?.id} className="h-36" />
            <div className="p-5">
              <p className={`font-heading text-lg font-bold leading-snug ${form.title.trim() ? '' : muted}`}>{form.title.trim() || 'Your event name'}</p>
              <p className={`mt-3 flex items-center gap-2 text-sm ${muted}`}><Icon n="calendar" className="h-4 w-4 shrink-0" />{when}</p>
              <p className={`mt-1.5 flex items-center gap-2 text-sm ${muted}`}><Icon n="pin" className="h-4 w-4 shrink-0" />{[form.venue.trim(), form.city.trim()].filter(Boolean).join(', ') || 'Venue, city'}</p>
              <p className="mt-4 border-t border-navy/10 pt-4 font-heading font-bold dark:border-white/10">
                {prices.length === 0 ? <span className={muted}>Ticket price</span> : Math.min(...prices) === 0 ? 'Free' : `From ETB ${Math.min(...prices).toLocaleString('en-US')}`}
              </p>
            </div>
          </div>
          <p className={`mt-4 flex items-start gap-2 text-xs ${muted}`}><Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />Photos, a map pin and ticket quantities are coming in a later version.</p>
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
  return <EventForm appRef={appRef} slug={slug} initial={toEventForm(data)} />
}

export default function EventFormPage(props) {
  const { slug } = useParams()
  return (
    <OrganizerPage {...props}>
      {(ref) => (slug ? <EditEvent appRef={ref} slug={slug} /> : <EventForm appRef={ref} initial={EMPTY_EVENT} />)}
    </OrganizerPage>
  )
}