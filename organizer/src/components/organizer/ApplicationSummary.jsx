import { Icon } from '../common/Icon'

// Shows the application as cards, one per step.
// rows are [label, value, ok]. ok: true = ✓, false = problem, undefined = plain
// onEdit is optional: without it (e.g. on the status page) there's no Edit button.

export function ApplicationSummary({ sections, onEdit }) {
  return (
    <div className="grid gap-4">
      {sections.map((s) => (
        <section
          key={s.step}
          aria-labelledby={`summary-${s.step}`}
          className="rounded-2xl border border-navy/10 p-5 dark:border-white/10"
        >
          <div className="flex items-center justify-between gap-3">
            <h2 id={`summary-${s.step}`} className="font-heading text-lg font-bold">
              {s.title}
            </h2>
            {onEdit && (
              <button
                type="button"
                onClick={() => onEdit(s.step)}
                aria-label={`Edit ${s.title}`}
                className="inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-sm font-bold text-teal transition hover:bg-navy/5 dark:text-aqua dark:hover:bg-white/10"
              >
                <Icon n="file" className="h-4 w-4" /> Edit
              </button>
            )}
          </div>

          <dl className="mt-4 grid gap-3">
            {s.rows.map(([label, value, ok]) => (
              <div key={label} className="grid gap-1 text-sm sm:grid-cols-[12rem_1fr] sm:gap-4">
                <dt className="text-mortar dark:text-white/60">{label}</dt>
                <dd
                  className={`flex items-start gap-2 font-semibold break-words ${
                    ok === false ? 'text-red-700 dark:text-red-300' : ''
                  }`}
                >
                  {ok === true && <Icon n="check" className="mt-0.5 h-4 w-4 shrink-0 text-teal dark:text-aqua" />}
                  {ok === false && <Icon n="alert" className="mt-0.5 h-4 w-4 shrink-0" />}
                  <span>{value}</span>
                </dd>
              </div>
            ))}
          </dl>
        </section>
      ))}
    </div>
  )
}