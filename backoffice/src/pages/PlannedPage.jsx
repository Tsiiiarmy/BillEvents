import { Icon } from '../components/common/Icon'
import { PageHeader } from '../components/ui/States'
import { card, line, muted } from '../components/ui/styles'
import useTitle from '../hooks/useTitle'
import { ROLES } from '../data/nav'

// An honest page for a module that has no backend yet: what it will do, and what it waits for.
export default function PlannedPage({ module: m }) {
  useTitle(m.label)
  const who = ['owner', ...m.roles].map((r) => ROLES[r]).join(', ')

  return (
    <>
      <PageHeader title={m.label} text={m.summary} />

      <div className={`${card} mt-6 max-w-3xl`}>
        <p className={`flex items-start gap-2.5 border-b px-5 py-4 text-sm font-bold sm:px-6 ${line}`}>
          <Icon n="clock" className="mt-0.5 h-4 w-4 shrink-0" />Not connected yet. Nothing on this page is real data.
        </p>
        <div className="px-5 py-5 sm:px-6">
          <h2 className="font-heading font-bold">What you will do here</h2>
          <ul className="mt-3 grid gap-2.5">
            {m.will.map((w) => (
              <li key={w} className="flex items-start gap-2.5 text-sm"><Icon n="check" className={`mt-0.5 h-4 w-4 shrink-0 ${muted}`} />{w}</li>
            ))}
          </ul>
        </div>
        <dl className={`grid gap-4 border-t px-5 py-5 text-sm sm:grid-cols-2 sm:px-6 ${line}`}>
          <div><dt className={muted}>Waiting for</dt><dd className="mt-1 font-medium">{m.needs}</dd></div>
          <div><dt className={muted}>Who will use it</dt><dd className="mt-1 font-medium">{who}</dd></div>
        </dl>
      </div>
    </>
  )
}