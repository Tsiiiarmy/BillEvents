import { useEffect, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { Logo } from '../common/Brand'
import { Icon } from '../common/Icon'
import { ThemeToggle } from '../common/ThemeToggle'
import useSession from '../../hooks/useSession'
import useLoad from '../../hooks/useLoad'
import { getStats } from '../../api/staff'
import { GROUPS, MODULES, ROLES, can } from '../../data/nav'

export default function Shell({ theme, toggle }) {
  const { session, signOut } = useSession()
  const { pathname } = useLocation()
  const [open, setOpen] = useState(false) // the menu drawer on phones
  const stats = useLoad((o) => getStats(o), [pathname]) // fresh counts on every page change
  const pending = stats.data?.applications?.pending ?? 0
  const current = MODULES.find((m) => (m.path === '/' ? pathname === '/' : pathname.startsWith(m.path)))

  useEffect(() => { setOpen(false) }, [pathname])
  useEffect(() => {
    const onKey = (e) => { if (e.key === 'Escape') setOpen(false) }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <div className="min-h-screen bg-mist dark:bg-navy-3">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-sm focus:font-bold focus:text-navy">Skip to content</a>

      {open && <button type="button" aria-label="Close menu" onClick={() => setOpen(false)} className="fixed inset-0 z-30 bg-navy/50 lg:hidden" />}

      <aside id="sidebar" className={`fixed inset-y-0 left-0 z-40 flex w-64 flex-col bg-navy text-white transition-transform duration-200 motion-reduce:transition-none lg:visible lg:translate-x-0 dark:border-r dark:border-white/10 dark:bg-navy-2 ${open ? 'translate-x-0' : 'invisible -translate-x-full'}`}>
        <div className="flex h-16 shrink-0 items-center justify-between px-5">
          <NavLink to="/" aria-label="Back office home"><Logo theme="dark" className="h-7" /></NavLink>
          <span className="rounded-md border border-white/20 px-2 py-0.5 text-[11px] font-bold text-white/70">Staff</span>
        </div>

        <nav aria-label="Back office" className="flex-1 overflow-y-auto px-3 pb-4">
          {GROUPS.map((group) => {
            const items = MODULES.filter((m) => m.group === group && can(session.role, m))
            if (!items.length) return null
            return (
              <div key={group} className="mt-5 first:mt-1">
                <p className="px-3 text-xs font-bold text-white/40">{group}</p>
                <ul className="mt-1.5 grid gap-0.5">
                  {items.map((m) => (
                    <li key={m.id}>
                      <NavLink to={m.path} end={m.path === '/'}
                        className={({ isActive }) => `relative flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition ${isActive ? 'bg-white/10 text-white' : 'text-white/70 hover:bg-white/5 hover:text-white'}`}>
                        {({ isActive }) => (<>
                          {isActive && <span aria-hidden="true" className="absolute inset-y-2 left-0 w-0.5 rounded-full bg-aqua" />}
                          <Icon n={m.icon} className="h-[18px] w-[18px] shrink-0" />
                          <span className="flex-1 truncate">{m.label}</span>
                          {m.id === 'applications' && pending > 0 && (
                            <span className="rounded-full bg-aqua px-2 py-0.5 text-[11px] font-bold tabular-nums text-navy">{pending}<span className="sr-only"> waiting</span></span>
                          )}
                          {!m.live && <span className="text-[11px] text-white/35">planned</span>}
                        </>)}
                      </NavLink>
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        </nav>

        <div className="shrink-0 border-t border-white/10 p-3">
          <div className="flex items-center gap-3 px-2 py-1.5">
            <span aria-hidden="true" className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-white/10 text-sm font-bold">{session.name.slice(0, 1).toUpperCase()}</span>
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-bold">{session.name}</p>
              <p className="truncate text-xs text-white/55">{ROLES[session.role]}</p>
            </div>
            <button type="button" onClick={signOut} aria-label="Sign out" title="Sign out" className="rounded-lg p-2 text-white/70 transition hover:bg-white/10 hover:text-white">
              <Icon n="logout" className="h-[18px] w-[18px]" />
            </button>
          </div>
        </div>
      </aside>

      <div className="lg:pl-64">
        <header className="sticky top-0 z-20 flex h-16 items-center justify-between gap-3 border-b border-navy/10 bg-mist/90 px-5 backdrop-blur sm:px-8 dark:border-white/10 dark:bg-navy-3/90">
          <div className="flex min-w-0 items-center gap-3">
            <button type="button" onClick={() => setOpen(true)} aria-label="Open menu" aria-expanded={open} aria-controls="sidebar" className="rounded-lg p-2 transition hover:bg-navy/10 lg:hidden dark:hover:bg-white/10">
              <Icon n="menu" className="h-5 w-5" />
            </button>
            <p className="truncate text-sm font-bold">{current?.label ?? 'Back office'}</p>
          </div>
          <div className="flex items-center gap-3">
            {import.meta.env.DEV && <span className="hidden rounded-full border border-navy/15 px-3 py-1 text-xs font-bold sm:inline dark:border-white/20">Development data</span>}
            <ThemeToggle theme={theme} toggle={toggle} />
          </div>
        </header>

        <main id="main" className="mx-auto w-full max-w-6xl px-5 py-8 sm:px-8">
          <Outlet context={{ stats: stats.data, refreshStats: stats.reload }} />
        </main>
      </div>
    </div>
  )
}