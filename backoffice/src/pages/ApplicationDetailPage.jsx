import { useState } from 'react'
import { Link, useOutletContext, useParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { DecisionPanel } from '../components/applications/DecisionPanel'
import { DocumentList } from '../components/applications/DocumentList'
import { StatusPill } from '../components/ui/StatusPill'
import { Empty, ErrorState, Loading } from '../components/ui/States'
import { avatar, card, divide, label, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import useSession from '../hooks/useSession'
import { getApplication, listAudit, listDocuments } from '../api/staff'
import { humanize, orgType } from '../data/labels'
import { fmtDate, fmtDateTime, initials, since } from '../utils/format'

const Row = ({ name, children }) => (
  <div className="grid gap-1 py-3 sm:grid-cols-[11rem_1fr] sm:gap-4">
    <dt className={`text-sm ${muted}`}>{name}</dt>
    <dd className="break-words text-sm font-medium">{children || <span className={muted}>Not given</span>}</dd>
  </div>
)

const Section = ({ icon, title, aside, flush, children }) => (
  <section className={`${card} overflow-hidden`}>
    <h2 className={`flex items-center gap-2.5 border-b px-5 py-3.5 text-sm font-bold ${line}`}>
      <Icon n={icon} className={`h-4 w-4 ${muted}`} /><span className="flex-1">{title}</span>
      {aside && <span className={`font-medium ${muted}`}>{aside}</span>}
    </h2>
    {flush ? children : <div className="px-5 py-1">{children}</div>}
  </section>
)

const Meta = ({ name, children }) => (
  <div><dt className={label}>{name}</dt><dd className="mt-0.5 text-sm font-bold">{children}</dd></div>
)

const CHECK = {
  ok: { icon: 'check', tone: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200', word: 'Complete' },
  warn: { icon: 'alert', tone: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200', word: 'Check' },
  missing: { icon: 'minus', tone: 'bg-navy/5 text-mortar dark:bg-white/10 dark:text-white/60', word: 'Missing' },
}

// What a reviewer must be satisfied with. Built from the application itself, nothing invented.
// docs is null while the list is still loading.
const checklist = (a, docs) => [
  a.identityIsTest
    ? { name: 'Identity', state: 'warn', text: 'Not verified. This test application was made before Fayda was connected.' }
    : { name: 'Identity', state: 'ok', text: 'Verified by Fayda. Compare the name with the documents.' },
  { name: 'Contact details', state: a.email && a.phone ? 'ok' : 'warn', text: 'Email and Ethiopian mobile number, format checked by the server.' },
  { name: 'Organizer details', state: 'ok', text: `All fields required for “${orgType(a.organizerType)}” are filled in.` },
  docs === null
    ? { name: 'Documents', state: 'warn', text: 'Loading the list…' }
    : docs.length === 0
      ? { name: 'Documents', state: 'missing', text: 'None uploaded. A decision can’t rely on documents yet.' }
      : { name: 'Documents', state: 'warn', text: `${docs.length} uploaded. Open each one and compare it with the answers. The server doesn’t know which documents this organizer type requires yet.` },
]

export default function ApplicationDetailPage() {
  const { ref: appRef } = useParams()
  const { refreshStats } = useOutletContext()
  const app = useLoad((o) => getApplication(appRef, o), [appRef])
  const history = useLoad((o) => listAudit({ ref: appRef }, o), [appRef])
  const documents = useLoad((o) => listDocuments(appRef, o), [appRef])
  const [notice, setNotice] = useState('')
  useTitle(appRef)

  // The server enforces this. Here we only avoid offering a button it would refuse.
  const { session } = useSession()
  const canDecide = ['owner', 'admin', 'compliance'].includes(session.role)

  const onDone = ({ conflict }) => {
    setNotice(conflict
      ? 'Another reviewer decided this application a moment ago. This is the latest version.'
      : 'Decision saved and recorded in the audit log.')
    app.reload(); history.reload(); refreshStats()
  }

  const back = (
    <Link to="/applications" className={`inline-flex items-center gap-2 text-sm font-bold hover:underline ${muted}`}>
      <Icon n="arrowleft" className="h-4 w-4" />All applications
    </Link>
  )

  if (app.error?.status === 404) return <>{back}<div className={`${card} mt-4`}><Empty art="sheet" title="No application has this reference" text={`Check the reference ${appRef} and try again.`} /></div></>
  if (app.error) return <>{back}<div className={`${card} mt-4`}><ErrorState error={app.error} onRetry={app.reload} /></div></>
  if (!app.data) return <>{back}<div className={`${card} mt-4`}><Loading rows={6} /></div></>

  const a = app.data
  const answers = Object.entries(a.answers ?? {})
  const docs = documents.data?.items ?? null

  return (
    <>
      {back}

      <div className={`${card} mt-4 p-5 sm:p-6`}>
        <div className="flex flex-wrap items-center gap-4">
          <span aria-hidden="true" className={`${avatar} h-12 w-12 text-base`}>{initials(a.fullName)}</span>
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-2xl font-bold tracking-tight">{a.fullName}</h1>
            <p className={`truncate text-sm ${muted}`}>{orgType(a.organizerType)}{a.orgName ? `, ${a.orgName}` : ''}</p>
          </div>
          <StatusPill status={a.status} />
        </div>
        <dl className={`mt-5 grid grid-cols-2 gap-4 border-t pt-4 sm:grid-cols-4 ${line}`}>
          <Meta name="Reference">{a.ref}</Meta>
          <Meta name="Submitted">{fmtDate(a.submittedAt)}</Meta>
          {a.status === 'pending'
            ? <Meta name="Waiting">{since(a.submittedAt)}</Meta>
            : <Meta name="Decided">{fmtDate(a.reviewedAt)}</Meta>}
          <Meta name="City">{a.city}</Meta>
        </dl>
      </div>

      {notice && (
        <p role="status" className="mt-4 flex items-start gap-2.5 rounded-[10px] bg-navy px-4 py-3 text-sm font-medium text-white dark:bg-white dark:text-navy">
          <Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />{notice}
        </p>
      )}

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
        <div className="grid gap-6">
          <Section icon="file" title="Documents" aside={docs ? `${docs.length} uploaded` : undefined} flush>
            {documents.error ? <ErrorState error={documents.error} onRetry={documents.reload} />
              : docs === null ? <Loading rows={2} />
              : <DocumentList appRef={a.ref} docs={docs} />}
          </Section>

          <Section icon="shield" title="Identity and contact">
            <dl className={divide}>
              <Row name="Full name">{a.fullName}</Row>
              <Row name="Date of birth">{fmtDate(a.dateOfBirth)}</Row>
              <Row name="National ID">{a.identityIsTest ? 'Not verified (test data)' : 'Verified with Fayda'}</Row>
              <Row name="Identity check">{fmtDateTime(a.faydaVerifiedAt)}</Row>
              <Row name="Email"><a href={`mailto:${a.email}`} className="underline underline-offset-2">{a.email}</a></Row>
              <Row name="Phone"><a href={`tel:${a.phone}`} className="underline underline-offset-2">{a.phone}</a></Row>
            </dl>
          </Section>

          <Section icon="building" title="Organizer">
            <dl className={divide}>
              <Row name="Type">{orgType(a.organizerType)}</Row>
              <Row name="Organization name">{a.orgName}</Row>
              <Row name="BillPay merchant ID">{a.merchantId}</Row>
              <Row name="City">{a.city}</Row>
              {answers.map(([q, yes]) => <Row key={q} name={humanize(q)}>{yes ? 'Yes' : 'No'}</Row>)}
            </dl>
          </Section>

          <Section icon="calendar" title="Events they plan to run">
            <dl className={divide}>
              <Row name="Kinds of event">{(a.eventKinds ?? []).map(humanize).join(', ')}</Row>
              {a.otherKind && <Row name="Other kind">{a.otherKind}</Row>}
              <Row name="Expected size">{humanize(a.eventSize)}</Row>
            </dl>
          </Section>
        </div>

        <div className="grid gap-6">
          <section className={card}>
            <h2 className={`border-b px-5 py-3.5 text-sm font-bold ${line}`}>Review checklist</h2>
            <ul className={`px-5 ${divide}`}>
              {checklist(a, docs).map((c) => (
                <li key={c.name} className="flex items-start gap-3 py-3">
                  <span className={`mt-0.5 grid h-6 w-6 shrink-0 place-items-center rounded-md ${CHECK[c.state].tone}`}><Icon n={CHECK[c.state].icon} className="h-3.5 w-3.5" /></span>
                  <span className="min-w-0 text-sm">
                    <span className="block font-bold">{c.name} <span className={`font-medium ${muted}`}>({CHECK[c.state].word.toLowerCase()})</span></span>
                    <span className={`block text-xs ${muted}`}>{c.text}</span>
                  </span>
                </li>
              ))}
            </ul>
          </section>

          {a.status === 'pending' && canDecide ? <DecisionPanel appRef={a.ref} onDone={onDone} /> : a.status === 'pending' ? (
            <section className={`${card} p-5`}>
              <h2 className="text-sm font-bold">Decision</h2>
              <p className={`mt-2 text-sm ${muted}`}>Waiting for a decision. Your role can read applications but not decide them.</p>
            </section>
          ) : (
            <section className={`${card} p-5`}>
              <h2 className="text-sm font-bold">Decision</h2>
              <div className="mt-3"><StatusPill status={a.status} /></div>
              <p className={`mt-2 text-sm ${muted}`}>{fmtDateTime(a.reviewedAt)}</p>
              {a.reviewNote && <p className={`mt-3 border-l-2 pl-3 text-sm ${line}`}>{a.reviewNote}</p>}
            </section>
          )}

          <section className={`${card} p-5`}>
            <h2 className="text-sm font-bold">History</h2>
            {history.error ? <p className={`mt-2 text-sm ${muted}`}>The history didn’t load.</p>
              : !history.data ? <p className={`mt-2 text-sm ${muted}`}>Loading…</p>
              : history.data.items.length === 0 ? <p className={`mt-2 text-sm ${muted}`}>No decisions yet.</p>
              : (
                <ol className="mt-3 grid gap-4">
                  {history.data.items.map((r) => (
                    <li key={r.id} className={`border-l-2 pl-4 ${line}`}>
                      <StatusPill status={r.toStatus} />
                      <p className="mt-1.5 text-sm"><b>{r.reviewer}</b>, {fmtDateTime(r.createdAt)}</p>
                      {r.note && <p className={`mt-1 text-sm ${muted}`}>{r.note}</p>}
                    </li>
                  ))}
                </ol>
              )}
          </section>
        </div>
      </div>
    </>
  )
}