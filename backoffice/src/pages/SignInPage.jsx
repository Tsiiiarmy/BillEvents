import { useState } from 'react'
import { Logo } from '../components/common/Brand'
import { Icon } from '../components/common/Icon'
import { ThemeToggle } from '../components/common/ThemeToggle'
import { btnPrimary, input, muted } from '../components/ui/styles'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import { checkKey } from '../api/staff'

// The name travels in an HTTP header, and headers only carry basic Latin characters.
const NAME = /^[\x20-\x7E]{2,80}$/

export default function SignInPage({ theme, toggle }) {
  const { signIn } = useSession()
  const [name, setName] = useState('')
  const [key, setKey] = useState('')
  const [show, setShow] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useTitle('Sign in')

  const submit = async (e) => {
    e.preventDefault()
    if (busy) return
    const who = name.trim()
    const secret = key.trim()
    if (!NAME.test(who)) return setError('Enter your name in Latin letters, 2 to 80 characters.')
    if (secret.length < 32) return setError('That key is too short. Staff keys have at least 32 characters.')

    setBusy(true); setError('')
    try {
      await checkKey(secret) // ask the server before we keep anything
      signIn({ name: who, key: secret, role: 'owner' })
    } catch (err) {
      setError(
        err.status === 401 ? 'That key isn’t right. Check it and try again.'
        : err.status === 404 ? 'Staff access is switched off on the server. Set STAFF_API_KEY and restart the API.'
        : err.message,
      )
      setBusy(false)
    }
  }

  return (
    <div className="grid min-h-screen bg-white lg:grid-cols-[1.1fr_1fr] dark:bg-navy-3">
      <div className="hidden flex-col justify-between bg-navy p-12 text-white lg:flex">
        <Logo theme="dark" className="h-9" />
        <div>
          <p className="max-w-md font-heading text-4xl font-bold leading-tight">Every organizer and every event passes through here first.</p>
          <p className="mt-4 max-w-sm text-white/70">Each decision is saved with your name and the time. Nobody can edit that record afterwards.</p>
        </div>
        <p className="text-sm text-white/50">BillEvents by BillPay. Staff only.</p>
      </div>

      <main className="flex flex-col px-6 py-6 sm:px-12">
        <div className="flex items-center justify-between">
          <span className="lg:invisible"><Logo className="h-8" /></span>
          <ThemeToggle theme={theme} toggle={toggle} />
        </div>

        <form onSubmit={submit} noValidate className="m-auto w-full max-w-sm py-10">
          <h1 className="font-heading text-3xl font-bold">Sign in</h1>
          <p className={`mt-2 text-sm ${muted}`}>Use your name and the staff key your administrator gave you.</p>

          <label htmlFor="name" className="mt-8 block text-sm font-bold">Your name</label>
          <input id="name" value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" className={`${input} mt-1.5`} />
          <p className={`mt-1.5 text-xs ${muted}`}>It is written next to every decision you make.</p>

          <label htmlFor="key" className="mt-5 block text-sm font-bold">Staff key</label>
          <div className="relative mt-1.5">
            <input id="key" type={show ? 'text' : 'password'} value={key} onChange={(e) => setKey(e.target.value)} autoComplete="off" spellCheck={false} className={`${input} pr-11`} />
            <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide key' : 'Show key'} aria-pressed={show} className="absolute inset-y-0 right-1 my-1 rounded-lg px-2.5 transition hover:bg-navy/10 dark:hover:bg-white/10">
              <Icon n={show ? 'eyeoff' : 'eye'} className="h-4 w-4" />
            </button>
          </div>

          {error && (
            <p role="alert" className="mt-4 flex items-start gap-2 text-sm font-medium text-red-800 dark:text-red-300">
              <Icon n="alert" className="mt-0.5 h-4 w-4 shrink-0" />{error}
            </p>
          )}

          <button type="submit" disabled={busy} className={`${btnPrimary} mt-6 w-full py-3`}>{busy ? 'Checking…' : 'Sign in'}</button>

          <p className={`mt-6 text-xs ${muted}`}>This shared key is temporary. Personal staff accounts with roles and two-step sign-in will replace it.</p>
        </form>
      </main>
    </div>
  )
}