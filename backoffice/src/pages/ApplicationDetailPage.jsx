import { useState } from 'react'
import { Link, useOutletContext, useParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { DecisionPanel } from '../components/applications/DecisionPanel'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { card, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import { getApplication, listAudit } from '../api/staff'
import { humanize, orgType } from '../data/labels'
import { fmtDate, fmtDateTime, since } from '../utils/format'

const Row = ({ label, children }) => (
  <div className="grid gap-1 py-3 sm:grid-cols-[11rem_1fr] sm:gap-4">
    <dt className={`text-sm ${muted}`}>{label}</dt>
    <dd className="break-words text-sm font-medium">{children || <span className={muted}>Not given</span>}</dd>
  </div>
)

const Section = ({ title, children }) => (
  <section className={`border-b px-5 py-5 last:border-0 sm:px-6 ${line}`}>
    <h2 className="font-heading font-bold">{title}</h2>
    {children}
  </section>
)

export default function ApplicationDetailPage() {
  const { ref: appRef } = useParams()
  const { refreshStats } = useOutletContext()
  const app = useLoad((o) => getApplication(appRef, o), [appRef])
  const history = useLoad((o) => listAudit({ ref: appRef }, o), [appRef])
  const [notice, setNotice] = useState('')
  useTitle(appRef)

  const onDone = ({ conflict }) => {
    setNotice(conflict
      ? 'Another reviewer decided this application a moment ago. This is the latest version.'
      : 'Decision saved and recorded in the audit log.')
    app.reload(); history.reload(); refreshStats()
  }

  const back = (
    <Link to="/applications" className="inline-flex items-center gap-2 text-sm font-bold hover:underline">
      <Icon n="arrowleft" className="h-4 w-4" />All applications
    </Link>
  )

  if (app.error?.status === 404) return <>{back}<div className={`${card} mt-5`}><Empty title="No application has this reference" text={`Check the reference ${appRef} and try again.`} /></div></>
  if (app.error) return <>{back}<div className={`${card} mt-5`}><ErrorState error={app.error} onRetry={app.reload} /></div></>
  if (!app.data) return <>{back}<div className={`${card} mt-5`}><Loading rows={6} /></div></>

  const a = app.data
  const answers = Object.entries(a.answers ?? {})

  return (
    <>
      {back}

      <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2">
        <h1 className="font-heading text-2xl font-bold sm:text-3xl">{a.fullName}</h1>
        <StatusPill status={a.status} />
      </div>
      <p className={`mt-1.5 text-sm ${muted}`}>
        {a.ref}, submitted {fmtDateTime(a.submittedAt)}{a.status === 'pending' && <> (waiting {since(a.submittedAt)})</>}
      </p>

      {notice && (
        <p role="status" className="mt-5 flex items-start gap-2 rounded-xl bg-navy px-4 py-3 text-sm font-medium text-white dark:bg-white dark:text-navy">
          <Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />{notice}
        </p>
      )}

      <div className="mt-6 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className={card}>
          <Section title="Events they plan to run">
            <dl className={`mt-1 divide-y ${line}`}>
              <Row label="Kinds of event">{(a.eventKinds ?? []).map(humanize).join(', ')}</Row>
              {a.otherKind && <Row label="Other kind">{a.otherKind}</Row>}
              <Row label="Expected size">{humanize(a.eventSize)}</Row>
            </dl>
          </Section>

          <Section title="Identity and contact">
            {import.meta.env.DEV && (
              <p className="mt-2 flex items-start gap-2 rounded-lg bg-amber-100 px-3 py-2 text-xs font-medium text-amber-900 dark:bg-amber-400/20 dark:text-amber-200">
                <Icon n="alert" className="mt-0.5 h-3.5 w-3.5 shrink-0" />Development build: Fayda is not connected, so this identity is not verified.
              </p>
            )}
            <dl className={`mt-1 divide-y ${line}`}>
              <Row label="Full name">{a.fullName}</Row>
              <Row label="Date of birth">{fmtDate(a.dateOfBirth)}</Row>
              <Row label="National ID">ends in {a.idLast4}</Row>
              <Row label="Fayda check">{fmtDateTime(a.faydaVerifiedAt)}</Row>
              <Row label="Email"><a href={`mailto:${a.email}`} className="underline underline-offset-2">{a.email}</a></Row>
              <Row label="Phone"><a href={`tel:${a.phone}`} className="underline underline-offset-2">{a.phone}</a></Row>
            </dl>
          </Section>

          <Section title="Organizer">
            <dl className={`mt-1 divide-y ${line}`}>
              <Row label="Type">{orgType(a.organizerType)}</Row>
              <Row label="Organization name">{a.orgName}</Row>
              <Row label="BillPay merchant ID">{a.merchantId}</Row>
              <Row label="City">{a.city}</Row>
              {answers.map(([q, yes]) => <Row key={q} label={humanize(q)}>{yes ? 'Yes' : 'No'}</Row>)}
            </dl>
          </Section>

          <Section title="Documents">
            <p className={`mt-2 text-sm ${muted}`}>Document upload is not connected yet, so there are no files to check here. Until it is, a decision cannot rely on documents.</p>
          </Section>
        </div>

        <div className="grid gap-6 lg:sticky lg:top-24">
          {a.status === 'pending' ? <DecisionPanel appRef={a.ref} onDone={onDone} /> : (
            <div className={`${card} p-5`}>
              <h2 className="font-heading text-lg font-bold">Decided</h2>
              <p className={`mt-1 text-sm ${muted}`}>{fmtDateTime(a.reviewedAt)}</p>
              {a.reviewNote && <p className="mt-3 text-sm">“{a.reviewNote}”</p>}
            </div>
          )}

          <div className={`${card} p-5`}>
            <h2 className="font-heading font-bold">History</h2>
            {history.error ? <p className={`mt-2 text-sm ${muted}`}>The history didn’t load.</p>
              : !history.data ? <p className={`mt-2 text-sm ${muted}`}>Loading…</p>
              : history.data.items.length === 0 ? <p className={`mt-2 text-sm ${muted}`}>No decisions yet.</p>
              : (
                <ol className="mt-3 grid gap-4">
                  {history.data.items.map((r) => (
                    <li key={r.id} className={`border-l-2 pl-4 ${line}`}>
                      <StatusPill status={r.toStatus} />
                      <p className="mt-1.5 text-sm"><b>{r.reviewer}</b>, {fmtDateTime(r.createdAt)}</p>
                      {r.note && <p className={`mt-1 text-sm ${muted}`}>“{r.note}”</p>}
                    </li>
                  ))}
                </ol>
              )}
          </div>
        </div>
      </div>
    </>
  )
}