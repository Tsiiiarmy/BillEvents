// Categories: id is what the server stores, name is what people read.
export const CATEGORIES = [
  { id: 'music', name: 'Music', icon: 'music' },
  { id: 'festivals', name: 'Festivals', icon: 'flag' },
  { id: 'shows', name: 'Shows', icon: 'mic' },
  { id: 'exhibitions', name: 'Exhibitions', icon: 'frame' },
  { id: 'outdoor', name: 'Outdoor', icon: 'mountain' },
  { id: 'comedy', name: 'Comedy', icon: 'smile' },
  { id: 'arts_culture', name: 'Arts & Culture', icon: 'palette' },
  { id: 'food_drink', name: 'Food & Drink', icon: 'fork' },
]
export const categoryById = (id) => CATEGORIES.find((c) => c.id === id) ?? { id, name: '', icon: 'calendar' }
export const categoryByName = (name) => CATEGORIES.find((c) => c.name === name)

// Always an icon AND a word, never colour alone.
export const EVENT_STATUS = {
  draft: { label: 'Draft', icon: 'file', tone: 'neutral', text: 'Only you can see this event. Submit it when it’s ready.' },
  pending_review: { label: 'In review', icon: 'clock', tone: 'amber', text: 'The BillEvents team is reviewing this event. You can’t edit it until they decide.' },
  changes_required: { label: 'Changes required', icon: 'alert', tone: 'orange', text: 'Fix what the team asked for, then submit it again.' },
  rejected: { label: 'Not approved', icon: 'x', tone: 'red', text: 'This event was not approved and can’t be published.' },
  approved: { label: 'Approved', icon: 'check', tone: 'blue', text: 'Approved. Publish it when you want customers to see it.' },
  published: { label: 'Live', icon: 'globe', tone: 'green', text: 'Customers can see this event on BillEvents.' },
  sold_out: { label: 'Sold out', icon: 'ticket', tone: 'neutral', text: 'Every ticket is sold. The event is still shown to customers.' },
  ended: { label: 'Ended', icon: 'minus', tone: 'neutral', text: 'This event has taken place.' },
}
export const TONE = {
  neutral: 'bg-navy/10 text-navy dark:bg-white/15 dark:text-white',
  amber: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200',
  orange: 'bg-orange-100 text-orange-900 dark:bg-orange-400/20 dark:text-orange-200',
  red: 'bg-red-100 text-red-900 dark:bg-red-400/20 dark:text-red-200',
  blue: 'bg-sky-100 text-sky-900 dark:bg-sky-400/20 dark:text-sky-200',
  green: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200',
}

export const MAX_TICKETS = 10
export const AGES = [
  { value: 0, label: 'All ages' },
  { value: 18, label: '18 and over' },
  { value: 21, label: '21 and over' },
]

export const MIN_DESCRIPTION = 50
export const MAX_PHOTOS = 6
export const PHOTO_MAX_MB = 5
export const PHOTO_TYPES = ['image/jpeg', 'image/png']

export const EMPTY_TICKET = { name: '', price: '', quantity: '', note: '' }
export const EMPTY_EVENT = {
  title: '', category: '', description: '', venue: '', city: '',
  date: '', time: '', endDate: '', endTime: '',
  minAge: 'All ages', videoLink: '',
  tickets: [{ name: 'Regular', price: '', quantity: '', note: 'General admission' }],
}