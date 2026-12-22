import { useState } from 'react'
import { Icon } from '../components/common/Icon'
import { Empty, ErrorState, Loading, PageHeader } from '../components/ui/States'
import { avatar, btnGhostSm, btnPrimary, card, divide, input, label, line, muted } from '../components/ui/styles'
import useLoad from '../hooks/useLoad'
import useSession from '../hooks/useSession'
import useTitle from '../hooks/useTitle'
import { listRoleChanges, listTeam, setStaffRole, signOutStaff } from '../api/staff'
import { ACCOUNT_ROLE, ROLES, ROLE_HELP } from '../data/nav'
import { fmtDateTime, initials, since } from '../utils/format'

const select = `${input} w-auto cursor-pointer py-2 pr-8`

function Member({ u, isMe, busy, onRole, onSignOut }) {
  const [role, setRole] = useState(u.role)
  const [confirming, setConfirming] = useState(false)
  const changed = role !== u.role

  return (
    <li className="grid gap-3 py-4 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center">
      <div className="flex min-w-0 items-center gap-3">
        <span aria-hidden="true" className={`${avatar} h-10 w-10 text-sm`}>{initials(u.name)}</span>
        <div className="min-w-0">
          <p className="truncate text-sm font-bold">{u.name}{isMe && <span className={`font-medium ${muted}`}> (you)</span>}</p>
          <p className={`truncate text-xs ${muted}`}>
            {u.email}, {u.lastSignInAt ? `last signed in ${since(u.lastSignInAt)} ago` : 'never signed in'}
            {u.liveSessions > 0 && `, ${u.liveSessions} live ${u.liveSessions === 1 ? 'session' : 'sessions'}`}
          </p>
        </div>
      </div>

      {isMe ? (
        <p className={`text-xs ${muted}`}>{ROLES[u.role]}. Another owner must change your role.</p>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor={`role-${u.id}`}>Role for {u.name}</label>
          <select id={`role-${u.id}`} value={role} onChange={(e) => { setRole(e.target.value); setConfirming(false) }} disabled={!!busy} className={select}>
            {Object.entries(ROLES).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select>
          {changed && <button type="button" onClick={() => onRole(u, role)} disabled={!!busy} className={btnPrimary}>Save role</button>}
          {!changed && (confirming ? (
            <button type="button" onClick={() => onRole(u, 'customer')} disabled={!!busy} className={`${btnGhostSm} border-red-400 text-red-800 dark:border-red-400/60 dark:text-red-300`}>Confirm: remove access</button>
          ) : (
            <button type="button" onClick={() => setConfirming(true)} disabled={!!busy} className={btnGhostSm}>Remove access</button>
          ))}
          {!changed && u.liveSessions > 0 && (
            <button type="button" onClick={() => onSignOut(u)} disabled={!!busy} className={btnGhostSm}><Icon n="logout" className="h-3.5 w-3.5" />Sign out everywhere</button>
          )}
        </div>
      )}
    </li>
  )
}

export default function StaffPage() {
  const { session } = useSession()
  const team = useLoad((o) => listTeam(o), [])
  const changes = useLoad((o) => listRoleChanges(o), [])
  const [email, setEmail] = useState('')
  const [role, setRole] = useState('compliance')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState(null) // { ok, text }
  useTitle('Staff and roles')

  // One action at a time. Afterwards, reload both lists so the screen shows the server's truth.
  const run = async (action, done) => {
    if (busy) return
    setBusy(true); setNotice(null)
    try {
      await action()
      setNotice({ ok: true, text: done })
      team.reload(); changes.reload()
    } catch (err) {
      setNotice({ ok: false, text: err.message })
    }
    setBusy(false)
  }

  const grant = (e) => {
    e.preventDefault()
    const who = email.trim().toLowerCase()
    if (!who.includes('@')) return setNotice({ ok: false, text: 'Enter the email of an existing account.' })
    run(() => setStaffRole(who, role), `${who} is now: ${ROLES[role]}.`).then(() => setEmail(''))
  }
  const onRole = (u, next) =>
    run(() => setStaffRole(u.email, next), next === 'customer' ? `${u.name} no longer has staff access.` : `${u.name} is now: ${ROLES[next]}.`)
  const onSignOut = (u) => run(() => signOutStaff(u.id), `${u.name} was signed out on every device.`)

  return (
    <>
      <PageHeader title="Staff and roles"
        text="Who works in the back office, and what each person may do. Only owners see this page, and every change is recorded." />

      {notice && (
        <p role={notice.ok ? 'status' : 'alert'} className={`mt-5 flex items-start gap-2.5 rounded-[10px] px-4 py-3 text-sm font-medium ${notice.ok ? 'bg-navy text-white dark:bg-white dark:text-navy' : 'border border-red-300/70 bg-red-50 text-red-900 dark:border-red-300/30 dark:bg-red-500/10 dark:text-red-200'}`}>
          <Icon n={notice.ok ? 'check' : 'alert'} className="mt-0.5 h-4 w-4 shrink-0" />{notice.text}
        </p>
      )}

      <div className="mt-6 grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_23rem]">
        <div className="grid gap-6">
          <section className={`${card} overflow-hidden`}>
            <h2 className={`flex items-center justify-between border-b px-5 py-3.5 text-sm font-bold ${line}`}>
              <span>The team</span>
              {team.data && <span className={`font-medium ${muted}`}>{team.data.items.length} {team.data.items.length === 1 ? 'person' : 'people'}</span>}
            </h2>
            {team.error ? <ErrorState error={team.error} onRetry={team.reload} />
              : !team.data ? <Loading rows={3} />
              : (
                <ul className={`px-5 ${divide}`}>
                  {team.data.items.map((u) => (
                    <Member key={`${u.id}-${u.role}`} u={u} isMe={u.id === session.id} busy={busy} onRole={onRole} onSignOut={onSignOut} />
                  ))}
                </ul>
              )}
          </section>

          <section className={`${card} overflow-hidden`}>
            <h2 className={`border-b px-5 py-3.5 text-sm font-bold ${line}`}>Role history</h2>
            {changes.error ? <ErrorState error={changes.error} onRetry={changes.reload} />
              : !changes.data ? <Loading rows={2} />
              : changes.data.items.length === 0 ? <Empty art="sheet" title="No role changes yet" />
              : (
                <ol className={`px-5 ${divide}`}>
                  {changes.data.items.map((c) => (
                    <li key={c.id} className="py-3 text-sm">
                      <p><b>{c.name}</b> changed from {ACCOUNT_ROLE[c.fromRole] ?? c.fromRole} to <b>{ACCOUNT_ROLE[c.toRole] ?? c.toRole}</b></p>
                      <p className={`text-xs ${muted}`}>{fmtDateTime(c.at)}, by {c.changedBy === 'terminal' ? 'someone with server access (terminal)' : c.changedBy}</p>
                    </li>
                  ))}
                </ol>
              )}
            <p className={`border-t px-5 py-3 text-xs ${line} ${muted}`}>This history can’t be edited or deleted, even by an owner.</p>
          </section>
        </div>

        <div className="grid gap-6">
          <form onSubmit={grant} className="rounded-xl border border-t-4 border-navy/10 border-t-navy bg-white p-5 shadow-[0_1px_2px_rgba(33,51,94,0.05)] dark:border-white/10 dark:border-t-white dark:bg-navy-2 dark:shadow-none">
            <h2 className="text-sm font-bold">Give someone a role</h2>
            <p className={`mt-1 text-xs ${muted}`}>The person must already have a BillEvents account. They create it on the public website, with their own password.</p>

            <label htmlFor="grant-email" className="mt-4 block text-sm font-bold">Their account’s email</label>
            <input id="grant-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" spellCheck={false} placeholder="name@billpay.et" className={`${input} mt-1.5`} />

            <label htmlFor="grant-role" className="mt-4 block text-sm font-bold">Role</label>
            <select id="grant-role" value={role} onChange={(e) => setRole(e.target.value)} className={`${select} mt-1.5 w-full`}>
              {Object.entries(ROLES).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
            </select>
            <p className={`mt-1.5 text-xs ${muted}`}>{ROLE_HELP[role]}.</p>

            <button type="submit" disabled={busy} className={`${btnPrimary} mt-5 w-full`}>{busy ? 'Saving…' : 'Give role'}</button>
          </form>

          <section className={`${card} p-5`}>
            <h2 className="text-sm font-bold">What each role may do</h2>
            <dl className="mt-3 grid gap-3">
              {Object.entries(ROLES).map(([id, name]) => (
                <div key={id}>
                  <dt className={label}>{name}</dt>
                  <dd className="text-sm">{ROLE_HELP[id]}</dd>
                </div>
              ))}
            </dl>
            <p className={`mt-4 text-xs ${muted}`}>Give each person the smallest role that lets them do their work.</p>
          </section>
        </div>
      </div>
    </>
  )
}