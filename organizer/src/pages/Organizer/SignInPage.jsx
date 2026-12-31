import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom'
import { Logo } from '../../components/common/Brand'
import { Icon } from '../../components/common/Icon'
import { Btn } from '../../components/common/Btn'
import { ThemeToggle } from '../../components/common/ThemeToggle'
import { SkipLink } from '../../components/common/SkipLink'
import useAuth from '../../hooks/useAuth'
import { publicUrl } from '../../data/links'

const box = 'w-full rounded-xl border border-navy/15 bg-white px-3.5 py-3 outline-none transition focus:border-aqua focus:ring-4 focus:ring-aqua/30 dark:border-white/15 dark:bg-navy'

export default function SignInPage({ theme, toggle }) {
  const { user, ready, signIn } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  // Only paths inside this portal are allowed as a destination.
  const raw = params.get('next') || ''
  const next = raw.startsWith('/organizer') ? raw : '/organizer'

  const [id, setId] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [remember, setRemember] = useState(true)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const inFlight = useRef(false)

  useEffect(() => { document.title = 'Sign in — BillEvents for organizers' }, [])

  if (ready && user) return <Navigate to={next} replace /> // already signed in

  const submit = async (e) => {
    e.preventDefault()
    if (inFlight.current) return
    if (!id.trim() || !password) return setError('Enter your email or phone, and your password.')
    inFlight.current = true
    setBusy(true); setError('')
    try {
      await signIn({ id: id.trim(), password, remember })
      navigate(next, { replace: true })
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
    <div className="min-h-screen bg-mist dark:bg-navy-3">
      <SkipLink />
      <header className="wrap flex h-16 items-center justify-between">
        <Link to="/" aria-label="BillEvents home"><Logo className="h-8" /></Link>
        <ThemeToggle theme={theme} toggle={toggle} />
      </header>

      <main id="main" className="mx-auto w-full max-w-md px-5 pb-16 pt-10">
        <div className="animate-up rounded-3xl border border-navy/10 bg-white p-6 shadow-xl shadow-navy/5 sm:p-10 dark:border-white/10 dark:bg-navy-2 dark:shadow-none">
          <span className="grid h-14 w-14 place-items-center rounded-2xl bg-mist text-navy dark:bg-navy dark:text-white"><Icon n="lock" className="h-6 w-6" /></span>
          <h1 className="mt-5 font-heading text-2xl font-bold sm:text-3xl">Sign in to organize</h1>
          <p className="mt-2 text-mortar dark:text-white/70">Your application, your documents and your events belong to your BillEvents account.</p>

          <form onSubmit={submit} noValidate className="mt-8 grid gap-5">
            {error && (
              <p id="signin-error" role="alert" tabIndex={-1} className="flex items-start gap-3 rounded-2xl border border-red-300/70 bg-red-50 p-4 text-sm font-medium text-red-900 outline-none dark:border-red-300/30 dark:bg-red-500/10 dark:text-red-200">
                <Icon n="alert" className="mt-0.5 h-5 w-5 shrink-0" />{error}
              </p>
            )}
            <div>
              <label htmlFor="id" className="mb-1.5 block text-sm font-bold">Email or phone</label>
              <input id="id" value={id} onChange={(e) => setId(e.target.value)} autoComplete="username" autoFocus spellCheck={false} className={box} />
            </div>
            <div>
              <label htmlFor="password" className="mb-1.5 block text-sm font-bold">Password</label>
              <div className="relative">
                <input id="password" type={show ? 'text' : 'password'} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" className={`${box} pr-12`} />
                <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide password' : 'Show password'} aria-pressed={show}
                  className="absolute right-2 top-1/2 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-full text-mortar transition hover:bg-navy/10 dark:text-white/60 dark:hover:bg-white/10">
                  <Icon n={show ? 'eyeoff' : 'eye'} className="h-4 w-4" />
                </button>
              </div>
            </div>
            <a href={publicUrl("/forgot")} className="-mt-2 justify-self-end text-sm font-bold text-teal hover:underline dark:text-aqua">Forgot your password?</a>
            <label className="flex cursor-pointer items-center gap-2 text-sm">
              <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} className="h-4 w-4 accent-[#0E7C86]" />
              Keep me signed in on this device
            </label>
            <Btn type="submit" disabled={busy} className="w-full bg-aqua py-3.5 text-base text-navy disabled:pointer-events-none disabled:opacity-70">
              {busy ? 'Signing in…' : 'Sign in'} {!busy && <Icon n="arrow" className="h-4 w-4 transition group-hover:translate-x-1" />}
            </Btn>
          </form>

          <p className="mt-6 text-center text-sm text-mortar dark:text-white/70">
            No account yet?{' '}
            <a href={publicUrl('/signup')} className="font-bold text-teal hover:underline dark:text-aqua">Create one on BillEvents</a>
            , then come back here.
          </p>
        </div>
      </main>
    </div>
  )
}