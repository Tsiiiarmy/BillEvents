// The back office design system: one surface, one field, one button, used everywhere.
export const card = 'rounded-xl border border-navy/10 bg-white shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:bg-navy-2 dark:shadow-none'
export const muted = 'text-mortar dark:text-white/60'
export const label = 'text-xs font-medium text-mortar dark:text-white/55'
export const line = 'border-navy/10 dark:border-white/10'
export const divide = 'divide-y divide-navy/10 dark:divide-white/10'
export const rowHover = 'transition hover:bg-mist/60 dark:hover:bg-white/5'
export const avatar = 'grid shrink-0 place-items-center rounded-full bg-navy/5 font-bold text-navy dark:bg-white/10 dark:text-white'

export const input = 'w-full rounded-[10px] border border-navy/20 bg-white px-3.5 py-2.5 text-sm outline-none transition placeholder:text-mortar/60 focus:border-navy focus:ring-2 focus:ring-navy/15 dark:border-white/20 dark:bg-navy-3 dark:placeholder:text-white/35 dark:focus:border-white dark:focus:ring-white/20'

const base = 'inline-flex items-center justify-center gap-2 rounded-[10px] font-bold transition disabled:pointer-events-none disabled:opacity-50'
const ghost = 'border border-navy/15 bg-white hover:bg-mist dark:border-white/20 dark:bg-transparent dark:hover:bg-white/10'
export const btnPrimary = `${base} px-4 py-2.5 text-sm bg-navy text-white hover:bg-navy/90 dark:bg-white dark:text-navy dark:hover:bg-white/90`
export const btnGhost = `${base} px-4 py-2.5 text-sm ${ghost}`
export const btnGhostSm = `${base} px-3 py-1.5 text-xs ${ghost}`