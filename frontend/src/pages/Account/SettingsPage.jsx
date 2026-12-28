import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { AccountLayout } from '../../components/account/AccountLayout'
import { Icon } from '../../components/common/Icon'
import { Btn } from '../../components/common/Btn'
import { Field } from '../../components/common/FormField'

import useAuth from '../../hooks/useAuth'
import useSaved from '../../hooks/useSaved'
import useCheckout from '../../hooks/useCheckout'
import useLanguage, { translate } from '../../hooks/useLanguage'
import { LANGUAGES } from '../../i18n/languages'

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const PHONE = /^(\+251|251|0)?[79]\d{8}$/
// The server's password scrambler reads at most 72 bytes (Amharic letters take 3 each).
const tooLong = (p) => new TextEncoder().encode(p).length > 72

/** Shared panel so every block on the page sits in the same frame. */
function Section({ icon, title, lead, children }) {
  return (
    <section className="rounded-3xl bg-white p-5 sm:p-6 dark:bg-navy-2">
      <div className="flex items-start gap-3.5">
        <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-mist text-teal dark:bg-navy dark:text-aqua">
          <Icon n={icon} className="h-5 w-5" />
        </span>
        <div className="min-w-0">
          <h2 className="font-heading text-lg font-bold">{title}</h2>
          {lead && <p className="mt-0.5 text-sm text-mortar dark:text-white/60">{lead}</p>}
        </div>
      </div>
      <div className="mt-5">{children}</div>
    </section>
  )
}

/** A problem that belongs to no single field. */
function Problem({ children }) {
  return (
    <p role="alert" className="flex items-start gap-2 rounded-xl border border-red-300/70 bg-red-50 p-3.5 text-sm font-medium text-red-900 dark:border-red-300/30 dark:bg-red-500/10 dark:text-red-200">
      <Icon n="alert" className="mt-0.5 h-4 w-4 shrink-0" />
      {children}
    </p>
  )
}

// What to say when the server could not be asked, or said no for a general reason.
function general(error, say) {
  if (error.status === 401) return say('set.errSignedOut', 'You’ve been signed out. Sign in again, then retry.')
  if (error.status === 429) return say('set.errTooMany', 'Too many attempts. Wait a minute and try again.')
  return error.message
}

/** Destructive actions ask once before they fire. */
function DangerRow({ label, detail, count, onConfirm }) {
  const { t } = useLanguage()
  const [asking, setAsking] = useState(false)

  useEffect(() => {
    if (!asking) return undefined
    const timer = setTimeout(() => setAsking(false), 6000)
    return () => clearTimeout(timer)
  }, [asking])

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-navy/10 p-4 dark:border-white/15">
      <div className="min-w-0">
        <p className="font-bold">
          {label} <span className="font-normal text-mortar dark:text-white/55">({count})</span>
        </p>
        <p className="mt-0.5 text-sm text-mortar dark:text-white/60">{detail}</p>
      </div>

      {asking ? (
        <div className="flex items-center gap-2" role="group" aria-label={t('set.confirm', { label })}>
          <button
            type="button"
            onClick={() => {
              onConfirm()
              setAsking(false)
            }}
            className="rounded-full bg-red-600 px-4 py-2 text-sm font-bold text-white transition hover:bg-red-700"
          >
            {t('set.yesDelete')}
          </button>
          <button
            type="button"
            onClick={() => setAsking(false)}
            className="rounded-full border border-navy/20 px-4 py-2 text-sm font-bold transition hover:bg-navy/5 dark:border-white/25 dark:hover:bg-white/10"
          >
            {t('set.cancel')}
          </button>
        </div>
      ) : (
        <button
          type="button"
          disabled={count === 0}
          onClick={() => setAsking(true)}
          className="inline-flex items-center gap-1.5 rounded-full border border-red-500/40 px-4 py-2 text-sm font-bold text-red-600 transition hover:bg-red-500/10 disabled:pointer-events-none disabled:opacity-40 dark:text-red-400"
        >
          <Icon n="trash" className="h-4 w-4" />
          {t('set.delete')}
        </button>
      )}
    </div>
  )
}

const NO_PASSWORDS = { current: '', next: '', again: '' }

/** Change password. The server checks the current one and signs out every other browser. */
function PasswordSection() {
  const { changePassword } = useAuth()
  const { t } = useLanguage()
  const say = (key, text) => t(key, null, text)

  const [v, setV] = useState(NO_PASSWORDS)
  const [err, setErr] = useState({}) // field → ready-made text
  const [show, setShow] = useState(false)
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)

  const set = (k) => (val) => {
    setV((s) => ({ ...s, [k]: val }))
    setErr((e) => ({ ...e, [k]: undefined, form: undefined }))
    setDone(false)
  }

  const submit = async (e) => {
    e.preventDefault()
    if (busy) return

    // Checks this page can do itself. The server checks again.
    const x = {}
    if (!v.current) x.current = say('set.pw.errCurrentEmpty', 'Enter your current password.')
    if (v.next.length < 8) x.next = say('set.pw.errShort', 'Use at least 8 characters.')
    else if (tooLong(v.next)) x.next = say('set.pw.errLong', 'Use a shorter password (at most 72 characters).')
    else if (v.next === v.current) x.next = say('set.pw.errSame', 'Choose a password different from your current one.')
    else if (v.again !== v.next) x.again = say('set.pw.errMatch', 'The two new passwords don’t match.')
    setErr(x)
    if (Object.keys(x).length) return

    setBusy(true)
    try {
      await changePassword(v.current, v.next)
      setV(NO_PASSWORDS)
      setDone(true)
    } catch (error) {
      if (error.status === 422) {
        setErr({
          current: error.fields.current ? say('set.pw.errWrong', 'That is not your current password.') : undefined,
          next: error.fields.new,
        })
      } else {
        setErr({ form: general(error, say) })
      }
    }
    setBusy(false)
  }

  const type = show ? 'text' : 'password'

  return (
    <Section
      icon="lock"
      title={say('set.pw.title', 'Password')}
      lead={say('set.pw.lead', 'Changing it signs you out on every other device.')}
    >
      <form onSubmit={submit} noValidate className="grid gap-5">
        {err.form && <Problem>{err.form}</Problem>}
        <Field
          id="pw-current"
          label={say('set.pw.current', 'Current password')}
          icon="lock"
          type={type}
          autoComplete="current-password"
          value={v.current}
          onChange={set('current')}
          error={err.current}
        />
        <Field
          id="pw-next"
          label={say('set.pw.next', 'New password')}
          icon="lock"
          type={type}
          autoComplete="new-password"
          hint={say('set.pw.hint', 'At least 8 characters.')}
          value={v.next}
          onChange={set('next')}
          error={err.next}
        />
        <Field
          id="pw-again"
          label={say('set.pw.again', 'New password again')}
          icon="lock"
          type={type}
          autoComplete="new-password"
          value={v.again}
          onChange={set('again')}
          error={err.again}
        />
        <label className="flex cursor-pointer items-center gap-2 text-sm">
          <input type="checkbox" checked={show} onChange={(e) => setShow(e.target.checked)} className="h-4 w-4 accent-[#0E7C86]" />
          {say('set.pw.show', 'Show passwords')}
        </label>

        <div className="flex flex-wrap items-center gap-4">
          <Btn type="submit" disabled={busy} className="disabled:pointer-events-none disabled:opacity-40">
            <Icon n="check" className="h-4 w-4" />
            {busy ? say('set.pw.saving', 'Changing…') : say('set.pw.save', 'Change password')}
          </Btn>
          {done && (
            <p role="status" className="inline-flex items-center gap-1.5 text-sm font-bold text-teal dark:text-aqua">
              <Icon n="check" className="h-4 w-4" />
              {say('set.pw.done', 'Password changed. Other devices were signed out.')}
            </p>
          )}
        </div>
      </form>
    </Section>
  )
}

export default function SettingsPage({ theme, toggle }) {
  const navigate = useNavigate()
  const { user, updateUser, signOut } = useAuth()
  const { saved, clearSaved } = useSaved()
  const { draft, clearCheckout } = useCheckout()
  const { lang, language, setLang, t } = useLanguage()
  const say = (key, text) => t(key, null, text)

  const [form, setForm] = useState(() => ({
    name: user?.name ?? '',
    email: user?.email ?? '',
    phone: user?.phone ?? '',
  }))
  const [err, setErr] = useState({}) // field → translation KEY (found by this page)
  const [serverErr, setServerErr] = useState({}) // field → ready-made text (found by the server)
  const [busy, setBusy] = useState(false)
  const [saved_, setSaved_] = useState(false)

  useEffect(() => {
    document.title = `${translate(lang, 'account.settings')} — BillEvents`
  }, [lang])

  useEffect(() => {
    if (!saved_) return undefined
    const timer = setTimeout(() => setSaved_(false), 3000)
    return () => clearTimeout(timer)
  }, [saved_])

  const set = (k) => (val) => {
    setForm((s) => ({ ...s, [k]: val }))
    setServerErr((s) => ({ ...s, [k]: undefined, form: undefined }))
    setSaved_(false)
  }

  const dirty =
    form.name !== (user?.name ?? '') || form.email !== (user?.email ?? '') || form.phone !== (user?.phone ?? '')

  const submit = async (e) => {
    e.preventDefault()
    if (busy) return
    const x = {}
    const email = form.email.trim()
    const phone = form.phone.replace(/\s/g, '')

    // An account needs both: each is a way to sign in.
    if (form.name.trim().length < 2) x.name = 'err.name'
    if (!EMAIL.test(email)) x.email = 'err.email'
    if (!PHONE.test(phone)) x.phone = 'co.errPhone'

    setErr(x)
    setServerErr({})
    if (Object.keys(x).length) return

    setBusy(true)
    try {
      // The server saves it, and its cleaned-up version (lowercase email) is what we show.
      const u = await updateUser({ name: form.name.trim(), email, phone })
      setForm({ name: u.name, email: u.email, phone: u.phone })
      setSaved_(true)
    } catch (error) {
      if (error.status === 409 || error.status === 422) {
        const fields = { ...error.fields }
        if (fields.email === 'already registered') fields.email = say('set.emailTaken', 'Another account already uses this email.')
        if (fields.phone === 'already registered') fields.phone = say('set.phoneTaken', 'Another account already uses this phone number.')
        setServerErr(Object.keys(fields).length ? fields : { form: error.message })
      } else {
        setServerErr({ form: general(error, say) })
      }
    }
    setBusy(false)
  }

  const errorText = (k) => serverErr[k] ?? (err[k] ? t(err[k]) : undefined)

  const leave = () => {
    signOut()
    navigate('/')
  }

  const joined = user?.joinedAt
    ? new Date(user.joinedAt).toLocaleDateString(language.locale, {
        day: 'numeric',
        month: 'long',
        year: 'numeric',
      })
    : null

  const themes = [
    ['light', 'set.light', 'sun'],
    ['dark', 'set.dark', 'moon'],
  ]

  return (
    <AccountLayout theme={theme} toggle={toggle} title={t('account.settings')} lead={t('set.lead')}>
      <div className="grid gap-6">
        {/* Profile */}
        <Section icon="user" title={t('set.details')} lead={t('set.detailsLead')}>
          <form onSubmit={submit} noValidate className="grid gap-5">
            {serverErr.form && <Problem>{serverErr.form}</Problem>}
            <Field
              id="set-name"
              label={t('co.name')}
              icon="user"
              autoComplete="name"
              placeholder="Abebe Kebede"
              value={form.name}
              onChange={set('name')}
              error={errorText('name')}
            />
            <Field
              id="set-email"
              label={t('co.email')}
              icon="mail"
              type="email"
              autoComplete="email"
              placeholder="you@example.com"
              hint={say('set.emailSignIn', 'You can sign in with this email.')}
              value={form.email}
              onChange={set('email')}
              error={errorText('email')}
            />
            <Field
              id="set-phone"
              label={t('co.phone')}
              icon="phone"
              prefix="+251"
              inputMode="tel"
              autoComplete="tel-national"
              placeholder="911 234 567"
              hint={say('set.phoneSignIn', 'You can sign in with this number too.')}
              value={form.phone}
              onChange={set('phone')}
              error={errorText('phone')}
            />

            <div className="flex flex-wrap items-center gap-4">
              <Btn type="submit" disabled={!dirty || busy} className="disabled:pointer-events-none disabled:opacity-40">
                <Icon n="check" className="h-4 w-4" />
                {busy ? say('set.saving', 'Saving…') : t('set.save')}
              </Btn>
              {saved_ && (
                <p role="status" className="inline-flex items-center gap-1.5 text-sm font-bold text-teal dark:text-aqua">
                  <Icon n="check" className="h-4 w-4" />
                  {t('set.saved')}
                </p>
              )}
              {!saved_ && !busy && dirty && <p className="text-sm text-mortar dark:text-white/60">{t('set.unsaved')}</p>}
            </div>
          </form>

          {joined && (
            <p className="mt-5 border-t border-navy/10 pt-4 text-xs text-mortar dark:border-white/10 dark:text-white/55">
              {t('set.joined', { date: joined })}
            </p>
          )}
        </Section>

        <PasswordSection />

        {/* Appearance */}
        <Section icon="sun" title={t('set.appearance')} lead={t('set.appearanceLead')}>
          <fieldset>
            <legend className="sr-only">{t('set.theme')}</legend>
            <div className="grid gap-3 sm:grid-cols-2">
              {themes.map(([val, key, ic]) => (
                <label key={val} className="cursor-pointer">
                  <input
                    type="radio"
                    name="theme"
                    checked={theme === val}
                    onChange={() => theme !== val && toggle()}
                    className="peer sr-only"
                  />
                  <span className="flex items-center gap-3 rounded-2xl border border-navy/10 p-4 transition hover:border-navy/30 peer-checked:border-aqua peer-checked:bg-aqua/10 peer-focus-visible:ring-4 peer-focus-visible:ring-aqua/40 dark:border-white/15 dark:hover:border-white/35 dark:peer-checked:border-aqua">
                    <span className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-mist text-teal dark:bg-navy dark:text-aqua">
                      <Icon n={ic} className="h-5 w-5" />
                    </span>
                    <span className="font-bold">{t(key)}</span>
                    {theme === val && <Icon n="check" className="ml-auto h-5 w-5 text-teal dark:text-aqua" />}
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
        </Section>

        {/* Language */}
        <Section icon="globe" title={t('settings.lang.title')} lead={t('settings.lang.lead')}>
          <fieldset>
            <legend className="sr-only">{t('settings.lang.title')}</legend>
            <div className="grid gap-3 sm:grid-cols-2">
              {LANGUAGES.map((l) => (
                <label key={l.code} className="cursor-pointer">
                  <input
                    type="radio"
                    name="language"
                    checked={lang === l.code}
                    onChange={() => setLang(l.code)}
                    className="peer sr-only"
                  />
                  <span className="flex items-center gap-3 rounded-2xl border border-navy/10 p-4 transition hover:border-navy/30 peer-checked:border-aqua peer-checked:bg-aqua/10 peer-focus-visible:ring-4 peer-focus-visible:ring-aqua/40 dark:border-white/15 dark:hover:border-white/35 dark:peer-checked:border-aqua">
                    <span
                      lang={l.code}
                      className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-mist text-sm font-bold text-teal dark:bg-navy dark:text-aqua"
                    >
                      {l.short}
                    </span>
                    <span className="min-w-0">
                      <span lang={l.code} className="block font-bold">
                        {l.native}
                      </span>
                      {l.native !== l.name && (
                        <span className="block text-xs text-mortar dark:text-white/55">{l.name}</span>
                      )}
                    </span>
                    {lang === l.code && <Icon n="check" className="ml-auto h-5 w-5 shrink-0 text-teal dark:text-aqua" />}
                  </span>
                </label>
              ))}
            </div>
          </fieldset>
          <p className="mt-4 flex items-start gap-2 rounded-xl bg-mist p-3.5 text-sm text-mortar dark:bg-navy dark:text-white/65">
            <Icon n="info" className="mt-0.5 h-4 w-4 shrink-0" />
            {t('settings.lang.note')}
          </p>
        </Section>

        {/* What still lives only in this browser */}
        <Section
          icon="shield"
          title={t('set.data')}
          lead={say('set.deviceLead', 'These two are kept in this browser only. Your account, orders and tickets are safe on BillEvents and are not affected.')}
        >
          <div className="grid gap-3">
            <DangerRow
              label={t('account.saved')}
              detail={t('set.savedDetail')}
              count={saved.length}
              onConfirm={clearSaved}
            />
            <DangerRow
              label={t('set.draft')}
              detail={say('set.draftRelease', 'An unfinished checkout. Deleting it puts any held tickets back on sale.')}
              count={draft ? 1 : 0}
              onConfirm={() => clearCheckout()}
            />
          </div>
        </Section>

        {/* Session */}
        <Section icon="logout" title={t('nav.signOut')} lead={t('set.signOutLead')}>
          <div className="flex flex-wrap items-center gap-4">
            <Btn as="button" variant="dark" onClick={leave}>
              <Icon n="logout" className="h-4 w-4" />
              {t('nav.signOut')}
            </Btn>
            <p className="text-sm text-mortar dark:text-white/60">
              {say('set.signOutPassword', 'You’ll need your password to sign in again.')}
            </p>
          </div>
        </Section>

        <p className="flex items-start gap-2 text-xs text-mortar dark:text-white/55">
          <Icon n="info" className="h-4 w-4 shrink-0" />
          {say('set.noReset', 'There is no “forgot password” yet, because it needs an email or SMS service. Keep your password somewhere safe.')}
        </p>
      </div>
    </AccountLayout>
  )
}