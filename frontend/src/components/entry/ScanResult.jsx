import { Icon } from '../common/Icon'
import { OUTCOMES, TONES, RESULT_MS } from '../../data/entry'

const clock = (iso) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })

/** Full-bleed verdict over the camera. Big enough to read at arm's length. */
export function ScanResult({ result, onDismiss, onUndo }) {
  // 'problem' and 'undone' aren't verdicts about a ticket, so they bring their own words.
  const out = OUTCOMES[result.kind] || OUTCOMES.invalid
  const tone = TONES[out.tone]
  const { order, ticket } = result
  const headline = result.headline ?? out.headline
  const sub = result.sub ?? out.sub
  const hasCount = Number.isFinite(result.total) && result.total > 0
  const percent = hasCount ? Math.min(100, Math.round((result.checkedIn / result.total) * 100)) : 0

  return (
    <div
      role="alert"
      className={`animate-pop absolute inset-0 z-20 flex flex-col justify-between rounded-3xl p-6 text-center ${tone.panel}`}
    >
      <div className="flex flex-1 flex-col items-center justify-center">
        <span className="grid h-20 w-20 place-items-center rounded-full bg-black/15">
          <Icon n={result.icon ?? out.icon} className="h-11 w-11" />
        </span>

        <h2 className="mt-5 font-heading text-3xl font-bold leading-tight sm:text-4xl">{headline}</h2>
        <p className="mt-2 max-w-xs text-sm font-medium opacity-80">{sub}</p>

        {ticket && (
          <div className="mt-6 w-full max-w-xs rounded-2xl bg-black/10 p-4">
            <p className="font-heading text-lg font-bold leading-snug">{order?.contact?.name || 'Ticket holder'}</p>
            <p className="mt-1 text-sm font-bold opacity-80">
              {ticket.tierName}
              {order?.ref && <> · Order {order.ref}</>}
            </p>
            <p className="mt-2 border-t border-current/20 pt-2 font-mono text-sm tracking-wider opacity-80">{ticket.code}</p>
            {result.kind === 'used' && ticket.checkedInAt && (
              <p className="mt-2 text-xs font-bold opacity-80">First scanned at {clock(ticket.checkedInAt)}</p>
            )}
          </div>
        )}

        {!ticket && result.code && (
          <p className="mt-6 max-w-xs truncate rounded-xl bg-black/10 px-4 py-2 font-mono text-sm">{result.code}</p>
        )}

        {/* The door's running total, from the server */}
        {hasCount && (
          <div className="mt-5 w-full max-w-xs">
            <div className="flex items-baseline justify-between text-xs font-bold opacity-80">
              <span>Checked in</span>
              <span>
                {result.checkedIn.toLocaleString('en-US')} of {result.total.toLocaleString('en-US')}
              </span>
            </div>
            <div
              role="progressbar"
              aria-label="Tickets checked in"
              aria-valuemin={0}
              aria-valuemax={result.total}
              aria-valuenow={result.checkedIn}
              className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-black/15"
            >
              <div className="h-full rounded-full bg-current opacity-70 transition-all duration-500" style={{ width: `${percent}%` }} />
            </div>
          </div>
        )}
      </div>

      <div>
        <button
          type="button"
          onClick={onDismiss}
          autoFocus
          className="w-full rounded-full bg-black/15 py-3.5 font-heading font-bold transition hover:bg-black/25"
        >
          Scan next
        </button>
        {result.kind === 'ok' && onUndo && (
          <button type="button" onClick={onUndo} className="mt-2 w-full rounded-full py-2 text-sm font-bold underline-offset-4 opacity-80 transition hover:underline hover:opacity-100">
            Scanned by mistake? Undo
          </button>
        )}
        <div className="mt-3 h-1 overflow-hidden rounded-full bg-black/10">
          <div className={`countdown h-full rounded-full ${tone.bar}`} style={{ '--dur': `${RESULT_MS}ms` }} />
        </div>
      </div>
    </div>
  )
}