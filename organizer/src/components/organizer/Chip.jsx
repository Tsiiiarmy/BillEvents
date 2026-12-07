import { Icon } from '../common/Icon'

// A pill-shaped checkbox or radio. Selected = navy fill AND a check icon (never colour alone).
export function Chip({ type = 'checkbox', name, checked, onChange, invalid, children }) {
  return (
    <label
      className={`inline-flex cursor-pointer select-none items-center gap-2 rounded-full border px-4 py-2 text-sm font-semibold transition has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 ${
        checked
          ? 'border-navy bg-navy text-white dark:border-white dark:bg-white dark:text-navy'
          : 'border-navy/20 hover:bg-navy/5 dark:border-white/25 dark:hover:bg-white/10'
      }`}
    >
      <input
        type={type}
        name={name}
        checked={checked}
        onChange={onChange}
        aria-invalid={invalid || undefined}
        className="sr-only"
      />
      {checked && <Icon n="check" className="h-4 w-4" />}
      {children}
    </label>
  )
}