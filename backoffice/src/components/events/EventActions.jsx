import { useRef, useState } from 'react'
import { Icon } from '../common/Icon'
import { btnPrimary, card, input, muted } from '../ui/styles'
import { actOnEvent } from '../../api/staff'
import { EVENT_STATUS } from '../../data/labels'

// Mirrors the server's state machine. The server is the judge; this only decides what to offer.
const ACTIONS = [
  { id: 'approve', label: 'Approve', icon: 'check', hint: 'The event is cleared to be published.', from: ['pending_review'] },
  { id: 'request_changes', label: 'Request changes', icon: 'file', hint: 'The organizer fixes what you list and submits again.', from: ['pending_review'], needsNote: true },
  { id: 'reject', label: 'Reject', icon: 'x', hint: 'The event is closed.', from: ['pending_review'], needsNote: true },
  { id: 'publish', label: 'Publish', icon: 'globe', hint: 'Customers can see it on the website.', from: ['approved'] },
  { id: 'feature', label: 'Feature on the home page', icon: 'star', hint: 'Shown in the featured row.', from: ['published'], when: (e) => !e.featured },
  { id: 'unfeature', label: 'Remove from featured', icon: 'star', hint: 'Stays published, leaves the featured row.', from: ['published'], when: (e) => e.featured },
  { id: 'unpublish', label: 'Unpublish', icon: 'eyeoff', hint: 'Hidden from customers within 30 seconds.', from: ['published', 'sold_out'], needsNote: true },
]
const MAX = 1000

export function EventActions({ event, onDone }) {
  const options = ACTIONS.filter((a) => a.from.includes(event.status) && (a.when?.(event) ?? true))
  const [action, setAction] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState(null)
  const [sending, setSending] = useState(false)
  const inFlight = useRef(false)

  const chosen = options.find((o) => o.id === action)
  const ready = !!chosen && (!chosen.needsNote || note.trim() !== '') && note.length <= MAX

  if (options.length === 0) {
    return (
      <section className={`${card} p-5`}>
        <h2 className="text-sm font-bold">Actions</h2>
        <p className={`mt-2 text-sm ${muted}`}>Staff have nothing to decide while an event is “{EVENT_STATUS[event.status]?.label ?? event.status}”.</p>
      </section>
    )
  }

  const submit = async (e) => {
    e.preventDefault()
    if (!ready || inFlight.current) return
    inFlight.current = true
    setSending(true); setError(null)
    try {
      await actOnEvent(event.id, action, note.trim())
      setAction(''); setNote('')
      onDone({})
    } catch (err) {
      if (err.status === 409) { setAction(''); onDone({ conflict: true }) }
      else setError(err)
    }
    setSending(false)
    inFlight.current = false
  }

  return (
    <form onSubmit={submit} className="rounded-xl border border-t-4 border-navy/10 border-t-navy bg-white p-5 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:border-t-white dark:bg-navy-2 dark:shadow-none">
      <fieldset>
        <legend className="text-sm font-bold">Actions</legend>
        <div className="mt-3 grid gap-2">
          {options.map((o) => (
            <label key={o.id} className={`flex cursor-pointer items-start gap-3 rounded-[10px] border p-3 transition ${action === o.id ? 'border-navy bg-navy/5 dark:border-white dark:bg-white/10' : 'border-navy/15 hover:border-navy/40 dark:border-white/15 dark:hover:border-white/40'}`}>
              <input type="radio" name="action" value={o.id} checked={action === o.id} onChange={() => setAction(o.id)} className="mt-1 accent-navy dark:accent-white" />
              <span>
                <span className="flex items-center gap-1.5 text-sm font-bold"><Icon n={o.icon} className="h-4 w-4" />{o.label}</span>
                <span className={`mt-0.5 block text-xs ${muted}`}>{o.hint}</span>
              </span>
            </label>
          ))}
        </div>
      </fieldset>

      {chosen && (
        <div className="mt-4">
          <label htmlFor="event-note" className="block text-sm font-bold">{chosen.needsNote ? 'Reason' : 'Note for the record (optional)'}</label>
          <textarea id="event-note" rows={3} value={note} onChange={(e) => setNote(e.target.value)} className={`${input} mt-1.5 resize-y`} />
          <p className={`mt-1 flex justify-between gap-3 text-xs ${note.length > MAX ? 'font-bold text-red-700 dark:text-red-300' : muted}`}>
            <span>{chosen.needsNote ? 'Required. The organizer will read it.' : 'Saved in the event’s history.'}</span>
            <span className="tabular-nums">{note.length}/{MAX}</span>
          </p>
        </div>
      )}

      {error && (
        <div role="alert" className="mt-4 rounded-[10px] bg-red-50 p-3 text-sm text-red-900 dark:bg-red-500/10 dark:text-red-200">
          <p className="font-bold">The action was not saved</p>
          {Object.keys(error.fields).length
            ? <ul className="mt-1 list-disc pl-5">{Object.entries(error.fields).map(([f, m]) => <li key={f}>{f}: {m}</li>)}</ul>
            : <p className="mt-0.5">{error.message}</p>}
        </div>
      )}

      <button type="submit" disabled={!ready || sending} className={`${btnPrimary} mt-5 w-full`}>
        {sending ? 'Saving…' : chosen ? `Confirm: ${chosen.label.toLowerCase()}` : 'Choose an action'}
      </button>
    </form>
  )
}