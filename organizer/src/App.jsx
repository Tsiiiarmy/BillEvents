import { useEffect } from 'react'
import { Routes, Route, Navigate, useLocation } from 'react-router-dom'
import useTheme from './hooks/useTheme'
import useAuth from './hooks/useAuth'
import useOrganizer from './hooks/useOrganizer'

import OrganizerGate from './pages/Organizer/OrganizerGate'
import BecomeOrganizerPage from './pages/Organizer/BecomeOrganizerPage'
import SignInPage from './pages/Organizer/SignInPage'
import RegisterPage from './pages/Organizer/RegisterPage'
import SubmittedPage from './pages/Organizer/SubmittedPage'
import StatusPage from './pages/Organizer/StatusPage'
import DashboardPage from './pages/Organizer/DashboardPage'
import EventFormPage from './pages/Organizer/EventFormPage'
import EventViewPage from './pages/Organizer/EventViewPage'

// Pages that need an account. Signed out → the sign-in screen, then back to where you were going.
function Account({ children }) {
  const { user, ready } = useAuth()
  const { ready: organizerReady } = useOrganizer()
  const { pathname } = useLocation()

  if (!ready || (user && !organizerReady)) {
    return <div role="status" aria-label="Loading" className="min-h-screen bg-mist dark:bg-navy-3" />
  }
  if (!user) return <Navigate to={`/organizer/signin?next=${encodeURIComponent(pathname)}`} replace />
  return children
}

// A small "who am I" in the corner, with the way out.
function AccountChip() {
  const { user, signOut } = useAuth()
  if (!user) return null
  return (
    <div className="fixed bottom-4 left-4 z-40 flex items-center gap-3 rounded-full border border-navy/10 bg-white py-1.5 pl-4 pr-1.5 text-sm shadow-lg shadow-navy/10 dark:border-white/15 dark:bg-navy-2 dark:shadow-none">
      <span className="max-w-[10rem] truncate font-bold">{user.name}</span>
      <button type="button" onClick={signOut} className="rounded-full bg-navy px-3 py-1.5 text-xs font-bold text-white transition hover:bg-navy/90 dark:bg-white dark:text-navy">
        Sign out
      </button>
    </div>
  )
}

export default function App() {
  const { theme, toggleTheme } = useTheme()
  const { pathname, hash } = useLocation()
  const t = { theme, toggle: toggleTheme }

  useEffect(() => {
    const el = hash && document.getElementById(hash.slice(1))
    if (el) el.scrollIntoView()
    else window.scrollTo({ top: 0, behavior: 'instant' })
  }, [pathname, hash])

  return (
    <>
      <Routes>
        <Route path="/" element={<Navigate to="/organizer" replace />} />
        <Route path="/organizer" element={<OrganizerGate />} />
        <Route path="/organizer/apply" element={<BecomeOrganizerPage {...t} />} />
        <Route path="/organizer/signin" element={<SignInPage {...t} />} />

        <Route path="/organizer/register" element={<Account><RegisterPage {...t} /></Account>} />
        <Route path="/organizer/submitted" element={<Account><SubmittedPage {...t} /></Account>} />
        <Route path="/organizer/status" element={<Account><StatusPage {...t} /></Account>} />
        <Route path="/organizer/dashboard" element={<Account><DashboardPage {...t} /></Account>} />
        <Route path="/organizer/events/new" element={<Account><EventFormPage {...t} /></Account>} />
        <Route path="/organizer/events/:slug" element={<Account><EventViewPage {...t} /></Account>} />
        <Route path="/organizer/events/:slug/edit" element={<Account><EventFormPage {...t} /></Account>} />

        <Route path="*" element={<Navigate to="/organizer" replace />} />
      </Routes>
      <AccountChip />
    </>
  )
}