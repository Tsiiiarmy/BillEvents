import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhost, btnGhostSm, card, input, label, line, muted, rowHover } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import usePaged from '../hooks/usePaged'
import useTitle from '../hooks/useTitle'
import { getUserStats, listSignIns, listUsers } from '../api/staff'
import { ACCOUNT_ROLE } from '../data/nav'
import { fmtDate, fmtDateTime, initials, since } from '../utils/format'

const TILES = [
  ['totalUsers', 'Accounts', 'Everyone who has signed up', 'user'],
  ['newThisWeek', 'New this week', 'Created in the last 7 days', 'plus'],
  ['signedInToday', 'Signed in today', 'People, in the last 24 hours', 'clock'],
  ['withLiveSession', 'With a live session', 'Have a ticket that hasn’t expired', 'lock'],
]
const tiles = 'grid gap-px overflow-hidden rounded-xl border border-navy/10 bg-navy/10 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-white/10 dark:shadow-none'
const USER_COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] lg:grid-cols-[minmax(0,2fr)_9.5rem_8rem_7rem_9rem]'
const SIGNIN_COLS = 'items-center gap-4 px-5 grid-cols-[minmax(0,1fr)_auto] md:grid-cols-[minmax(0,2fr)_9rem_11rem]'

const RolePill = ({ role }) => (
  <span className={`inline-flex rounded-md px-2 py-1 text-xs font-bold ${role === 'customer' ? 'bg-navy/5 dark:bg-white/10' : 'bg-navy text-white dark:bg-white dark:text-navy'}`}>
    {ACCOUNT_ROLE[role] ?? role}
  </span>
)

const Person = ({ name, email }) => (
  <span className="flex min-w-0 items-center gap-3">
    <span aria-hidden="true" className={`${avatar} h-9 w-9 text-xs`}>{initials(name)}</span>
    <span className="min-w-0">
      <span className="block truncate text-sm font-bold">{name}</span>
      <span className={`block truncate text-xs ${muted}`}>{email}</span>
    </span>
  </span>
)

function More({ list, word }) {
  return (
    <>
      {list.state !== 'error' && list.error && <ErrorState error={list.error} onRetry={list.more} />}
      {list.hasMore && (
        <div className="mt-5 text-center">
          <button type="button" onClick={list.more} disabled={list.state === 'more'} className={btnGhost}>
            {list.state === 'more' ? 'Loading…' : word}
          </button>
        </div>
      )}
    </>
  )
}

function AccountList({ q }) {
  const list = usePaged(
    (cursor, o) => listUsers({ q, cursor }, o).then((r) => ({ items: r.items, next: r.nextCursor })),
    [q],
  )
  return (
    <>
      <div aria-hidden="true" className={`hidden lg:grid ${USER_COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
        <span>Person</span><span>Phone</span><span>Role</span><span>Joined</span><span>Last sign-in</span>
      </div>
      {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
        : list.state === 'loading' ? <Loading rows={5} />
        : list.items.length === 0 ? (
          <Empty art="sheet" title={q ? 'Nobody matches that search' : 'No accounts yet'}
            text={q ? 'Try part of a name, an email or a phone number.' : 'Accounts appear here when people sign up on the public site.'} />
        ) : (
          <ul>
            {list.items.map((u) => (
              <li key={u.id} className={`grid ${USER_COLS} border-b py-3.5 last:border-0 ${line} ${rowHover}`}>
                <Person name={u.name} email={u.email} />
                <span className="hidden text-sm tabular-nums lg:block">{u.phone}</span>
                <span className="hidden lg:block"><RolePill role={u.role} /></span>
                <span className={`hidden text-sm lg:block ${muted}`}>{fmtDate(u.joinedAt)}</span>
                <span className="text-right text-sm lg:text-left">
                  {u.lastSignInAt ? (
                    <span className="inline-flex items-center gap-1.5" title={fmtDateTime(u.lastSignInAt)}>
                      {u.liveSessions > 0 && <span aria-hidden="true" className="h-2 w-2 rounded-full bg-emerald-500" />}
                      {since(u.lastSignInAt)} ago
                      {u.liveSessions > 0 && <span className="sr-only">, has a live session</span>}
                    </span>
                  ) : <span className={muted}>Never</span>}
                </span>
              </li>
            ))}
          </ul>
        )}
      <div className="px-5 pb-1"><More list={list} word="Show more accounts" /></div>
    </>
  )
}

function SignInList() {
  const list = usePaged(
    (before, o) => listSignIns({ before }, o).then((r) => ({ items: r.items, next: r.nextBefore })),
    [],
  )
  return (
    <>
      <div aria-hidden="true" className={`hidden md:grid ${SIGNIN_COLS} border-b bg-mist/50 py-2.5 dark:bg-white/5 ${line} ${label}`}>
        <span>Who</span><span>Role</span><span>When</span>
      </div>
      {list.state === 'error' ? <ErrorState error={list.error} onRetry={list.reload} />
        : list.state === 'loading' ? <Loading rows={5} />
        : list.items.length === 0 ? <Empty art="sheet" title="No sign-ins recorded yet" text="Each time someone signs in or creates an account, a line appears here." />
        : (
          <ul>
            {list.items.map((r) => (
              <li key={r.id} className={`grid ${SIGNIN_COLS} border-b py-3.5 last:border-0 ${line} ${rowHover}`}>
                <Person name={r.name} email={r.email} />
                <span className="hidden md:block"><RolePill role={r.role} /></span>
                <span className={`text-right text-sm tabular-nums md:text-left ${muted}`} title={`${since(r.at)} ago`}>{fmtDateTime(r.at)}</span>
              </li>
            ))}
          </ul>
        )}
      <div className="px-5 pb-1"><More list={list} word="Show older sign-ins" /></div>
    </>
  )
}

export default function AccountsPage() {
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'sign-ins' ? 'sign-ins' : 'accounts'
  const q = params.get('q') ?? ''
  const [typed, setTyped] = useState(q)
  const stats = useLoad((o) => getUserStats(o), [])
  useTitle('Accounts')

  const go = (next) => {
    const p = {}
    if (next.tab === 'sign-ins') p.tab = 'sign-ins'
    if (next.q) p.q = next.q
    setParams(p)
  }
  const search = (e) => { e.preventDefault(); go({ tab: 'accounts', q: typed.trim() }) }
  const clear = () => { setTyped(''); go({ tab: 'accounts' }) }

  return (
    <>
      <PageHeader title="Accounts"
        text="Everyone who has signed up, and who signed in when. Passwords are never stored or shown here."
        right={<button type="button" onClick={stats.reload} className={btnGhostSm}><Icon n="refresh" className="h-3.5 w-3.5" />Refresh numbers</button>} />

      <dl className={`${tiles} mt-6 sm:grid-cols-2 xl:grid-cols-4`}>
        {TILES.map(([key, name, hint, icon]) => (
          <div key={key} className="bg-white p-5 dark:bg-navy-2">
            <div className="flex items-center justify-between gap-3">
              <dt className={label}>{name}</dt>
              <span className="grid h-8 w-8 place-items-center rounded-lg bg-navy/5 dark:bg-white/10"><Icon n={icon} className="h-4 w-4" /></span>
            </div>
            <dd className="mt-2 text-4xl font-bold tabular-nums tracking-tight">{stats.data ? stats.data[key].toLocaleString('en-US') : '–'}</dd>
            <p className={`mt-1 text-xs ${muted}`}>{hint}</p>
          </div>
        ))}
      </dl>
      {stats.error && <p role="alert" className="mt-2 text-sm font-medium text-red-700 dark:text-red-300">The numbers didn’t load: {stats.error.message}</p>}

      <div className={`${card} mt-6 overflow-hidden`}>
        <div className={`flex flex-wrap items-center justify-between gap-3 border-b px-3 ${line}`}>
          <div role="tablist" aria-label="What to show" className="flex gap-1">
            {[['accounts', 'Accounts'], ['sign-ins', 'Sign-in activity']].map(([id, name]) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => go({ tab: id, q: id === 'accounts' ? q : '' })}
                className={`border-b-2 px-3 py-3.5 text-sm font-bold transition ${tab === id ? 'border-navy dark:border-white' : 'border-transparent text-mortar hover:text-navy dark:text-white/55 dark:hover:text-white'}`}>
                {name}
              </button>
            ))}
          </div>
          {tab === 'accounts' && (
            <form onSubmit={search} role="search" className="flex items-center gap-2 py-2 pr-2">
              <div className="relative">
                <Icon n="search" className={`pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 ${muted}`} />
                <input value={typed} onChange={(e) => setTyped(e.target.value)} maxLength={80} aria-label="Search accounts by name, email or phone"
                  placeholder="Name, email or phone" className={`${input} w-56 py-2 pl-9`} />
              </div>
              <button type="submit" className={btnGhostSm}>Search</button>
              {q && <button type="button" onClick={clear} className={btnGhostSm}>Clear</button>}
            </form>
          )}
        </div>

        {tab === 'accounts' ? <AccountList q={q} /> : <SignInList />}
      </div>

      <p className={`mt-4 max-w-3xl text-xs ${muted}`}>
        A green dot means the person has a session that hasn’t expired, not that they are on the site this minute.
        Sign-ins are recorded from 22 December 2026. The place and device of a sign-in are not recorded.
      </p>
    </>
  )
}