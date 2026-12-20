import { useEffect, useState } from 'react'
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
const thinScroll = '[scrollbar-width:thin] [scrollbar-color:rgba(255,255,255,0.25)_transparent]'

export default function Shell({ theme, toggle }) {
  const { session, signOut } = useSession()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false) // the menu drawer on phones
  const [query, setQuery] = useState('')
  const [badRef, setBadRef] = useState(false)
  const stats = useLoad((o) => getStats(o), [pathname]) // fresh counts on every page change
  const pending = stats.data?.applications?.pending ?? 0
  const current = MODULES.find((m) => (m.path === '/' ? pathname === '/' : pathname.startsWith(m.path)))

  useEffect(() => { setOpen(false) }, [pathname])
  useEffect(() => {
    const onKey = (e) => { if (e.key === 'Escape') setOpen(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  // Jump straight to an application: "APP-7KQ2MX" or just "7KQ2MX".
  const find = (e) => {
    e.preventDefault()
    let ref = query.trim().toUpperCase()
    if (ref && !ref.startsWith('APP-')) ref = `APP-${ref}`
    if (!REF.test(ref)) return setBadRef(true)
    setQuery('')
    navigate(`/applications/${ref}`)
  }

  return (
    <div className="min-h-screen bg-mist font-heading antialiased dark:bg-navy-3">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-sm focus:font-bold focus:text-navy">Skip to content</a>

      {open && <button type="button" aria-label="Close menu" onClick={() => setOpen(false)} className="fixed inset-0 z-30 bg-navy/50 lg:hidden" />}

      <aside id="sidebar" className={`fixed inset-y-0 left-0 z-40 flex w-64 flex-col bg-navy text-white transition-transform duration-200 motion-reduce:transition-none lg:visible lg:translate-x-0 dark:border-r dark:border-white/10 dark:bg-navy-2 ${open ? 'translate-x-0' : 'invisible -translate-x-full'}`}>
        <div className="flex h-16 shrink-0 items-center justify-between border-b border-white/10 px-5">
          <NavLink to="/" aria-label="Back office home"><Logo theme="dark" className="h-7" /></NavLink>
          <span className="rounded-md bg-white/10 px-2 py-0.5 text-[11px] font-bold text-white/80">Staff</span>
        </div>

        <nav aria-label="Back office" className={`min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-3 py-4 ${thinScroll}`}>
          {GROUPS.map((group) => {
            const items = MODULES.filter((m) => m.group === group && can(session.role, m))
            if (!items.length) return null
            return (
              <div key={group} className="mb-6 last:mb-0">
                <p className="px-3 text-[11px] font-bold text-white/40">{group}</p>
                <ul className="mt-2 space-y-0.5">
                  {items.map((m) => (
                    <li key={m.id}>
                      <NavLink to={m.path} end={m.path === '/'}
                        className={({ isActive }) => `flex min-w-0 items-center gap-3 rounded-[10px] px-3 py-2 text-sm font-medium transition ${
                          isActive ? 'bg-white font-bold text-navy shadow-sm'
                          : m.live ? 'text-white/80 hover:bg-white/10 hover:text-white'
                          : 'text-white/50 hover:bg-white/10 hover:text-white'}`}>
                        <Icon n={m.icon} className="h-[18px] w-[18px] shrink-0" />
                        <span className="min-w-0 flex-1 truncate">{m.label}</span>
                        {m.id === 'applications' && pending > 0 && (
                          <span className="shrink-0 rounded-md bg-aqua px-1.5 py-0.5 text-[11px] font-bold tabular-nums text-navy">{pending}<span className="sr-only"> waiting</span></span>
                        )}
                        {!m.live && <span className="h-1.5 w-1.5 shrink-0 rounded-full border border-current opacity-60"><span className="sr-only">planned</span></span>}
                      </NavLink>
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        </nav>

        <p className="flex shrink-0 items-center gap-2 px-6 pb-3 text-[11px] text-white/40">
          <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full border border-current" />Planned, not connected yet
        </p>
        <div className="flex shrink-0 items-center gap-3 border-t border-white/10 px-4 py-3">
          <span aria-hidden="true" className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-aqua text-xs font-bold text-navy">{initials(session.name)}</span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-bold">{session.name}</p>
            <p className="truncate text-xs text-white/55">{ROLES[session.role]}</p>
          </div>
          <button type="button" onClick={signOut} aria-label="Sign out" title="Sign out" className="rounded-lg p-2 text-white/70 transition hover:bg-white/10 hover:text-white">
            <Icon n="logout" className="h-[18px] w-[18px]" />
          </button>
        </div>
      </aside>

      <div className="lg:pl-64">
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

          <div className="flex items-center gap-3">
            <form onSubmit={find} role="search" className="relative hidden md:block">
              <Icon n="search" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-mortar dark:text-white/50" />
              <input value={query} onChange={(e) => { setQuery(e.target.value); setBadRef(false) }}
                aria-label="Find an application by reference" aria-invalid={badRef} placeholder="Find by reference, APP-7KQ2MX"
                className={`w-64 rounded-[10px] border bg-mist/60 py-2 pl-9 pr-3 text-sm outline-none transition placeholder:text-mortar/70 focus:bg-white focus:ring-2 dark:bg-navy-3 dark:placeholder:text-white/40 ${badRef ? 'border-red-500 focus:ring-red-500/20' : 'border-navy/10 focus:border-navy focus:ring-navy/15 dark:border-white/15 dark:focus:border-white dark:focus:ring-white/20'}`} />
              {badRef && <p role="alert" className="absolute left-0 top-full mt-1 rounded-md bg-red-600 px-2 py-1 text-xs font-bold text-white">That is not an application reference.</p>}
            </form>
            {import.meta.env.DEV && <span className="hidden rounded-md bg-amber-100 px-2 py-1 text-xs font-bold text-amber-900 xl:inline dark:bg-amber-400/20 dark:text-amber-200">Development data</span>}
            <ThemeToggle theme={theme} toggle={toggle} />
          </div>
        </header>

        <main id="main" className="mx-auto w-full max-w-7xl px-5 py-8 lg:px-10 lg:py-10">
          <Outlet context={{ stats: stats.data, refreshStats: stats.reload }} />
        </main>
      </div>
    </div>
  )
}