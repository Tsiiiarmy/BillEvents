import { Icon } from './Icon'

/** The big round status symbol. A check draws itself; good news also sends out a ring. */
export function StatusMark({ icon = 'check', tone = 'bg-aqua text-navy', good = icon === 'check', className = 'mx-auto' }) {
  return (
    <span aria-hidden="true" className={`relative isolate grid h-20 w-20 shrink-0 place-items-center ${className}`}>
      {good && <span className="ripple absolute inset-0 -z-10 rounded-full bg-aqua" />}
      <span className={`mark-in grid h-20 w-20 place-items-center rounded-full ${tone}`}>
        {icon === 'check' ? (
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="h-10 w-10">
            <path className="tick" pathLength="1" d="M5 12l5 5 9-10" />
          </svg>
        ) : <Icon n={icon} className="h-10 w-10" />}
      </span>
    </span>
  )
}

const COLORS = ['#6BD6DA', '#0E7C86', '#3364AA', '#21335E']
const PIECES = Array.from({ length: 28 }, (_, i) => {
  const angle = (i / 28) * Math.PI * 2
  const far = 90 + ((i * 37) % 70)
  return {
    '--x': `${Math.round(Math.cos(angle) * far * 1.6)}px`,
    '--y': `${Math.round(Math.sin(angle) * far) + 60}px`,
    '--r': `${(i * 97) % 540}deg`,
    animationDelay: `${(i % 5) * 40}ms`,
    background: COLORS[i % COLORS.length],
  }
})

/** One short burst. The parent must be "relative"; pieces never leave it. */
export function Confetti() {
  return (
    <span aria-hidden="true" className="pointer-events-none absolute inset-0 z-20 overflow-hidden rounded-3xl">
      <span className="absolute left-1/2 top-20">
        {PIECES.map((style, i) => <span key={i} style={style} className="confetti absolute h-2.5 w-1.5 rounded-[2px]" />)}
      </span>
    </span>
  )
}

/** Tells people they don't need to refresh. */
export function LiveNote({ children = 'This page updates by itself.' }) {
  return (
    <p className="inline-flex items-center gap-2 text-xs text-mortar dark:text-white/60">
      <span aria-hidden="true" className="pulse-soft h-2 w-2 rounded-full bg-teal dark:bg-aqua" />{children}
    </p>
  )
}