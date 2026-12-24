// How an order's and a ticket's status is shown. Always an icon AND a word, never colour alone.
const TONE = {
  green: 'bg-emerald-100 text-emerald-900 dark:bg-emerald-400/20 dark:text-emerald-200',
  amber: 'bg-amber-100 text-amber-900 dark:bg-amber-400/20 dark:text-amber-200',
  red: 'bg-red-100 text-red-900 dark:bg-red-400/20 dark:text-red-200',
  quiet: 'bg-navy/5 text-mortar dark:bg-white/10 dark:text-white/60',
  navy: 'bg-navy text-white dark:bg-white dark:text-navy',
}

export const ORDER_STATUS = {
  paid: { word: 'Paid', icon: 'check', tone: TONE.green },
  pending: { word: 'Awaiting payment', icon: 'clock', tone: TONE.amber },
  expired: { word: 'Expired', icon: 'minus', tone: TONE.quiet },
  cancelled: { word: 'Cancelled', icon: 'minus', tone: TONE.quiet },
  failed: { word: 'Payment failed', icon: 'alert', tone: TONE.red },
}

export const TICKET_STATUS = {
  valid: { word: 'Valid', icon: 'check', tone: TONE.green },
  used: { word: 'Checked in', icon: 'scan', tone: TONE.navy },
  void: { word: 'Void', icon: 'alert', tone: TONE.red },
}

// What happened at the door, in words.
export const SCAN_RESULT = {
  admitted: { word: 'Admitted', icon: 'check', tone: TONE.green },
  already_used: { word: 'Refused: already used', icon: 'alert', tone: TONE.amber },
  undone: { word: 'Check-in undone', icon: 'refresh', tone: TONE.quiet },
}

export const PAYMENT_METHOD = { telebirr: 'telebirr', cbe_birr: 'CBE Birr', bank: 'Bank transfer', card: 'Card' }

// The tabs of the order list. '' = every status.
export const ORDER_TABS = [
  ['', 'All'],
  ['paid', 'Paid'],
  ['pending', 'Awaiting payment'],
  ['expired', 'Expired'],
  ['cancelled', 'Cancelled'],
]