import { Navigate, Route, Routes } from 'react-router-dom'
import Shell from './components/layout/Shell'
import SignInPage from './pages/SignInPage'
import DashboardPage from './pages/DashboardPage'
import ApplicationsPage from './pages/ApplicationsPage'
import ApplicationDetailPage from './pages/ApplicationDetailPage'
import EventsPage from './pages/EventsPage'
import EventReviewPage from './pages/EventReviewPage'
import AccountsPage from './pages/AccountsPage'
import AuditPage from './pages/AuditPage'
import PlannedPage from './pages/PlannedPage'
import useSession from './hooks/useSession'
import useTheme from './hooks/useTheme'
import { MODULES, can } from './data/nav'

// Modules that have a real screen. Every other module shows its honest "planned" page.
const PAGES = {
  dashboard: DashboardPage,
  applications: ApplicationsPage,
  events: EventsPage,
  accounts: AccountsPage,
  audit: AuditPage,
}

export default function App() {
  const { theme, toggleTheme } = useTheme()
  const { session } = useSession()

  // Not signed in: there is only one screen.
  if (!session) return <SignInPage theme={theme} toggle={toggleTheme} />

  // Only the modules this role may open get a route at all.
  const allowed = MODULES.filter((m) => can(session.role, m))
  const has = (id) => allowed.some((m) => m.id === id)

  return (
    <Routes>
      <Route element={<Shell theme={theme} toggle={toggleTheme} />}>
        {allowed.map((m) => {
          const Page = PAGES[m.id]
          const element = Page ? <Page /> : <PlannedPage module={m} />
          return m.path === '/' ? <Route key={m.id} index element={element} /> : <Route key={m.id} path={m.path} element={element} />
        })}
        {has('applications') && <Route path="/applications/:ref" element={<ApplicationDetailPage />} />}
        {has('events') && <Route path="/events/:slug" element={<EventReviewPage />} />}
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}