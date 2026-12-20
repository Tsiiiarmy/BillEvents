const DAY = { day: 'numeric', month: 'short', year: 'numeric' }

export const fmtDate = (iso) => (iso ? new Date(iso).toLocaleDateString('en-GB', DAY) : '')
export const fmtDateTime = (iso) =>
  iso ? new Date(iso).toLocaleString('en-GB', { ...DAY, hour: '2-digit', minute: '2-digit' }) : ''

// How long ago: "12 min", "5 hours", "3 days".
export function since(iso) {
  const min = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 60000))
  if (min < 1) return 'just now'
  if (min < 60) return `${min} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} ${h === 1 ? 'hour' : 'hours'}`
  const d = Math.floor(h / 24)
  return `${d} ${d === 1 ? 'day' : 'days'}`
}

export const initials = (name = '') => name.trim().split(/\s+/).slice(0, 2).map((w) => w[0]?.toUpperCase() ?? '').join('')
// 35000 santim → "350 ETB". The server counts in santim; people read birr.
export const etb = (santim) => (santim === 0 ? 'Free' : `${(santim / 100).toLocaleString('en-US')} ETB`)