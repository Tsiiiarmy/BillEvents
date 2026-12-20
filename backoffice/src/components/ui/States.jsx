import { Icon } from '../common/Icon'
import { btnGhostSm, muted } from './styles'

export function PageHeader({ title, text, right }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-[2rem] font-bold leading-tight tracking-tight">{title}</h1>
        {text && <p className={`mt-1.5 max-w-2xl text-sm ${muted}`}>{text}</p>}
      </div>
      {right}
    </div>
  )
}

export function Loading({ rows = 4 }) {
  return (
    <div role="status" aria-label="Loading" className="grid gap-3 p-5">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="h-10 animate-pulse rounded-lg bg-navy/5 dark:bg-white/5" />
      ))}
    </div>
  )
}

export function ErrorState({ error, onRetry }) {
  return (
    <div role="alert" className="m-5 flex items-start gap-3 rounded-[10px] border border-red-300/70 bg-red-50 p-4 text-sm dark:border-red-300/30 dark:bg-red-500/10">
      <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0 text-red-700 dark:text-red-300" />
      <div>
        <p className="font-bold text-red-900 dark:text-red-200">This didn’t load</p>
        <p className={`mt-0.5 ${muted}`}>{error?.message ?? 'Something went wrong.'}</p>
        {onRetry && <button type="button" onClick={onRetry} className={`${btnGhostSm} mt-3`}>Try again</button>}
      </div>
    </div>
  )
}

// Small line drawings in brand colours. art: "clear" (an empty tray) or "sheet" (a blank record).
function Art({ art }) {
  const stroke = 'fill-none stroke-navy/25 dark:stroke-white/25'
  return (
    <svg viewBox="0 0 120 96" aria-hidden="true" className="mx-auto h-24 w-[120px]">
      <ellipse cx="60" cy="86" rx="36" ry="4" className="fill-navy/5 dark:fill-white/5" />
      {art === 'sheet' ? (<>
        <rect x="34" y="12" width="52" height="66" rx="7" strokeWidth="1.5" className="fill-mist stroke-navy/20 dark:fill-white/5 dark:stroke-white/20" />
        <path d="M44 30h32M44 41h32M44 52h20" strokeWidth="1.5" strokeLinecap="round" className={stroke} />
        <circle cx="84" cy="66" r="13" className="fill-aqua" />
        <path d="M84 59v7.5l5 3" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="fill-none stroke-navy" />
      </>) : (<>
        <rect x="26" y="24" width="68" height="52" rx="8" strokeWidth="1.5" className="fill-mist stroke-navy/20 dark:fill-white/5 dark:stroke-white/20" />
        <path d="M26 54h18l5 8h22l5-8h18" strokeWidth="1.5" strokeLinejoin="round" className={stroke} />
        <circle cx="88" cy="26" r="13" className="fill-aqua" />
        <path d="M82 26l4.5 4.5 8-8.5" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="fill-none stroke-navy" />
      </>)}
    </svg>
  )
}

export function Empty({ art = 'clear', title, text }) {
  return (
    <div className="px-5 py-12 text-center">
      <Art art={art} />
      <p className="mt-4 text-lg font-bold">{title}</p>
      {text && <p className={`mx-auto mt-1 max-w-sm text-sm ${muted}`}>{text}</p>}
    </div>
  )
}