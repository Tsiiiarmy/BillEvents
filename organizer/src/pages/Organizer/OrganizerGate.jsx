import { Navigate } from 'react-router-dom'
import useAuth from '../../hooks/useAuth'
import useOrganizer from '../../hooks/useOrganizer'
import { STATUS_ROUTE } from '../../data/organizer'

// Sends each visitor to the right place for where they stand.
// It waits for the server's answer first, so nobody is bounced to the wrong page.
export default function OrganizerGate() {
  const { user, ready: authReady } = useAuth()
  const { status, ready } = useOrganizer()

  if (!authReady || (user && !ready)) {
    return <div role="status" aria-label="Loading" className="min-h-screen bg-mist dark:bg-navy-3" />
  }
  return <Navigate to={STATUS_ROUTE[user ? status : 'none'] ?? STATUS_ROUTE.none} replace />
}