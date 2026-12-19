// Status is always an icon AND a word, never colour alone.
export const STATUS = {
  pending: { label: 'Under review', icon: 'clock', tone: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200' },
  changes_required: { label: 'Changes required', icon: 'file', tone: 'bg-orange-100 text-orange-900 dark:bg-orange-400/20 dark:text-orange-200' },
  approved: { label: 'Approved', icon: 'check', tone: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200' },
  rejected: { label: 'Not approved', icon: 'x', tone: 'bg-red-100 text-red-900 dark:bg-red-400/20 dark:text-red-200' },
}
export const STATUS_ORDER = ['pending', 'changes_required', 'approved', 'rejected']

const ORG_TYPE = {
  individual: 'Individual',
  sole_proprietor: 'Licensed business',
  company: 'Company',
  ngo: 'NGO or association',
  government: 'Government body',
  billpay_merchant: 'BillPay merchant',
}

// "concerts_music" → "Concerts music". A fallback for ids we have no label for yet.
export const humanize = (id = '') => {
  const s = String(id).replace(/_/g, ' ').trim()
  return s ? s[0].toUpperCase() + s.slice(1) : ''
}
export const orgType = (id) => ORG_TYPE[id] ?? humanize(id)