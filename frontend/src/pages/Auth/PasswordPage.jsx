import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { Logo } from '../../components/common/Brand'
import { Icon } from '../../components/common/Icon'
import { Btn } from '../../components/common/Btn'
import { ThemeToggle } from '../../components/common/ThemeToggle'
import { forgotRequest, resetRequest } from '../../api/auth'
import { refreshUser } from '../../hooks/useAuth'

const muted = 'text-mortar dark:text-white/70'
const box = 'w-full rounded-xl border border-navy/15 bg-white px-3.5 py-3 outline-none transition focus:border-aqua focus:ring-4 focus:ring-aqua/30 aria-[invalid=true]:border-red-500 dark:border-white/15 dark:bg-navy'
const link = 'font-bold text-teal hover:underline dark:text-aqua'

const Badge = ({ icon, good }) => (
  <span className={`grid h-16 w-16 place-items-center rounded-full ${good ? 'bg-aqua text-navy' : 'bg-mist text-navy dark:bg-navy dark:text-white'}`}>
    <Icon n={icon} className="h-7 w-7" />
  </span>
)

const Problem = ({ children }) => (
  <p id="problem" role="alert" className="text-sm font-medium text-red-700 dark:text-red-300">{children}</p>
)

function useSubmit(action) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState(null)
  const inFlight = useRef(false) // blocks a double click
  const submit = async (e) => {
    e.preventDefault()
    if (inFlight.current) return
    inFlight.current = true
    setBusy(true); setError(null)
    try { await action() } catch (err) { setError(err) }
    setBusy(false)
    inFlight.current = false
  }
  return { busy, error, submit }
}

const tooMany = 'Too many attempts. Wait a minute and try again.'

function Forgot() {
  const [id, setId] = useState('')
  const [sentTo, setSentTo] = useState('')
  const { busy, error, submit } = useSubmit(async () => {
    await forgotRequest(id)
    setSentTo(id.trim())
  })

  if (sentTo) {
    return (
      <div className="animate-up">
        <Badge icon="mail" good />
        <h1 className="mt-6 font-heading text-3xl font-bold">Check your messages</h1>
        <p role="status" className={`mt-3 ${muted}`}>
          If a BillEvents account uses <b className="break-all text-navy dark:text-white">{sentTo}</b>, we’ve sent it a link. The link works once, for 30 minutes.
        </p>
        <p className={`mt-3 text-sm ${muted}`}>Nothing after a few minutes? Look in your spam folder, or try your other contact.</p>
        <div className="mt-8 flex flex-wrap items-center gap-5">
          <Btn as={Link} to="/signin" className="bg-aqua px-6 py-3 text-navy">Back to sign in</Btn>
          <button type="button" onClick={() => setSentTo('')} className={`text-sm ${link}`}>Use another email or phone</button>
        </div>
      </div>
    )
  }

  return (
    <form onSubmit={submit} noValidate className="animate-up">
      <Badge icon="lock" />
      <h1 className="mt-6 font-heading text-3xl font-bold">Forgot your password?</h1>
      <p className={`mt-3 ${muted}`}>Enter the email or phone number of your account. We’ll send you a link to choose a new one.</p>
      <label htmlFor="id" className="mt-8 block text-sm font-bold">Email or phone</label>
      <input id="id" value={id} onChange={(e) => setId(e.target.value)} autoComplete="username" autoFocus spellCheck={false}
        aria-invalid={!!error} aria-describedby={error ? 'problem' : undefined} className={`${box} mt-1.5`} />
      {error && <div className="mt-2"><Problem>
        {error.status === 422 ? 'Enter your email, or your Ethiopian mobile number.' : error.status === 429 ? tooMany : error.message}
      </Problem></div>}
      <Btn type="submit" disabled={busy} className="mt-6 w-full bg-aqua py-3.5 text-base text-navy disabled:pointer-events-none disabled:opacity-70">
        {busy ? 'Sending…' : 'Send the link'}
      </Btn>
      <p className={`mt-6 text-center text-sm ${muted}`}>Remembered it? <Link to="/signin" className={link}>Sign in</Link></p>
    </form>
  )
}

function Reset() {
  // The secret comes after the # in the address. Read it once, then clean the address bar.
  const [token] = useState(() => window.location.hash.slice(1))
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [done, setDone] = useState(false)
  useEffect(() => { window.history.replaceState(window.history.state, '', window.location.pathname) }, [])

  const { busy, error, submit } = useSubmit(async () => {
    await resetRequest(token, password)
    setDone(true)
    refreshUser() // every browser was signed out, including this one
  })

  if (done) {
    return (
      <div className="animate-up">
        <Badge icon="check" good />
        <h1 role="status" className="mt-6 font-heading text-3xl font-bold">Your password is changed</h1>
        <p className={`mt-3 ${muted}`}>Every device was signed out. Sign in with your new password.</p>
        <Btn as={Link} to="/signin" className="mt-8 bg-aqua px-6 py-3 text-navy">Sign in <Icon n="arrow" className="h-4 w-4" /></Btn>
      </div>
    )
  }
  if (!token || error?.status === 410) {
    return (
      <div className="animate-up">
        <Badge icon="lock" />
        <h1 className="mt-6 font-heading text-3xl font-bold">This link no longer works</h1>
        <p className={`mt-3 ${muted}`}>Links work once, for 30 minutes. Ask for a new one.</p>
        <Btn as={Link} to="/forgot" className="mt-8 bg-aqua px-6 py-3 text-navy">Send a new link</Btn>
      </div>
    )
  }

  return (
    <form onSubmit={submit} noValidate className="animate-up">
      <Badge icon="lock" />
      <h1 className="mt-6 font-heading text-3xl font-bold">Choose a new password</h1>
      <p className={`mt-3 ${muted}`}>Use at least 8 characters. A few unrelated words are easy to remember and hard to guess.</p>
      <label htmlFor="password" className="mt-8 block text-sm font-bold">New password</label>
      <div className="relative mt-1.5">
        <input id="password" type={show ? 'text' : 'password'} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" autoFocus
          aria-invalid={!!error} aria-describedby={error ? 'problem' : undefined} className={`${box} pr-12`} />
        <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Hide password' : 'Show password'} aria-pressed={show}
          className="absolute right-2 top-1/2 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-full transition hover:bg-navy/10 dark:hover:bg-white/10">
          <Icon n={show ? 'eyeoff' : 'eye'} className="h-4 w-4" />
        </button>
      </div>
      {error && <div className="mt-2"><Problem>
        {error.status === 422 ? 'Use between 8 and 72 characters.' : error.status === 429 ? tooMany : error.message}
      </Problem></div>}
      <Btn type="submit" disabled={busy} className="mt-6 w-full bg-aqua py-3.5 text-base text-navy disabled:pointer-events-none disabled:opacity-70">
        {busy ? 'Saving…' : 'Save new password'}
      </Btn>
    </form>
  )
}

export default function PasswordPage({ mode, theme, toggle }) {
  useEffect(() => { document.title = `${mode === 'forgot' ? 'Forgot password' : 'New password'} — BillEvents` }, [mode])
  return (
    <div className="min-h-screen bg-mist dark:bg-navy-3">
      <header className="mx-auto flex h-16 w-full max-w-7xl items-center justify-between px-5 sm:px-8">
        <Link to="/" aria-label="BillEvents home"><Logo className="h-8" /></Link>
        <ThemeToggle theme={theme} toggle={toggle} />
      </header>
      <main id="main" className="mx-auto w-full max-w-md px-5 pb-16 pt-8">
        <div className="rounded-3xl border border-navy/10 bg-white p-6 shadow-xl shadow-navy/5 sm:p-10 dark:border-white/10 dark:bg-navy-2 dark:shadow-none">
          {mode === 'forgot' ? <Forgot /> : <Reset />}
        </div>
      </main>
    </div>
  )
}