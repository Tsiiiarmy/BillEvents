import { useRef, useState } from 'react'
import { Icon } from '../common/Icon'
import { btnPrimary, input, muted } from '../ui/styles'
import { decideApplication } from '../../api/staff'

const OPTIONS = [
  { id: 'approved', label: 'Approve', icon: 'check', hint: 'The organizer may start creating events.' },
  { id: 'changes_required', label: 'Request changes', icon: 'file', hint: 'They fix what you list and send it again.' },
  { id: 'rejected', label: 'Reject', icon: 'x', hint: 'The application is closed.' },
]
const MAX = 1000

export function DecisionPanel({ appRef, onDone }) {
  const [decision, setDecision] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState(null)
  const [sending, setSending] = useState(false)
  const inFlight = useRef(false) // blocks a fast double-click, like the organizer's Submit

  const chosen = OPTIONS.find((o) => o.id === decision)
  const needsNote = !!chosen && decision !== 'approved'
  const ready = !!chosen && (!needsNote || note.trim() !== '') && note.length <= MAX

  const submit = async (e) => {
    e.preventDefault()
    if (!ready || inFlight.current) return
    inFlight.current = true
    setSending(true); setError(null)
    try {
      await decideApplication(appRef, decision, note.trim())
      onDone({}) // the page reloads and this panel is replaced by the result
    } catch (err) {
      if (err.status === 409) return onDone({ conflict: true }) // someone else decided first
      setError(err)
      setSending(false)
      inFlight.current = false
    }
  }

  return (
      <form onSubmit={submit} className="rounded-xl border border-t-4 border-navy/10 border-t-navy bg-white p-5 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:border-t-white dark:bg-navy-2 dark:shadow-none">
      <fieldset>
          <legend className="text-sm font-bold">Your decision</legend>
        <div className="mt-3 grid gap-2">
          {OPTIONS.map((o) => (
            <label key={o.id} className={`flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition ${decision === o.id ? 'border-navy bg-navy/5 dark:border-white dark:bg-white/10' : 'border-navy/15 hover:border-navy/40 dark:border-white/15 dark:hover:border-white/40'}`}>
              <input type="radio" name="decision" value={o.id} checked={decision === o.id} onChange={() => setDecision(o.id)} className="mt-1 accent-navy dark:accent-white" />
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
          <label htmlFor="note" className="block text-sm font-bold">{needsNote ? 'Message to the organizer' : 'Note for the record (optional)'}</label>
          <textarea id="note" rows={4} value={note} onChange={(e) => setNote(e.target.value)} aria-describedby="note-help" className={`${input} mt-1.5 resize-y`} />
          <p id="note-help" className={`mt-1 flex justify-between gap-3 text-xs ${note.length > MAX ? 'font-bold text-red-700 dark:text-red-300' : muted}`}>
            <span>{needsNote ? 'The organizer reads this word for word. Say exactly what to fix.' : 'Saved in the audit log. The organizer does not see it.'}</span>
            <span className="tabular-nums">{note.length}/{MAX}</span>
          </p>
        </div>
      )}

      {error && (
        <div role="alert" className="mt-4 rounded-xl bg-red-50 p-3 text-sm text-red-900 dark:bg-red-500/10 dark:text-red-200">
          <p className="font-bold">The decision was not saved</p>
          {Object.keys(error.fields).length
            ? <ul className="mt-1 list-disc pl-5">{Object.entries(error.fields).map(([f, m]) => <li key={f}>{f}: {m}</li>)}</ul>
            : <p className="mt-0.5">{error.message}</p>}
        </div>
      )}

      <button type="submit" disabled={!ready || sending} className={`${btnPrimary} mt-5 w-full py-3`}>
        {sending ? 'Saving…' : chosen ? `Confirm: ${chosen.label.toLowerCase()}` : 'Choose a decision'}
      </button>
    </form>
  )
}