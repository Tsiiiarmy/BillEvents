import { Fragment, useEffect, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { Logo } from '../common/Brand'
import { Icon } from '../common/Icon'
import { ThemeToggle } from '../common/ThemeToggle'
import useSession from '../../hooks/useSession'
import useLoad from '../../hooks/useLoad'
import { getStats } from '../../api/staff'
import { GROUPS, MODULES, ROLES, can } from '../../data/nav'
import { initials } from '../../utils/format'

const REF = /^APP-[2-9A-HJ-NP-Z]{6}$/
const thinScroll = '[scrollbar-width:thin] [scrollbar-color:rgba(255,255,255,0.22)_transparent]'
const iconBtn = 'grid h-10 w-10 place-items-center rounded-full transition hover:bg-navy/10 dark:hover:bg-white/10'

// Layout preferences (not secrets), remembered on this device.
const RAIL_KEY = 'billevents-backoffice-rail'
const GROUPS_KEY = 'billevents-backoffice-closed-groups'
const load = (key, fallback) => {
  try { return JSON.parse(localStorage.getItem(key)) ?? fallback } catch { return fallback }
}
const save = (key, value) => {
  try { localStorage.setItem(key, JSON.stringify(value)) } catch { /* storage unavailable */ }
}

export default function Shell({ theme, toggle }) {
  const { session, signOut } = useSession()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)                       // the menu drawer on phones
  const [rail, setRail] = useState(() => load(RAIL_KEY, false)) // minimized to icons (desktop only)
  const [closed, setClosed] = useState(() => load(GROUPS_KEY, [])) // folded groups
  const [refresh, setRefresh] = useState(0)
  const [query, setQuery] = useState('')
  const [badRef, setBadRef] = useState(false)
  const stats = useLoad((o) => getStats(o), [pathname]) // fresh counts on every page change
  const pending = stats.data?.applications?.pending ?? 0
  const current = MODULES.find((m) => (m.path === '/' ? pathname === '/' : pathname.startsWith(m.path)))

  useEffect(() => { save(RAIL_KEY, rail) }, [rail])
  useEffect(() => { save(GROUPS_KEY, closed) }, [closed])
  useEffect(() => { setOpen(false) }, [pathname])
  useEffect(() => {
    const onKey = (e) => { if (e.key === 'Escape') setOpen(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const toggleGroup = (g) => setClosed((c) => (c.includes(g) ? c.filter((x) => x !== g) : [...c, g]))

  // Changing the key below rebuilds the open page, so everything on it is fetched again.
  const refreshAll = () => { setRefresh((n) => n + 1); stats.reload() }

  // Jump straight to an application: "APP-7KQ2MX" or just "7KQ2MX".
  const find = (e) => {
    e.preventDefault()
    let ref = query.trim().toUpperCase()
    if (ref && !ref.startsWith('APP-')) ref = `APP-${ref}`
    if (!REF.test(ref)) return setBadRef(true)
    setQuery('')
    navigate(`/applications/${ref}`)
  }

  // "lg:" classes only apply on desktop, so the phone drawer always shows the full menu.
  const whenRail = (classes) => (rail ? classes : '')

  return (
    <div className="min-h-screen bg-mist font-heading antialiased dark:bg-navy-3">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-sm focus:font-bold focus:text-navy">Skip to content</a>

      {open && <button type="button" aria-label="Close menu" onClick={() => setOpen(false)} className="fixed inset-0 z-30 bg-navy/50 lg:hidden" />}

      <aside id="sidebar" className={`fixed inset-y-0 left-0 z-40 flex w-[17rem] flex-col bg-navy text-white transition-[width,transform] duration-200 motion-reduce:transition-none lg:visible lg:translate-x-0 dark:border-r dark:border-white/10 dark:bg-navy-2 ${whenRail('lg:w-[4.5rem]')} ${open ? 'translate-x-0' : 'invisible -translate-x-full'}`}>
        <div className={`flex h-16 shrink-0 items-center justify-between border-b border-white/10 px-5 ${whenRail('lg:justify-center lg:px-0')}`}>
          <NavLink to="/" aria-label="Back office home" className={whenRail('lg:hidden')}><Logo theme="dark" className="h-7" /></NavLink>
          <button type="button" onClick={() => setRail(!rail)} aria-pressed={rail}
            aria-label={rail ? 'Expand the menu' : 'Minimize the menu'} title={rail ? 'Expand the menu' : 'Minimize the menu'}
            className="hidden rounded-lg p-2 text-white/70 transition hover:bg-white/10 hover:text-white lg:block">
            <Icon n="arrowleft" className={`h-[18px] w-[18px] transition-transform ${rail ? 'rotate-180' : ''}`} />
          </button>
        </div>

        <nav aria-label="Back office" className={`min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-3 py-4 ${thinScroll}`}>
          {GROUPS.map((group, i) => {
            const items = MODULES.filter((m) => m.group === group && can(session.role, m))
            if (!items.length) return null
            const folded = closed.includes(group)
            return (
              <div key={group} className="mb-4 last:mb-0">
                <button type="button" onClick={() => toggleGroup(group)} aria-expanded={!folded}
                  className={`flex w-full items-center gap-2 rounded-md px-3 py-1 text-xs font-medium text-white/45 transition hover:text-white ${whenRail('lg:hidden')}`}>
                  <span className="flex-1 text-left">{group}</span>
                  {folded && group === 'Review' && pending > 0 && <span className="rounded-md bg-aqua px-1.5 py-0.5 text-[11px] font-bold tabular-nums text-navy">{pending}</span>}
                  <Icon n="chevron" className={`h-3.5 w-3.5 transition-transform ${folded ? '-rotate-90' : ''}`} />
                </button>
                {rail && i > 0 && <div aria-hidden="true" className="mx-3 mb-3 hidden border-t border-white/10 lg:block" />}

                <ul className={`mt-1 space-y-0.5 ${folded ? (rail ? 'hidden lg:block' : 'hidden') : ''}`}>
                  {items.map((m) => (
                    <li key={m.id}>
                      <NavLink to={m.path} end={m.path === '/'} title={rail ? m.label : m.live ? undefined : `${m.label} (planned)`}
                        className={({ isActive }) => `relative flex min-w-0 items-center gap-3 rounded-[10px] px-3 py-2 text-sm transition ${whenRail('lg:justify-center lg:px-0 lg:py-2.5')} ${
                          isActive ? 'bg-white/15 font-bold text-white shadow-[inset_3px_0_0_var(--color-aqua)]'
                          : m.live ? 'font-medium text-white/85 hover:bg-white/10 hover:text-white'
                          : 'font-medium text-white/55 hover:bg-white/10 hover:text-white'}`}>
                        <Icon n={m.icon} className="h-[18px] w-[18px] shrink-0" />
                        <span className={`min-w-0 flex-1 truncate ${whenRail('lg:sr-only')}`}>{m.label}{!m.live && <span className="sr-only"> (planned)</span>}</span>
                        {m.id === 'applications' && pending > 0 && (
                          <span className={`shrink-0 rounded-md bg-aqua px-1.5 py-0.5 text-[11px] font-bold tabular-nums text-navy ${whenRail('lg:absolute lg:right-1.5 lg:top-1 lg:px-1 lg:py-0 lg:text-[10px]')}`}>{pending}<span className="sr-only"> waiting</span></span>
                        )}
                      </NavLink>
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        </nav>

        <div className={`flex shrink-0 items-center gap-3 border-t border-white/10 px-4 py-3 ${whenRail('lg:justify-center lg:px-0')}`}>
          <span title={rail ? session.name : undefined} className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-aqua text-xs font-bold text-navy">{initials(session.name)}</span>
          <div className={`min-w-0 flex-1 ${whenRail('lg:hidden')}`}>
            <p className="truncate text-sm font-bold">{session.name}</p>
            <p className="truncate text-xs text-white/55">{ROLES[session.role]}</p>
          </div>
          <button type="button" onClick={signOut} aria-label="Sign out" title="Sign out" className={`rounded-lg p-2 text-white/70 transition hover:bg-white/10 hover:text-white ${whenRail('lg:hidden')}`}>
            <Icon n="logout" className="h-[18px] w-[18px]" />
          </button>
        </div>
      </aside>

      <div className={`transition-[padding] duration-200 motion-reduce:transition-none ${rail ? 'lg:pl-[4.5rem]' : 'lg:pl-[17rem]'}`}>
        <header className="sticky top-0 z-20 flex h-16 items-center justify-between gap-4 border-b border-navy/10 bg-white/90 px-5 backdrop-blur lg:px-10 dark:border-white/10 dark:bg-navy-2/90">
          <div className="flex min-w-0 items-center gap-3">
            <button type="button" onClick={() => setOpen(true)} aria-label="Open menu" aria-expanded={open} aria-controls="sidebar" className="rounded-lg p-2 transition hover:bg-navy/10 lg:hidden dark:hover:bg-white/10">
              <Icon n="menu" className="h-5 w-5" />
            </button>
            <p className="truncate text-sm">
              <span className="hidden text-mortar sm:inline dark:text-white/55">Back office / </span>
              <span className="font-bold">{current?.label ?? 'Not found'}</span>
            </p>
          </div>

          <div className="flex items-center gap-2">
            <form onSubmit={find} role="search" className="relative mr-1 hidden md:block">
              <Icon n="search" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-mortar dark:text-white/50" />
              <input value={query} onChange={(e) => { setQuery(e.target.value); setBadRef(false) }}
                aria-label="Find an application by reference" aria-invalid={badRef} placeholder="Find by reference, APP-7KQ2MX"
                className={`w-64 rounded-[10px] border bg-mist/60 py-2 pl-9 pr-3 text-sm outline-none transition placeholder:text-mortar/70 focus:bg-white focus:ring-2 dark:bg-navy-3 dark:placeholder:text-white/40 ${badRef ? 'border-red-500 focus:ring-red-500/20' : 'border-navy/10 focus:border-navy focus:ring-navy/15 dark:border-white/15 dark:focus:border-white dark:focus:ring-white/20'}`} />
              {badRef && <p role="alert" className="absolute left-0 top-full mt-1 rounded-md bg-red-600 px-2 py-1 text-xs font-bold text-white">That is not an application reference.</p>}
            </form>
            {import.meta.env.DEV && <span className="mr-1 hidden rounded-md bg-amber-100 px-2 py-1 text-xs font-bold text-amber-900 xl:inline dark:bg-amber-400/20 dark:text-amber-200">Development data</span>}
            <button type="button" onClick={refreshAll} aria-label="Refresh this page" title="Refresh this page" className={iconBtn}>
              <Icon n="refresh" className={`h-[18px] w-[18px] ${stats.loading ? 'animate-spin motion-reduce:animate-none' : ''}`} />
            </button>
            <ThemeToggle theme={theme} toggle={toggle} />
          </div>

          {stats.loading && <span aria-hidden="true" className="absolute inset-x-0 -bottom-px h-0.5 animate-pulse bg-aqua" />}
        </header>

        <main id="main" className="mx-auto w-full max-w-7xl px-5 py-8 lg:px-10 lg:py-10">
          <Fragment key={refresh}>
            <Outlet context={{ stats: stats.data, refreshStats: stats.reload }} />
          </Fragment>
        </main>
      </div>
    </div>
  )
}