import { Icon } from '../common/Icon'
import { btnGhostSm, muted } from './styles'

export function PageHeader({ title, text, right }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="font-heading text-2xl font-bold sm:text-3xl">{title}</h1>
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
    <div role="alert" className="m-5 flex items-start gap-3 rounded-xl border border-red-300/70 bg-red-50 p-4 text-sm dark:border-red-300/30 dark:bg-red-500/10">
      <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0 text-red-700 dark:text-red-300" />
      <div>
        <p className="font-bold text-red-900 dark:text-red-200">This didn’t load</p>
        <p className={`mt-0.5 ${muted}`}>{error?.message ?? 'Something went wrong.'}</p>
        {onRetry && <button type="button" onClick={onRetry} className={`${btnGhostSm} mt-3`}>Try again</button>}
      </div>
    </div>
  )
}

export function Empty({ title, text }) {
  return (
    <div className="px-5 py-12 text-center">
      <p className="font-heading font-bold">{title}</p>
      {text && <p className={`mx-auto mt-1 max-w-sm text-sm ${muted}`}>{text}</p>}
    </div>
  )
}