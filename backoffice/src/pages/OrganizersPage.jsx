import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhostSm, card, input, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useTitle from '../hooks/useTitle'
import { listOrganizers } from '../api/staff'
import { orgType } from '../data/labels'
import { fmtDate, initials } from '../utils/format'

const count = (n) => (n ?? 0).toLocaleString('en-US')
const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[minmax(0,2fr)_minmax(0,1.2fr)_8rem_7rem_8rem]'

// The public name: the organization if there is one, otherwise the person.
const nameOf = (o) => o.orgName || o.fullName

export default function OrganizersPage() {
  const load = useLoad((o) => listOrganizers(o), [])
  const [typed, setTyped] = useState('')
  useTitle('Organizers')

  const all = load.data?.items ?? []
  const q = typed.trim().toLowerCase()
  // A few hundred rows at most, so searching happens here in the browser: instant, no request.
  const shown = q
    ? all.filter((o) => [o.orgName, o.fullName, o.city, o.ref, o.accountEmail].some((v) => v?.toLowerCase().includes(q)))
    : all

  const TILES = [
    ['Approved organizers', count(all.length), 'Passed the BillEvents review', 'building'],
    ['Selling now', count(all.filter((o) => o.onSale > 0).length), 'Have at least one event on sale', 'ticket'],
    ['Events created', count(all.reduce((s, o) => s + o.events, 0)), 'Drafts included', 'calendar'],
    ['No account linked', count(all.filter((o) => !o.accountEmail).length), 'Approved before accounts existed', 'alert'],
  ]

  return (
    <>
      <PageHeader title="Organizers"
        text="Everyone approved to run events on BillEvents. Open one to see the application they were approved on."
        right={<button type="button" onClick={load.reload} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh</button>} />

      <dl className={`${tiles} mt-6 sm:grid-cols-2 xl:grid-cols-4`}>
        {TILES.map(([name, big, small, icon]) => (
          <div key={name} className="bg-white p-5 dark:bg-navy-2">
            <div className="flex items-center justify-between gap-3">
              <dt className={label}>{name}</dt>
              <span className="grid h-8 w-8 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n={icon} className="h-4 w-4" /></span>
            </div>
            <dd className="mt-2 text-4xl font-bold tabular-nums tracking-tight">{load.data ? big : '–'}</dd>
            <p className={`mt-1 text-xs ${muted}`}>{small}</p>
          </div>
        ))}
      </dl>

      <div className={`${card} mt-6 overflow-hidden`}>
        <div className={`flex flex-wrap items-center justify-between gap-3 border-b px-5 py-2 ${line}`}>
          <h2 className="text-sm font-bold">
            {q ? `${count(shown.length)} of ${count(all.length)}` : `${count(all.length)} ${all.length === 1 ? 'organizer' : 'organizers'}`}
          </h2>
          <div className="relative" role="search">
            <Icon n="search" className={`pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 ${muted}`} />
            <input value={typed} onChange={(e) => setTyped(e.target.value)} maxLength={80}
              aria-label="Filter organizers by name, city, reference or email"
              placeholder="Name, city or reference" className={`${input} w-60 py-2 pl-9`} />
          </div>
        </div>

        {load.error ? <ErrorState error={load.error} onRetry={load.reload} />
          : !load.data ? <Loading rows={5} />
          : all.length === 0 ? <Empty art="sheet" title="No approved organizers yet" text="An organizer appears here when their application is approved." />
          : shown.length === 0 ? <Empty art="sheet" title="Nobody matches that" text="Try part of a name, a city or an application reference." />
          : (
            <>
              <div aria-hidden="true" className={`hidden lg:grid ${COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
                <span>Organizer</span><span>Type</span><span>City</span><span>Events</span><span>Approved</span>
              </div>
              <ul>
                {shown.map((o) => (
                  <li key={o.ref} className={`border-b last:border-0 ${line}`}>
                    <Link to={`/applications/${o.ref}`} className={`grid ${COLS} py-3.5 ${rowHover}`}>
                      <span className="flex min-w-0 items-center gap-3">
                        <span aria-hidden="true" className={`${avatar} h-9 w-9 text-xs`}>{initials(nameOf(o))}</span>
                        <span className="min-w-0">
                          <span className="block truncate text-sm font-bold">{nameOf(o)}</span>
                          <span className={`block truncate text-xs ${muted}`}>
                            {o.orgName ? `${o.fullName} · ` : ''}{o.accountEmail ?? 'No account linked'}
                          </span>
                        </span>
                      </span>
                      <span className="hidden truncate text-sm lg:block">{orgType(o.organizerType)}</span>
                      <span className="hidden truncate text-sm lg:block">{o.city}</span>
                      <span className="text-right text-sm lg:text-left">
                        <b className="font-bold tabular-nums">{count(o.events)}</b>
                        {o.onSale > 0 && <span className={`block text-xs ${muted}`}>{count(o.onSale)} on sale</span>}
                      </span>
                      <span className={`hidden text-sm lg:block ${muted}`}>{o.approvedAt ? fmtDate(o.approvedAt) : '–'}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            </>
          )}
      </div>

      <p className={`mt-4 max-w-3xl text-xs ${muted}`}>
        An organizer here is an approved application; there is no separate organizer record yet.
        Still planned, and waiting for rules from the business: suspending an organizer, licence expiry, risk level, and holding payouts when bank details change.
      </p>
    </>
  )
}