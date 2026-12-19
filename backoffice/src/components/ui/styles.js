// Shared class strings, so every screen uses the same surface, field and button.
export const card = 'rounded-2xl border border-navy/10 bg-white dark:border-white/10 dark:bg-navy-2'
export const muted = 'text-mortar dark:text-white/65'
export const line = 'border-navy/10 dark:border-white/10'

export const input = 'w-full rounded-xl border border-navy/20 bg-white px-3.5 py-2.5 text-sm outline-none transition placeholder:text-mortar/60 focus:border-navy focus:ring-2 focus:ring-navy/15 dark:border-white/20 dark:bg-navy-3 dark:placeholder:text-white/35 dark:focus:border-white dark:focus:ring-white/20'

const base = 'inline-flex items-center justify-center gap-2 rounded-full font-bold transition disabled:pointer-events-none disabled:opacity-50'
export const btnPrimary = `${base} px-5 py-2.5 text-sm bg-navy text-white hover:bg-navy/90 dark:bg-white dark:text-navy dark:hover:bg-white/90`
export const btnGhost = `${base} px-5 py-2.5 text-sm border border-navy/20 hover:bg-navy/5 dark:border-white/25 dark:hover:bg-white/10`
export const btnGhostSm = `${base} px-3.5 py-1.5 text-xs border border-navy/20 hover:bg-navy/5 dark:border-white/25 dark:hover:bg-white/10`