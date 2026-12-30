import { Link, Navigate } from 'react-router-dom'
import { Navbar } from '../layout/Navbar'
import { SkipLink } from '../common/SkipLink'
import { Icon } from '../common/Icon'
import useOrganizer from '../../hooks/useOrganizer'
import { EVENT_STATUS, TONE, categoryById } from '../../data/eventForm'

export const card = 'rounded-3xl border border-navy/10 bg-white shadow-xl shadow-navy/5 dark:border-white/10 dark:bg-navy-2 dark:shadow-none'
export const muted = 'text-mortar dark:text-white/70'
export const primary = 'inline-flex items-center justify-center gap-2 rounded-full bg-navy px-6 py-3 text-sm font-bold text-white transition hover:bg-navy/90 disabled:pointer-events-none disabled:opacity-60 dark:bg-white dark:text-navy dark:hover:bg-white/90'
export const ghost = 'inline-flex items-center justify-center gap-2 rounded-full border border-navy/20 px-5 py-2.5 text-sm font-bold transition hover:bg-navy/5 disabled:pointer-events-none disabled:opacity-50 dark:border-white/25 dark:hover:bg-white/10'

/**
 * The frame for every event screen. Only approved organizers get in.
 * children is a function that receives the application ref.
 */
export function OrganizerPage({ theme, toggle, children }) {
  const { status, application } = useOrganizer()
  if (status !== 'approved') return <Navigate to="/organizer" replace />

  const ref = application?.id
  return (
    <div className="min-h-screen bg-mist dark:bg-navy-3">
      <SkipLink />
      <Navbar theme={theme} toggle={toggle} />
      <main id="main" className="wrap py-10 sm:py-14">
        {ref?.startsWith('APP-') ? children(ref) : (
          <div className={`${card} mx-auto max-w-lg p-8 text-center`}>
            <h1 className="font-heading text-2xl font-bold">No approved application on this device</h1>
            <p className={`mt-2 ${muted}`}>Event tools need an application that the BillEvents team approved. Apply first, or open this page on the device you applied from.</p>
            <Link to="/organizer/apply" className={`${primary} mt-6`}>Go to the application</Link>
          </div>
        )}
      </main>
    </div>
  )
}

export function EventStatusBadge({ status }) {
  const s = EVENT_STATUS[status]
  if (!s) return null
  return (
    <span className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-bold ${TONE[s.tone]}`}>
      <Icon n={s.icon} className={`h-3.5 w-3.5 ${status === 'pending_review' ? 'pulse-soft' : ''}`} />{s.label}
    </span>
  )
}

/** An event's header: its cover photo, or brand colours until it has one. */
export function EventBanner({ category, image, className = '' }) {
  const c = categoryById(category)
  return (
    <div className={`relative overflow-hidden bg-linear-to-br from-navy via-[#3364AA] to-aqua ${className}`}>
      {image
        ? <img src={image} alt="" className="absolute inset-0 h-full w-full object-cover" />
        : <Icon n={c.icon} className="absolute -bottom-8 -right-5 h-36 w-36 text-white/20" />}
      {c.name && <span className="absolute left-4 top-4 rounded-full bg-white px-3 py-1 text-xs font-bold text-navy shadow-sm">{c.name}</span>}
    </div>
  )
}

export function ErrorBox({ title, error, onRetry }) {
  return (
    <div role="alert" className="flex items-start gap-3 rounded-2xl border border-red-300/70 bg-red-50 p-4 text-sm dark:border-red-300/30 dark:bg-red-500/10">
      <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0 text-red-700 dark:text-red-300" />
      <div>
        <p className="font-bold text-red-900 dark:text-red-200">{title}</p>
        <p className={`mt-0.5 ${muted}`}>{error?.message ?? 'Something went wrong.'}</p>
        {onRetry && <button type="button" onClick={onRetry} className={`${ghost} mt-3 px-4 py-1.5`}>Try again</button>}
      </div>
    </div>
  )
}