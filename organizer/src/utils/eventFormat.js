const pad = (n) => String(n).padStart(2, '0')

/** "Fri, 15 Jan 2027, 6:00 pm" in the visitor's own time zone. */
export const fmtWhen = (iso) =>
  iso
    ? new Date(iso).toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true })
    : ''

/** 35000 santim → "ETB 350". The server counts in santim; people read birr. */
export const etb = (santim) => (santim === 0 ? 'Free' : `ETB ${(santim / 100).toLocaleString('en-US')}`)

/** Server time → the two values a date input and a time input need. */
export function toLocalParts(iso) {
  const d = new Date(iso)
  return {
    date: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`,
    time: `${pad(d.getHours())}:${pad(d.getMinutes())}`,
  }
}