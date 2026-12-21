import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { Logo } from '../../components/common/Brand'
import { Icon } from '../../components/common/Icon'
import { Btn } from '../../components/common/Btn'
import { ThemeToggle } from '../../components/common/ThemeToggle'
import { SkipLink } from '../../components/common/SkipLink'
import { ProgressStepper } from '../../components/organizer/ProgressStepper'
import { EventsStep, validateEvents } from '../../components/organizer/EventsStep'
import { IdentityStep, validateIdentity } from '../../components/organizer/IdentityStep'
import { OrganizerStep, validateOrganizer } from '../../components/organizer/OrganizerStep'
import { SignAgreementStep, validateSignAgreement } from '../../components/organizer/SignAgreementStep'
import { ReviewStep } from '../../components/organizer/ReviewStep'
import useApplicationDraft from '../../hooks/useApplicationDraft'
import useDocumentUploads, { formatSize } from '../../hooks/useDocumentUploads'
import useOrganizer from '../../hooks/useOrganizer'
import { APPLICATION_STEPS } from '../../data/organizer'
import { buildApplicationSummary, docsMeta } from '../../utils/applicationSummary'
import { submitApplication } from '../../api/applications'

const INTRO = [
  ['What will you organize?', 'Tell us about the events you plan to run. It takes a minute.'],
  ['Verify your identity', 'We use your Fayda National ID, so you don’t have to type your details or upload an ID.'],
  ['How are you organizing?', 'Choose what describes you. We only ask for the documents that apply to you.'],
  ['Sign the organizer agreement', 'Download it, sign it and upload the signed copy.'],
  ['Review your application', 'Check everything below. You can edit any section before you submit.'],
]
const BODY = [
  { Component: EventsStep, validate: validateEvents },
  { Component: IdentityStep, validate: validateIdentity },
  { Component: OrganizerStep, validate: validateOrganizer },
  { Component: SignAgreementStep, validate: validateSignAgreement },
  { Component: ReviewStep }, // validated as a whole when you press Submit
]

const STEPS = APPLICATION_STEPS.map((s, i) => ({ ...s, intro: INTRO[i], ...BODY[i] }))

export default function RegisterPage({ theme, toggle }) {
  const { status, application, setOrganizer } = useOrganizer()
  // Updating a reviewed application (changes required, or rejected where resubmission is allowed)
  const resubmitting = status === 'changes_required' || (status === 'rejected' && !!application?.review?.canResubmit)
  const { data, step, setStep, update, reset } = useApplicationDraft()
  const uploads = useDocumentUploads() // lives here so files survive moving between steps
  const navigate = useNavigate()
  const [errors, setErrors] = useState({})
  const [issues, setIssues] = useState([])
  const [sending, setSending] = useState(false)
  const [serverError, setServerError] = useState(null)
  const [created, setCreated] = useState(null)   // { ref, token } once the application exists on the server
  const [failed, setFailed] = useState([])       // ids of documents that didn't upload
  const inFlight = useRef(false)  // blocks a fast double-click from sending twice
  const submitted = useRef(false)
  const wasResubmit = useRef(resubmitting)
  const heading = useRef(null)
  const cur = STEPS[step]
  const notes = resubmitting ? (application?.review?.changes ?? []).filter((c) => c.step === step) : []

  useEffect(() => { document.title = 'Organizer application — BillEvents' }, [])

  // On every step change: back to the top, and move keyboard/screen-reader focus to the step title
  useEffect(() => {
    window.scrollTo({ top: 0, behavior: 'instant' })
    heading.current?.focus({ preventScroll: true })
  }, [step, created])

  // Already applied/approved? The application isn't for them (unless they're updating one, or just submitted).
  if (status !== 'none' && !resubmitting && !submitted.current) return <Navigate to="/organizer" replace />

  const set = (key) => (value) => {
    update({ [key]: value })
    setErrors((e) => ({ ...e, [key]: undefined }))
  }
  const clearError = (key) => setErrors((e) => ({ ...e, [key]: undefined }))

  const next = () => {
    const found = cur.validate?.(data, { docs: uploads.docs }) ?? {}
    setErrors(found)
    if (Object.keys(found).length) {
      requestAnimationFrame(() => document.querySelector('[aria-invalid="true"]')?.focus())
      return
    }
    setStep(step + 1)
  }
  const go = (i) => { setErrors({}); setIssues([]); setStep(i) }

  const finish = () => { reset(); navigate('/organizer/submitted', { replace: true }) }

  // Step 2 of submitting: send the documents. Safe to call again: only missing ones are sent.
  const sendDocuments = async (app) => {
    const missing = app.token
      ? await uploads.uploadAll(app.ref, app.token)
      : Object.keys(uploads.docs) // the server couldn't issue an upload token
    setFailed(missing)
    if (missing.length === 0) return finish()
    setSending(false)
    inFlight.current = false
    requestAnimationFrame(() => document.getElementById('upload-problem')?.focus())
  }

  const retryDocuments = async () => {
    if (inFlight.current || !created) return
    inFlight.current = true
    setSending(true)
    await sendDocuments(created)
  }

  // Step 1 of submitting: create the application. Runs once; after that only documents are retried.
  const submit = async () => {
    if (inFlight.current) return // a request is already on its way

    const bad = STEPS.slice(0, -1)
      .map((s, i) => ({ step: i, title: s.title, found: s.validate(data, { docs: uploads.docs }) }))
      .filter((s) => Object.keys(s.found).length)
    setIssues(bad.map(({ step: i, title }) => ({ step: i, title })))
    if (bad.length) {
      requestAnimationFrame(() => document.getElementById('review-issues')?.scrollIntoView({ block: 'center', behavior: 'smooth' }))
      return
    }

    inFlight.current = true // "I'm busy": a second click now does nothing
    setSending(true)
    setServerError(null)
    let app
    try {
      const saved = await submitApplication(data) // { ref, status, submittedAt, uploadToken }
      submitted.current = true
      const prev = { ...(application ?? {}) }
      delete prev.review // a new submission starts a fresh review
      setOrganizer({
        status: saved.status,
        review: null, // a new submission has no decision yet
        application: {
          ...(wasResubmit.current ? prev : {}),
          id: saved.ref, // the SERVER's ref, e.g. APP-7KQ2MX
          submittedAt: saved.submittedAt,
          resubmitted: wasResubmit.current,
          data,
          docs: docsMeta(uploads.docs),
          summary: buildApplicationSummary(data, uploads.docs),
        },
      })
      app = { ref: saved.ref, token: saved.uploadToken } // the token stays in memory only
      setCreated(app)
    } catch (err) {
      setServerError(err)
      setSending(false)
      inFlight.current = false // free again: let them fix it and try again
      requestAnimationFrame(() => document.getElementById('server-error')?.focus())
      return
    }
    await sendDocuments(app)
  }

  const Body = cur.Component
  const last = step === STEPS.length - 1
  const docList = Object.entries(uploads.docs)

  return (
    <div className="min-h-screen bg-mist dark:bg-navy-3">
      <SkipLink />
      <header className="wrap flex h-16 items-center justify-between">
        <Link to="/" aria-label="BillEvents home"><Logo className="h-8" /></Link>
        <div className="flex items-center gap-2">
          {!created && <Link to={resubmitting ? '/organizer/status' : '/'} className="rounded-full px-4 py-2 text-sm font-bold text-mortar transition hover:bg-navy/10 dark:text-white/70 dark:hover:bg-white/10">{resubmitting ? 'Cancel' : 'Save & exit'}</Link>}
          <ThemeToggle theme={theme} toggle={toggle} />
        </div>
      </header>

      <main id="main" className="mx-auto w-full max-w-3xl px-5 pb-16 pt-6 sm:px-8">
        {created ? (
          /* ── The application exists. Now its documents travel to the server. ── */
          <div className="mt-8 rounded-3xl border border-navy/10 bg-white p-6 shadow-xl shadow-navy/5 sm:p-10 dark:border-white/10 dark:bg-navy-2 dark:shadow-none">
            <p className="text-xs font-bold tracking-[0.2em] text-teal dark:text-aqua">APPLICATION {created.ref}</p>
            <h1 ref={heading} tabIndex={-1} className="mt-2 font-heading text-2xl font-bold outline-none sm:text-3xl">
              {sending ? 'Sending your documents' : 'Some documents didn’t upload'}
            </h1>
            <p className="mt-2 max-w-xl text-mortar dark:text-white/70">
              {sending
                ? 'Your application is saved. Keep this page open until every document is uploaded.'
                : 'Your application is saved, but the BillEvents team can’t review it without these documents.'}
            </p>

            <ul className="mt-8 grid gap-3">
              {docList.map(([id, f]) => {
                const problem = uploads.errors[id]
                return (
                  <li key={id} className={`rounded-2xl border p-4 ${problem ? 'border-red-300/70 bg-red-50 dark:border-red-300/30 dark:bg-red-500/10' : 'border-navy/10 dark:border-white/15'}`}>
                    <div className="flex items-center gap-4">
                      <span className={`grid h-10 w-10 shrink-0 place-items-center rounded-full ${f.sent ? 'bg-aqua text-navy' : problem ? 'bg-red-100 text-red-800 dark:bg-red-500/20 dark:text-red-200' : 'bg-mist text-teal dark:bg-navy dark:text-aqua'}`}>
                        <Icon n={f.sent ? 'check' : problem ? 'alert' : 'upload'} className="h-5 w-5" />
                      </span>
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-bold">{f.name}</p>
                        <p className="text-xs text-mortar dark:text-white/60">
                          {formatSize(f.size)} · {f.status === 'uploading' ? `Uploading… ${f.progress}%` : f.sent ? 'Uploaded' : problem ? 'Not uploaded' : 'Waiting'}
                        </p>
                        {f.status === 'uploading' && (
                          <div role="progressbar" aria-label={`Uploading ${f.name}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={f.progress} className="mt-2 h-1.5 overflow-hidden rounded-full bg-navy/10 dark:bg-white/15">
                            <div className="h-full rounded-full bg-navy transition-all duration-200 dark:bg-white" style={{ width: `${f.progress}%` }} />
                          </div>
                        )}
                        {problem && <p className="mt-1 text-xs font-medium text-red-700 dark:text-red-300">{problem}</p>}
                      </div>
                    </div>
                  </li>
                )
              })}
            </ul>

            {!sending && failed.length > 0 && (
              <div id="upload-problem" role="alert" tabIndex={-1} className="mt-8 flex flex-wrap items-center justify-end gap-3 border-t border-navy/10 pt-6 outline-none dark:border-white/10">
                <button type="button" onClick={finish} className="rounded-full border border-navy/20 px-5 py-2.5 text-sm font-bold transition hover:bg-navy/5 dark:border-white/25 dark:hover:bg-white/10">
                  Continue without them
                </button>
                <Btn type="button" onClick={retryDocuments} className="bg-aqua px-6 py-3 text-navy">
                  Try again <Icon n="refresh" className="h-4 w-4" />
                </Btn>
              </div>
            )}
          </div>
        ) : (
          <>
            {resubmitting && (
              <div className="mb-6 flex items-start gap-3 rounded-2xl border border-orange-300/70 bg-orange-50 p-4 text-sm dark:border-orange-300/30 dark:bg-orange-400/10">
                <Icon n="file" className="mt-0.5 h-5 w-5 shrink-0 text-orange-700 dark:text-orange-300" />
                <p><b>You’re updating application {application.id}.</b> Your earlier answers are saved. Please add your documents again, so the BillEvents team reviews the right files. Steps with requested changes show a note.</p>
              </div>
            )}

            <ProgressStepper steps={STEPS} current={step} onGo={go} />

            <div className="mt-8 rounded-3xl border border-navy/10 bg-white p-6 shadow-xl shadow-navy/5 sm:p-10 dark:border-white/10 dark:bg-navy-2 dark:shadow-none">
              <div key={step} className="animate-up">
                <p className="text-xs font-bold tracking-[0.2em] text-teal dark:text-aqua">STEP {cur.n}</p>
                <h1 ref={heading} tabIndex={-1} className="mt-2 font-heading text-2xl font-bold outline-none sm:text-3xl">{cur.intro[0]}</h1>
                <p className="mt-2 max-w-xl text-mortar dark:text-white/70">{cur.intro[1]}</p>
                {notes.map((n) => (
                  <div key={n.note} role="note" className="mt-5 rounded-xl border-l-4 border-orange-500 bg-orange-50 p-4 text-sm dark:bg-orange-400/10">
                    <p className="font-bold">Requested by BillEvents</p>
                    <p className="mt-0.5 text-mortar dark:text-white/80">{n.note}</p>
                  </div>
                ))}
                <div className="mt-8">
                  <Body data={data} set={set} errors={errors} uploads={uploads} clearError={clearError} onEdit={go} issues={issues} />
                </div>
              </div>

              {serverError && (
                <div id="server-error" role="alert" tabIndex={-1} className="mt-8 flex items-start gap-3 rounded-2xl border border-red-300/70 bg-red-50 p-4 text-sm outline-none dark:border-red-300/30 dark:bg-red-500/10">
                  <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0 text-red-700 dark:text-red-300" />
                  <div>
                    <p className="font-bold text-red-900 dark:text-red-200">We couldn’t submit your application</p>
                    <p className="mt-0.5 text-mortar dark:text-white/80">
                      {serverError.status === 422 ? 'Some answers need attention:' : serverError.message}
                    </p>
                    {Object.keys(serverError.fields).length > 0 && (
                      <ul className="mt-2 list-disc pl-5 text-mortar dark:text-white/80">
                        {Object.entries(serverError.fields).map(([field, msg]) => (
                          <li key={field}><b>{field}</b>: {msg}</li>
                        ))}
                      </ul>
                    )}
                  </div>
                </div>
              )}

              <div className="mt-10 flex items-center justify-between gap-3 border-t border-navy/10 pt-6 dark:border-white/10">
                {step > 0 ? (
                  <button type="button" onClick={() => go(step - 1)} disabled={sending} className="inline-flex items-center gap-2 rounded-full border border-navy/20 px-5 py-2.5 text-sm font-bold transition hover:bg-navy/5 disabled:pointer-events-none disabled:opacity-40 dark:border-white/25 dark:hover:bg-white/10">
                    <Icon n="arrow" className="h-4 w-4 rotate-180" />Back
                  </button>
                ) : <span />}
                {last ? (
                  <Btn type="button" onClick={submit} disabled={sending} className="bg-aqua px-6 py-3 text-navy disabled:pointer-events-none disabled:opacity-70">
                    {sending ? 'Submitting…' : resubmitting ? 'Resubmit Application' : 'Submit Application'} {!sending && <Icon n="check" className="h-4 w-4" />}
                  </Btn>
                ) : (
                  <Btn type="button" onClick={next} className="bg-aqua px-6 py-3 text-navy">
                    {step === STEPS.length - 2 ? 'Continue to review' : 'Continue'} <Icon n="arrow" className="h-4 w-4 transition group-hover:translate-x-1" />
                  </Btn>
                )}
              </div>
            </div>

            <p className="mt-5 flex items-center justify-center gap-2 text-xs text-mortar dark:text-white/55">
              <Icon n="check" className="h-3.5 w-3.5" /> Your answers are saved automatically on this device. Chosen files are kept only while this page is open.
            </p>
          </>
        )}
      </main>
    </div>
  )
}