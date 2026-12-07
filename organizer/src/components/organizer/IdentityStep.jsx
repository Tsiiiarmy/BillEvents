import { useState } from 'react'
import { Icon } from '../common/Icon'
import { Btn } from '../common/Btn'
import { Field } from '../common/FormField'
import { verifyWithFayda, isFaydaNumber } from '../../utils/fayda'

export function validateIdentity(d) {
  const x = {}
  if (!d.fayda?.verified) x.fayda = 'Verify your National ID with Fayda to continue.'
  if (!/^\S+@\S+\.\S+$/.test(d.email.trim())) x.email = 'Enter a valid email address.'
  return x
}

export function IdentityStep({ data, set, errors }) {
  const [number, setNumber] = useState('')
  const [checking, setChecking] = useState(false)
  const [problem, setProblem] = useState('')
  const person = data.fayda

  const verify = async () => {
    if (!isFaydaNumber(number)) {
      setProblem('Enter the 12-digit FIN or the 16-digit FAN from your Fayda ID.')
      return
    }
    setProblem('')
    setChecking(true)
    try {
      set('fayda')(await verifyWithFayda(number))
      setNumber('')
    } catch {
      setProblem('We couldn’t verify this number. Check it and try again.')
    } finally {
      setChecking(false)
    }
  }

  return (
    <div className="grid gap-8">
      <p className="flex gap-3 rounded-2xl border border-dashed border-navy/25 p-4 text-sm text-mortar dark:border-white/25 dark:text-white/70">
        <Icon n="info" className="mt-0.5 h-5 w-5 shrink-0" />
        <span>
          <b>Demo:</b> Fayda isn’t connected yet. Any 12- or 16-digit number works; one ending in 0000 shows the failure message.
        </span>
      </p>

      {person?.verified ? (
        <div className="rounded-2xl border border-teal/30 bg-mist p-5 dark:border-aqua/30 dark:bg-navy">
          <p className="inline-flex items-center gap-2 text-sm font-bold text-teal dark:text-aqua">
            <Icon n="shield" className="h-5 w-5" /> Verified with Fayda
          </p>
          <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
            {[
              ['Full name', person.fullName],
              ['Phone', person.phone],
              ['Date of birth', person.dateOfBirth],
              ['Gender', person.gender],
              ['Region', person.region],
              ['National ID', `•••• ${person.last4}`],
            ].map(([k, v]) => (
              <div key={k}>
                <dt className="text-xs text-mortar dark:text-white/60">{k}</dt>
                <dd className="font-semibold">{v}</dd>
              </div>
            ))}
          </dl>
          <button type="button" onClick={() => set('fayda')(null)}
            className="mt-4 text-sm font-bold underline underline-offset-4 hover:no-underline">
            Use a different ID
          </button>
        </div>
      ) : (
        <div className="grid gap-3">
          <Field
            id="faydaNumber"
            label="Fayda number (FIN or FAN)"
            icon="shield"
            inputMode="numeric"
            autoComplete="off"
            hint="Your details come from Fayda, so you don’t have to type them or upload your ID."
            value={number}
            onChange={(v) => { setNumber(v); setProblem('') }}
            onKeyDown={(e) => e.key === 'Enter' && verify()}
            error={problem || errors.fayda}
          />
          <Btn type="button" variant="dark" onClick={verify} disabled={checking}
            className="w-fit disabled:pointer-events-none disabled:opacity-70 dark:bg-white dark:text-navy">
            {checking ? 'Checking with Fayda…' : 'Verify with Fayda'}
          </Btn>
          <p aria-live="polite" className="sr-only">{checking ? 'Checking your ID with Fayda' : ''}</p>
        </div>
      )}

      <Field id="email" type="email" label="Email address" icon="mail" autoComplete="email"
        hint="We’ll send updates about your application here."
        value={data.email} onChange={set('email')} error={errors.email} />
    </div>
  )
}