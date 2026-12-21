// Status is always an icon AND a word, never colour alone.

// ─── Organizer applications ───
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

// ─── Events ───
const neutral = 'bg-navy/5 text-navy dark:bg-white/10 dark:text-white'

export const EVENT_STATUS = {
  pending_review: { label: 'Pending review', icon: 'clock', tone: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200' },
  approved: { label: 'Approved', icon: 'check', tone: 'bg-sky-100 text-sky-900 dark:bg-sky-400/20 dark:text-sky-200' },
  published: { label: 'Published', icon: 'globe', tone: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200' },
  sold_out: { label: 'Sold out', icon: 'ticket', tone: neutral },
  changes_required: { label: 'Changes required', icon: 'file', tone: 'bg-orange-100 text-orange-900 dark:bg-orange-400/20 dark:text-orange-200' },
  rejected: { label: 'Rejected', icon: 'x', tone: 'bg-red-100 text-red-900 dark:bg-red-400/20 dark:text-red-200' },
  draft: { label: 'Draft', icon: 'file', tone: neutral },
  ended: { label: 'Ended', icon: 'minus', tone: neutral },
}
export const EVENT_STATUS_ORDER = Object.keys(EVENT_STATUS)

// How each action reads in an event's history: "<name> <verb> this event".
export const EVENT_ACTION = {
  submit: 'submitted',
  approve: 'approved',
  request_changes: 'asked for changes on',
  reject: 'rejected',
  publish: 'published',
  unpublish: 'unpublished',
  feature: 'featured',
  unfeature: 'removed the featured mark from',
}

const CATEGORY = {
  music: 'Music', festivals: 'Festivals', shows: 'Shows', exhibitions: 'Exhibitions',
  outdoor: 'Outdoor', comedy: 'Comedy', arts_culture: 'Arts & Culture', food_drink: 'Food & Drink',
}
export const category = (id) => CATEGORY[id] ?? humanize(id)