import { Icon } from '../common/Icon'
import { STATUS } from '../../data/labels'

export function StatusPill({ status }) {
  const s = STATUS[status]
  if (!s) return null
  return (
    <span className={`inline-flex shrink-0 items-center gap-1.5 rounded-md px-2 py-1 text-xs font-bold ${s.tone}`}>
      <Icon n={s.icon} className="h-3.5 w-3.5" />{s.label}
    </span>
  )
}