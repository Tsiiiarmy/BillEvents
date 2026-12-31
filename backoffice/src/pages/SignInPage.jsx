import { useRef, useState } from 'react'
import { Logo } from '../components/common/Brand'
import { Icon } from '../components/common/Icon'
import { ThemeToggle } from '../components/common/ThemeToggle'
import { btnPrimary, input, muted } from '../components/ui/styles'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'

export default function SignInPage({ theme, toggle }) {
  const { signIn } = useSession()
  const [id, setId] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const inFlight = useRef(false)
  useTitle('Sign in')

  const submit = async (e) => {
    e.preventDefault()
    if (inFlight.current) return
    if (!id.trim() || !password) return setError('Enter your email or phone, and your password.')

    inFlight.current = true
    setBusy(true); setError('')
    try {
      await signIn({ id: id.trim(), password }) // success swaps this screen for the back office
    } catch (err) {
      setError(
        err.status === 401 ? 'Wrong email, phone or password.'
        : err.status === 429 ? 'Too many attempts. Wait a minute and try again.'
        : err.message,
      )
      setBusy(false)
      inFlight.current = false
      requestAnimationFrame(() => document.getElementById('signin-error')?.focus())
    }
  }

  return (
    <div className="grid min-h-screen bg-white font-heading antialiased lg:grid-cols-[1.1fr_1fr] dark:bg-navy-3">
      <div className="hidden flex-col justify-between bg-navy p-12 text-white lg:flex">
        <Logo theme="dark" className="h-9" />
        <div>
          <p className="max-w-md text-4xl font-bold leading-tight">Every organizer and every event passes through here first.</p>
          <p className="mt-4 max-w-sm text-white/70">Each decision is saved under your own account, with the time. Nobody can edit that record afterwards.</p>
        </div>
        <p className="text-sm text-white/50">BillEvents by BillPay. Staff only.</p>
      </div>

      <main className="flex flex-col px-6 py-6 sm:px-12">
        <div className="flex items-center justify-between">
          <span className="lg:invisible"><Logo className="h-8" /></span>
          <ThemeToggle theme={theme} toggle={toggle} />
        </div>

        <form onSubmit={submit} noValidate className="m-auto w-full max-w-sm py-10">
          <h1 className="text-3xl font-bold tracking-tight">Staff sign in</h1>
          <p className={`mt-2 text-sm ${muted}`}>Use your own BillEvents account. An owner must have given it a staff role.</p>

          <label htmlFor="id" className="mt-8 block text-sm font-bold">Email or phone</label>
          <input id="id" value={id} onChange={(e) => setId(e.target.value)} autoComplete="username" autoFocus spellCheck={false} className={`${input} mt-1.5`} />

          <label htmlFor="password" className="mt-5 block text-sm font-bold">Password</label>
          <div className="relative mt-1.5">
            <input id="password" type={show ? 'text' : 'password'} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" className={`${input} pr-11`} />
            <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide password' : 'Show password'} aria-pressed={show} className="absolute inset-y-0 right-1 my-1 rounded-lg px-2.5 transition hover:bg-navy/10 dark:hover:bg-white/10">
              <Icon n={show ? 'eyeoff' : 'eye'} className="h-4 w-4" />
            </button>
          </div>

          <a href={(import.meta.env.VITE_PUBLIC_URL ?? "http://localhost:5173") + "/forgot"} className="mt-2 inline-block text-sm font-bold hover:underline">Forgot your password?</a>

          {error && (
            <p id="signin-error" role="alert" tabIndex={-1} className="mt-4 flex items-start gap-2 text-sm font-medium text-red-800 outline-none dark:text-red-300">
              <Icon n="alert" className="mt-0.5 h-4 w-4 shrink-0" />{error}
            </p>
          )}

          <button type="submit" disabled={busy} className={`${btnPrimary} mt-6 w-full`}>{busy ? 'Signing in…' : 'Sign in'}</button>

          <p className={`mt-6 text-xs ${muted}`}>You are signed out automatically after 12 hours. Sign out yourself when you leave a shared computer.</p>
        </form>
      </main>
    </div>
  )
}