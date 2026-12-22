// Staff roles. The server enforces them on every request; here they only decide
// which menu items and screens to offer.
export const ROLES = {
  owner: 'Owner',
  admin: 'Administrator',
  compliance: 'Compliance officer',
  events: 'Event reviewer',
  finance: 'Finance',
  support: 'Customer support',
  auditor: 'Auditor',
}
// What an ACCOUNT's role is called (accounts can also be plain customers).
export const ACCOUNT_ROLE = { customer: 'Customer', ...ROLES }

// What each role may do, in one line. Shown to Owners when they hand out roles.
export const ROLE_HELP = {
  owner: 'Everything, including staff and roles',
  admin: 'Applications, events and customer accounts',
  compliance: 'Reviews and decides organizer applications',
  events: 'Reviews and decides events',
  finance: 'Payments, payouts and refunds (when built)',
  support: 'Looks up customer accounts',
  auditor: 'Reads applications, events, accounts and the audit log. Decides nothing',
}

const EVERYONE = Object.keys(ROLES)

export const GROUPS = ['Overview', 'Review', 'Operations', 'Platform', 'Oversight']

// Every module of the back office. live: true = connected to the real API.
// roles = who may open it (the owner may open everything).
export const MODULES = [
  { id: 'dashboard', path: '/', label: 'Dashboard', icon: 'chart', group: 'Overview', live: true, roles: EVERYONE },

  { id: 'applications', path: '/applications', label: 'Organizer applications', icon: 'file', group: 'Review', live: true, roles: ['admin', 'compliance', 'auditor'] },
  { id: 'organizers', path: '/organizers', label: 'Organizers', icon: 'building', group: 'Review', roles: ['admin', 'compliance'],
    summary: 'Every approved organizer and their standing with BillEvents.',
    will: ['Show status, risk level and licence expiry for each organizer', 'Suspend an organizer or ask them to verify again', 'Hold payouts when bank details change, until they are checked'],
    needs: 'The organizers table, which is created when an application is approved.' },
  { id: 'events', path: '/events', label: 'Events', icon: 'calendar', group: 'Review', live: true, roles: ['admin', 'events', 'auditor'] },

  { id: 'orders', path: '/orders', label: 'Orders and tickets', icon: 'ticket', group: 'Operations', roles: ['admin', 'support'],
    summary: 'Find any order or ticket when a customer asks for help.',
    will: ['Search by order reference, ticket code, phone or email', 'Void or reissue a ticket', 'Show the check-in history of a ticket'],
    needs: 'Checkout and orders stored on the server.' },
  { id: 'refunds', path: '/refunds', label: 'Refunds and disputes', icon: 'refresh', group: 'Operations', roles: ['admin', 'finance', 'support'],
    summary: 'Money going back to customers, handled by the refund policy.',
    will: ['Process a refund for an order or a cancelled event', 'Track each dispute until it is closed'],
    needs: 'BillPay payments, and a refund policy agreed by the business.' },
  { id: 'payments', path: '/payments', label: 'Payments and settlements', icon: 'wallet', group: 'Operations', roles: ['admin', 'finance'],
    summary: 'What customers paid, what organizers are owed, what BillEvents earned.',
    will: ['Show the amount owed to each organizer', 'Record payouts and fees earned', 'Reconcile our records with BillPay'],
    needs: 'BillPay payment and settlement integration.' },
  { id: 'gate', path: '/gate', label: 'Gate access', icon: 'scan', group: 'Operations', roles: ['admin'],
    summary: 'Who may scan tickets at which event.',
    will: ['Assign gate staff to an event', 'Show live check-in numbers during an event'],
    needs: 'Signed QR tickets and gate checks on the server.' },

  { id: 'configuration', path: '/configuration', label: 'Configuration', icon: 'settings', group: 'Platform', roles: ['admin'],
    summary: 'The rules of the platform, changed here instead of in code.',
    will: ['Set service fees, ticket limits and checkout hold time', 'Edit the documents each organizer type must provide', 'Manage categories and cities'],
    needs: 'Configuration tables. Today these rules live in the API’s code.' },
  { id: 'content', path: '/content', label: 'Content', icon: 'star', group: 'Platform', roles: ['admin'],
    summary: 'What the public website highlights.',
    will: ['Choose banners and collections', 'Edit help pages'],
    needs: 'Content tables. Featuring an event already works from its review page.' },
  { id: 'notifications', path: '/notifications', label: 'Notifications', icon: 'bell', group: 'Platform', roles: ['admin'],
    summary: 'The messages BillEvents sends, in four languages.',
    will: ['Edit SMS, email and in-app templates', 'See what was sent, and what failed'],
    needs: 'The notifications service and its background queue.' },

  { id: 'accounts', path: '/accounts', label: 'Accounts', icon: 'user', group: 'Oversight', live: true, roles: ['admin', 'support', 'auditor'] },
  { id: 'reports', path: '/reports', label: 'Reports', icon: 'download', group: 'Oversight', roles: ['admin', 'finance', 'auditor'],
    summary: 'Numbers for the business, with export.',
    will: ['Report on sales, payouts, onboarding and event performance', 'Export any report'],
    needs: 'Real orders and payments.' },
  { id: 'audit', path: '/audit', label: 'Audit log', icon: 'shield', group: 'Oversight', live: true, roles: ['admin', 'compliance', 'auditor'] },
  { id: 'staff', path: '/staff', label: 'Staff and roles', icon: 'lock', group: 'Oversight', live: true, roles: [] }, // Owner only
]

export const moduleById = (id) => MODULES.find((m) => m.id === id)
export const can = (role, module) => !!module && (role === 'owner' || module.roles.includes(role))