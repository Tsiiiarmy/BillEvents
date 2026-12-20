import { Icon } from './Icon'

// Same props as the organizer's toggle, without the translation hook.
export function ThemeToggle({ theme, toggle }) {
  const dark = theme === 'dark'
  const label = dark ? 'Switch to light mode' : 'Switch to dark mode'
  return (
    <button type="button" onClick={toggle} aria-label={label} title={label}
      className="grid h-10 w-10 place-items-center rounded-full transition hover:bg-navy/10 dark:hover:bg-white/10">
      <Icon n={dark ? 'sun' : 'moon'} className="h-5 w-5" />
    </button>
  )
}