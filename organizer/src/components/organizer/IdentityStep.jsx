import { useEffect, useState } from 'react'
import { Icon } from '../common/Icon'
import { Btn } from '../common/Btn'
import { Field } from '../common/FormField'
import { FAYDA_START_URL, getMyIdentity } from '../../api/identity'

const MOBILE = /^(\+?251|0)[79]\d{8}$/

export function validateIdentity(d) {
  const x = {}
  if (!d.fayda?.verified) x.fayda = 'Verify your identity with Fayda to continue.'
  else if (!d.fayda.phone && !MOBILE.test((d.phone ?? '').replace(/[\s-]/g, ''))) x.phone = 'Enter an Ethiopian mobile number, like 0911 234 567.'
  if (!/^\S+@\S+\.\S+$/.test(d.email.trim())) x.email = 'Enter a valid email address.'
  return x
}

// How the last trip to Fayda ended, in words. "verified" needs no message: the card says it.
const OUTCOME = {
  cancelled: ['Verification was cancelled', 'Nothing was shared with BillEvents. You can start again whenever you’re ready.'],
  expired: ['That verification timed out', 'Fayda gives you a few minutes to finish. Please start again.'],
  too_many: ['Too many tries', 'Wait a minute, then start again.'],
  signed_out: ['You were signed out', 'Your session ended while you were on Fayda’s page. Please start again.'],
  failed: ['We couldn’t verify your identity', 'Something went wrong between BillEvents and Fayda. Please try again.'],
}

const STEPS = [
  ['Enter your Fayda number', 'You type it on Fayda’s own page.'],
  ['Confirm with a code', 'Fayda sends it to the phone linked to your ID.'],
  ['Come straight back', 'Your verified details appear here.'],
]

const longDate = (iso) => new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' }).format(new Date(iso))
const phoneText = (p) => p.replace(/^(\+251)(\d{3})(\d{3})(\d{3})$/, '$1 $2 $3 $4')

/** Quiet circles behind the navy cards. Decoration only. */
const Rings = () => (
  <span aria-hidden="true" className="pointer-events-none absolute -right-24 -top-24 grid h-80 w-80 place-items-center rounded-full border border-white/10">
    <span className="grid h-56 w-56 place-items-center rounded-full border border-white/10">
      <span className="h-32 w-32 rounded-full border border-white/10 bg-white/5" />
    </span>
  </span>
)

/** A simple drawing of an ID card. */
const CardArt = () => (
  <div aria-hidden="true" className="relative hidden h-32 w-52 rotate-3 rounded-2xl bg-white p-4 text-navy shadow-2xl shadow-black/30 md:block">
    <div className="flex gap-3">
      <span className="relative grid h-16 w-14 shrink-0 place-items-end overflow-hidden rounded-lg bg-mist">
        <span className="absolute left-1/2 top-3 h-5 w-5 -translate-x-1/2 rounded-full bg-teal/50" />
        <span className="h-6 w-full rounded-t-full bg-teal/50" />
      </span>
      <span className="grid flex-1 content-start gap-2 pt-1">
        <span className="h-2 w-10 rounded-full bg-teal/60" />
        <span className="h-2 w-full rounded-full bg-navy/15" />
        <span className="h-2 w-4/5 rounded-full bg-navy/15" />
        <span className="h-2 w-3/5 rounded-full bg-navy/15" />
      </span>
    </div>
    <span className="mt-4 block h-2 w-2/3 rounded-full bg-navy/10" />
    <span className="absolute -bottom-4 -right-4 grid h-12 w-12 place-items-center rounded-full bg-aqua text-navy ring-4 ring-navy">
      <Icon n="shield" className="h-6 w-6" />
    </span>
  </div>
)

const Notice = ({ title, text, children }) => (
  <div role="alert" className="flex items-start gap-3 rounded-2xl border border-orange-300/70 bg-orange-50 p-4 text-sm dark:border-orange-300/30 dark:bg-orange-400/10">
    <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0 text-orange-700 dark:text-orange-300" />
    <div>
      <p className="font-bold">{title}</p>
      <p className="mt-0.5 text-mortar dark:text-white/80">{text}</p>
      {children}
    </div>
  </div>
)

function VerifiedCard({ person, onChange, leaving }) {
  const facts = [
    ['Date of birth', person.dateOfBirth ? longDate(person.dateOfBirth) : 'Not shared'],
    ['Phone', person.phone ? phoneText(person.phone) : 'Not shared'],
    ['Verified on', longDate(person.verifiedAt)],
  ]
  return (
    <div className="animate-up">
      <section aria-label="Your verified identity" className="relative overflow-hidden rounded-3xl bg-navy p-6 text-white shadow-xl shadow-navy/20 sm:p-8 dark:shadow-none dark:ring-1 dark:ring-white/15">
        <Rings />
        <div className="relative">
          <p className="inline-flex items-center gap-2 rounded-full bg-aqua px-3 py-1.5 text-xs font-bold text-navy">
            <Icon n="check" className="h-4 w-4" />Verified with Fayda
          </p>
          <p className="mt-8 text-xs text-white/70">Full name</p>
          <p className="mt-1 break-words font-heading text-2xl font-bold sm:text-3xl">{person.fullName}</p>
          <dl className="mt-7 grid gap-5 border-t border-white/15 pt-5 sm:grid-cols-3">
            {facts.map(([k, v]) => (
              <div key={k}>
                <dt className="text-xs text-white/70">{k}</dt>
                <dd className="mt-1 text-sm font-bold tabular-nums">{v}</dd>
              </div>
            ))}
          </dl>
        </div>
      </section>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-x-6 gap-y-2 text-sm">
        <p className="text-mortar dark:text-white/70">These details come from Fayda and can’t be edited here.</p>
        <button type="button" onClick={onChange} disabled={leaving}
          className="font-bold underline underline-offset-4 hover:no-underline disabled:opacity-60">
          {leaving ? 'Opening Fayda…' : 'Not you? Verify again'}
        </button>
      </div>
    </div>
  )
}

function VerifyPanel({ onStart, leaving, problem }) {
  return (
    <div className="grid gap-6">
      <section className="relative overflow-hidden rounded-3xl bg-navy p-6 text-white shadow-xl shadow-navy/20 sm:p-8 dark:shadow-none dark:ring-1 dark:ring-white/15">
        <Rings />
        <div className="relative flex items-center justify-between gap-8">
          <div className="max-w-sm">
            <h2 className="font-heading text-xl font-bold sm:text-2xl">Confirm who you are with Fayda</h2>
            <p className="mt-2 text-sm leading-relaxed text-white/80">
              You’ll go to Fayda’s secure page and come right back. Your answers here are saved.
            </p>
            <Btn type="button" onClick={onStart} disabled={leaving} aria-describedby={problem ? 'fayda-problem' : undefined}
              className="mt-6 bg-aqua px-6 py-3 text-navy disabled:pointer-events-none disabled:opacity-70">
              {leaving ? 'Opening Fayda…' : 'Continue to Fayda'}
              {!leaving && <Icon n="arrow" className="h-4 w-4 transition group-hover:translate-x-1" />}
            </Btn>
          </div>
          <div className="shrink-0 pr-4"><CardArt /></div>
        </div>
      </section>

      {problem && (
        <p id="fayda-problem" role="alert" className="flex items-center gap-2 text-sm font-medium text-red-700 dark:text-red-300">
          <Icon n="alert" className="h-4 w-4 shrink-0" />{problem}
        </p>
      )}

      <ol className="grid gap-3 sm:grid-cols-3">
        {STEPS.map(([title, text], i) => (
          <li key={title} className="rounded-2xl bg-mist p-4 dark:bg-navy">
            <span aria-hidden="true" className="grid h-7 w-7 place-items-center rounded-full bg-navy text-xs font-bold text-white dark:bg-white dark:text-navy">{i + 1}</span>
            <p className="mt-3 text-sm font-bold">{title}</p>
            <p className="mt-1 text-xs leading-relaxed text-mortar dark:text-white/70">{text}</p>
          </li>
        ))}
      </ol>

      <p className="flex items-start gap-2.5 text-sm text-mortar dark:text-white/70">
        <Icon n="shield" className="mt-0.5 h-4 w-4 shrink-0 text-teal dark:text-aqua" />
        <span>We save your name, date of birth, phone number and a private Fayda reference. BillEvents never sees your Fayda number or your code.</span>
      </p>
    </div>
  )
}

export function IdentityStep({ data, set, errors, identity }) {
  const { person, loading, error, outcome, reload } = identity
  const [leaving, setLeaving] = useState(false)
  const [problem, setProblem] = useState('')

  // The browser's Back button can bring this page back exactly as it was left.
  useEffect(() => {
    const back = (e) => { if (e.persisted) setLeaving(false) }
    window.addEventListener('pageshow', back)
    return () => window.removeEventListener('pageshow', back)
  }, [])

  const start = async () => {
    setProblem('')
    setLeaving(true)
    try {
      await getMyIdentity() // still signed in, and is the server awake? Better to learn that here
      window.location.assign(FAYDA_START_URL)
    } catch (err) {
      setLeaving(false)
      setProblem(err.message)
    }
  }

  const message = OUTCOME[outcome]

  return (
    <div className="grid gap-8">
      {loading ? (
        <div role="status" className="h-64 animate-pulse rounded-3xl bg-navy/10 dark:bg-white/10">
          <span className="sr-only">Checking your identity</span>
        </div>
      ) : error ? (
        <Notice
          title={error.status === 404 ? 'Fayda verification isn’t available right now' : 'We couldn’t check your identity'}
          text={error.status === 404 ? 'Please try again later. Your answers are saved.' : error.message}
        >
          <button type="button" onClick={reload} className="mt-2 inline-flex items-center gap-2 font-bold underline underline-offset-4 hover:no-underline">
            <Icon n="refresh" className="h-4 w-4" />Try again
          </button>
        </Notice>
      ) : (
        <div className="grid gap-5">
          {message && <Notice title={message[0]} text={message[1]} />}
          {person
            ? <VerifiedCard person={person} onChange={start} leaving={leaving} />
            : <VerifyPanel onStart={start} leaving={leaving} problem={problem || errors.fayda} />}
          {person && problem && <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-300">{problem}</p>}
        </div>
      )}

      {person && !person.phone && (
        <Field id="phone" type="tel" label="Mobile number" icon="info" autoComplete="tel" inputMode="tel"
          hint="Fayda didn’t share a mobile number, so please enter one, like 0911 234 567."
          value={data.phone ?? ''} onChange={set('phone')} error={errors.phone} />
      )}

      <Field id="email" type="email" label="Email address" icon="mail" autoComplete="email"
        hint="The BillEvents team uses this to contact you about your application."
        value={data.email} onChange={set('email')} error={errors.email} />
    </div>
  )
}