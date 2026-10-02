import React, { useState } from 'react'
import {
  AlertCircle, AlertTriangle, CloudOff, KeyRound, Loader2, Plus,
  ShieldAlert, Trash2, UserPlus, X,
} from 'lucide-react'
import { useMe } from '../api/auth'
import {
  MIN_PASSWORD_LENGTH, useAuthEvents, useCreateLocalUser, useDeleteLocalUser,
  useLocalUsers, useResetLocalUserPassword, useUpdateLocalUser,
  type AuthEvent, type LocalUser, type Role,
} from '../api/users'

const ROLES: { value: Role; label: string; blurb: string }[] = [
  { value: 'viewer', label: 'Viewer', blurb: 'Read points, sheets, and history' },
  { value: 'technician', label: 'Technician', blurb: 'Override points and edit wire sheets' },
  { value: 'owner', label: 'Owner', blurb: 'Everything, including accounts and station structure' },
]

function errorText(err: unknown, fallback: string): string {
  if (!(err instanceof Error)) return fallback
  // The client throws `API 409: {"error":"..."}` — dig the message back out.
  const match = err.message.match(/\{"error":"(.*)"\}/)
  return match ? match[1] : err.message
}

function formatDate(iso?: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 1980) return '—'
  return d.toLocaleString()
}

// ---- Create ----

function NewUserModal({ askBreakGlass, onClose }: { askBreakGlass: boolean; onClose: () => void }) {
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [role, setRole] = useState<Role>(askBreakGlass ? 'owner' : 'viewer')
  const [password, setPassword] = useState('')
  const [breakGlass, setBreakGlass] = useState(askBreakGlass)
  const create = useCreateLocalUser()

  const tooShort = password.length > 0 && password.length < MIN_PASSWORD_LENGTH

  function submit(e: React.FormEvent) {
    e.preventDefault()
    create.mutate(
      { email: email.trim(), name: name.trim(), role: breakGlass ? 'owner' : role, password, break_glass: breakGlass },
      { onSuccess: onClose },
    )
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[440px] max-h-full overflow-auto flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">
            {breakGlass ? 'Create break-glass account' : 'New local account'}
          </p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>

        <div className="px-5 py-4 space-y-3">
          <label className="block">
            <span className="text-xs text-gray-500">Email</span>
            <input
              type="email" required autoFocus autoComplete="off"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={email} onChange={e => setEmail(e.target.value)}
              placeholder="operator@building.example"
            />
            <span className="text-[11px] text-gray-400 mt-1 block">
              Used as the sign-in name. It does not have to be a real mailbox — nothing is sent to it.
            </span>
          </label>

          <label className="block">
            <span className="text-xs text-gray-500">Name</span>
            <input
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={name} onChange={e => setName(e.target.value)}
              placeholder="Night shift operator"
            />
          </label>

          {!breakGlass && (
            <label className="block">
              <span className="text-xs text-gray-500">Role</span>
              <select
                className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm bg-white focus:outline-none focus:ring-2 focus:ring-blue-300"
                value={role} onChange={e => setRole(e.target.value as Role)}
              >
                {ROLES.map(r => (
                  <option key={r.value} value={r.value}>{r.label} — {r.blurb}</option>
                ))}
              </select>
            </label>
          )}

          <label className="block">
            <span className="text-xs text-gray-500">Password</span>
            <input
              type="password" required autoComplete="new-password"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={password} onChange={e => setPassword(e.target.value)}
            />
            <span className={`text-[11px] mt-1 block ${tooShort ? 'text-amber-600' : 'text-gray-400'}`}>
              At least {MIN_PASSWORD_LENGTH} characters. This account has no MFA and no cloud lockout behind
              it, so length is the protection.
            </span>
          </label>

          {askBreakGlass && (
            <label className="flex items-start gap-2 rounded-md bg-amber-50 border border-amber-200 px-3 py-2.5">
              <input
                type="checkbox" className="mt-0.5"
                checked={breakGlass} onChange={e => setBreakGlass(e.target.checked)}
              />
              <span className="text-xs text-amber-900">
                <span className="font-medium">Make this the break-glass account.</span> It is always an owner,
                cannot be deleted or disabled, and keeps working even if local accounts are switched off from
                the cloud console. Every sign-in is logged and reported.
              </span>
            </label>
          )}

          {create.isError && (
            <p className="text-xs text-red-600 flex items-start gap-1">
              <AlertCircle size={12} className="mt-0.5 flex-shrink-0" />
              {errorText(create.error, 'Could not create the account')}
            </p>
          )}
        </div>

        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
            Cancel
          </button>
          <button
            type="submit"
            disabled={create.isPending || !email.trim() || password.length < MIN_PASSWORD_LENGTH}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {create.isPending ? <Loader2 size={13} className="animate-spin" /> : <UserPlus size={13} />}
            Create
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Password reset ----

function ResetPasswordModal({ user, onClose }: { user: LocalUser; onClose: () => void }) {
  const [password, setPassword] = useState('')
  const reset = useResetLocalUserPassword()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    reset.mutate({ id: user.id, password }, { onSuccess: onClose })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[400px] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Reset password</p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>
        <div className="px-5 py-4 space-y-3">
          <p className="text-xs text-gray-500">
            Setting a new password for <span className="font-medium text-gray-900">{user.email}</span>. Any
            session they currently hold ends immediately.
          </p>
          <label className="block">
            <span className="text-xs text-gray-500">New password</span>
            <input
              type="password" required autoFocus autoComplete="new-password"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={password} onChange={e => setPassword(e.target.value)}
            />
          </label>
          {reset.isError && (
            <p className="text-xs text-red-600 flex items-start gap-1">
              <AlertCircle size={12} className="mt-0.5 flex-shrink-0" />
              {errorText(reset.error, 'Could not reset the password')}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
            Cancel
          </button>
          <button
            type="submit"
            disabled={reset.isPending || password.length < MIN_PASSWORD_LENGTH}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {reset.isPending ? <Loader2 size={13} className="animate-spin" /> : <KeyRound size={13} />}
            Set password
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Row ----

function UserRow({ user, isSelf }: { user: LocalUser; isSelf: boolean }) {
  const update = useUpdateLocalUser()
  const remove = useDeleteLocalUser()
  const [resetting, setResetting] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const locked = user.break_glass
  const actionError = update.error ?? remove.error

  return (
    <>
      <tr className={user.disabled ? 'bg-gray-50/70' : undefined}>
        <td className="px-4 py-3">
          <div className="flex items-center gap-2">
            <span className={`text-sm font-medium ${user.disabled ? 'text-gray-400' : 'text-gray-900'}`}>
              {user.email}
            </span>
            {user.break_glass && (
              <span
                className="text-[10px] uppercase tracking-wide font-semibold text-amber-700 bg-amber-100 border border-amber-200 rounded px-1.5 py-0.5"
                title="The offline way in. Cannot be deleted, disabled, or demoted."
              >
                Break-glass
              </span>
            )}
            {isSelf && (
              <span className="text-[10px] uppercase tracking-wide font-semibold text-blue-700 bg-blue-50 border border-blue-200 rounded px-1.5 py-0.5">
                You
              </span>
            )}
            {user.disabled && (
              <span className="text-[10px] uppercase tracking-wide font-semibold text-gray-500 bg-gray-100 border border-gray-200 rounded px-1.5 py-0.5">
                Disabled
              </span>
            )}
          </div>
          {user.name && <p className="text-xs text-gray-500 mt-0.5">{user.name}</p>}
        </td>

        <td className="px-4 py-3">
          <select
            className="border border-gray-200 rounded-md px-2 py-1 text-xs bg-white disabled:bg-gray-100 disabled:text-gray-400 focus:outline-none focus:ring-2 focus:ring-blue-300"
            value={user.role}
            disabled={locked || update.isPending}
            onChange={e => update.mutate({ id: user.id, role: e.target.value as Role })}
            title={locked ? 'The break-glass account is always an owner' : undefined}
          >
            {ROLES.map(r => <option key={r.value} value={r.value}>{r.label}</option>)}
          </select>
        </td>

        <td className="px-4 py-3 text-xs text-gray-500">{formatDate(user.last_login_at)}</td>
        <td className="px-4 py-3 text-xs text-gray-500">{formatDate(user.created_at)}</td>

        <td className="px-4 py-3">
          <div className="flex items-center justify-end gap-1">
            <button
              onClick={() => setResetting(true)}
              className="flex items-center gap-1 text-xs text-gray-600 hover:text-gray-900 px-2 py-1 rounded hover:bg-gray-100 transition-colors"
              title="Set a new password"
            >
              <KeyRound size={12} /> Password
            </button>

            <button
              onClick={() => update.mutate({ id: user.id, disabled: !user.disabled })}
              disabled={locked || isSelf || update.isPending}
              className="text-xs text-gray-600 hover:text-gray-900 px-2 py-1 rounded hover:bg-gray-100 disabled:opacity-40 disabled:hover:bg-transparent transition-colors"
              title={
                locked ? 'The break-glass account cannot be disabled'
                  : isSelf ? 'You cannot disable your own account'
                  : user.disabled ? 'Allow this account to sign in again'
                  : 'Block this account from signing in'
              }
            >
              {user.disabled ? 'Enable' : 'Disable'}
            </button>

            <button
              onClick={() => setConfirmDelete(true)}
              disabled={locked || isSelf || remove.isPending}
              className="text-xs text-red-600 hover:text-red-700 px-2 py-1 rounded hover:bg-red-50 disabled:opacity-40 disabled:hover:bg-transparent transition-colors"
              title={
                locked ? 'The break-glass account cannot be deleted'
                  : isSelf ? 'You cannot delete your own account'
                  : 'Remove this account'
              }
            >
              <Trash2 size={12} />
            </button>
          </div>
        </td>
      </tr>

      {actionError && (
        <tr>
          <td colSpan={5} className="px-4 pb-3">
            <p className="text-xs text-red-600 flex items-center gap-1">
              <AlertCircle size={12} /> {errorText(actionError, 'That change was refused')}
            </p>
          </td>
        </tr>
      )}

      {confirmDelete && (
        <tr>
          <td colSpan={5} className="px-4 pb-3">
            <div className="flex items-center gap-3 rounded-md bg-red-50 border border-red-200 px-3 py-2">
              <p className="text-xs text-red-900 flex-1">
                Delete <span className="font-medium">{user.email}</span>? This cannot be undone.
              </p>
              <button
                onClick={() => remove.mutate(user.id, { onSuccess: () => setConfirmDelete(false) })}
                disabled={remove.isPending}
                className="text-xs bg-red-600 text-white px-3 py-1 rounded-md hover:bg-red-700 disabled:opacity-50 transition-colors"
              >
                {remove.isPending ? 'Deleting…' : 'Delete'}
              </button>
              <button
                onClick={() => setConfirmDelete(false)}
                className="text-xs text-gray-600 hover:text-gray-900 px-2 py-1"
              >
                Cancel
              </button>
            </div>
          </td>
        </tr>
      )}

      {resetting && <ResetPasswordModal user={user} onClose={() => setResetting(false)} />}
    </>
  )
}

// ---- Audit trail ----

const EVENT_LABELS: Record<string, string> = {
  local_login: 'Signed in',
  break_glass_login: 'Break-glass sign-in',
  local_login_failed: 'Failed sign-in',
  cloud_login: 'Signed in (cloud account)',
  local_user_created: 'Account created',
  local_user_updated: 'Account changed',
  local_user_deleted: 'Account deleted',
  local_password_changed: 'Password changed',
}

function eventTone(kind: string): string {
  if (kind === 'break_glass_login') return 'text-amber-700'
  if (kind === 'local_login_failed') return 'text-red-600'
  return 'text-gray-900'
}

function AuditTrail({ events }: { events: AuthEvent[] }) {
  if (events.length === 0) {
    return <p className="px-5 py-4 text-xs text-gray-500">Nothing recorded yet.</p>
  }
  return (
    <ul className="divide-y divide-gray-100">
      {events.map(e => (
        <li key={e.id} className="px-5 py-2.5 flex items-baseline gap-3">
          <span className="text-[11px] text-gray-400 font-mono w-40 flex-shrink-0">
            {formatDate(e.timestamp)}
          </span>
          <span className={`text-xs font-medium ${eventTone(e.kind)}`}>
            {EVENT_LABELS[e.kind] ?? e.kind}
          </span>
          <span className="text-xs text-gray-500 truncate">
            {e.email}
            {e.remote_addr && ` · ${e.remote_addr}`}
            {e.detail && ` · ${e.detail}`}
          </span>
        </li>
      ))}
    </ul>
  )
}

// ---- Page ----

export default function Users() {
  const { data, isLoading, error } = useLocalUsers()
  const { data: me } = useMe()
  const { data: eventsData } = useAuthEvents(100)
  const [creating, setCreating] = useState(false)

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400">
        <Loader2 size={18} className="animate-spin" />
      </div>
    )
  }

  if (error) {
    return (
      <div className="max-w-3xl mx-auto px-6 py-8">
        <p className="text-sm text-red-600 flex items-center gap-1.5">
          <AlertCircle size={14} /> {errorText(error, 'Could not load local accounts')}
        </p>
      </div>
    )
  }

  const users = data?.users ?? []
  const policyEnabled = data?.local_accounts_enabled ?? true
  const hasBreakGlass = data?.has_break_glass ?? false

  return (
    <div className="bg-gray-50 min-h-full">
      <div className="max-w-4xl mx-auto px-6 py-8 space-y-6">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h1 className="text-xl font-bold text-gray-900">Local Accounts</h1>
            <p className="text-sm text-gray-500 mt-1 max-w-2xl">
              Accounts that live on this supervisor and are authenticated here, with no cloud round trip.
              They are for people who will never hold a Stratum account — building operators, commissioning
              technicians — and for getting in when the uplink is down. Stratum cloud users are granted
              access in the cloud console, not here.
            </p>
          </div>
          <button
            onClick={() => setCreating(true)}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-2 rounded-md hover:bg-blue-700 transition-colors flex-shrink-0"
          >
            <Plus size={14} /> New account
          </button>
        </div>

        {!hasBreakGlass && (
          <div className="flex items-start gap-3 rounded-lg border border-amber-200 bg-amber-50 px-5 py-4">
            <ShieldAlert size={16} className="text-amber-600 mt-0.5 flex-shrink-0" />
            <div>
              <p className="text-sm font-medium text-amber-900">No break-glass account</p>
              <p className="text-xs text-amber-800 mt-1">
                If the Stratum cloud becomes unreachable, nobody can sign in to this supervisor — and a WAN
                outage and the reason someone needs to get in are often the same event. Create one account
                and mark it break-glass. It stays usable no matter what the cloud says, and every use of it
                is logged and reported to the console.
              </p>
              <button
                onClick={() => setCreating(true)}
                className="mt-2.5 text-xs bg-amber-600 text-white px-3 py-1.5 rounded-md hover:bg-amber-700 transition-colors"
              >
                Create break-glass account
              </button>
            </div>
          </div>
        )}

        {!policyEnabled && (
          <div className="flex items-start gap-3 rounded-lg border border-gray-300 bg-white px-5 py-4">
            <CloudOff size={16} className="text-gray-500 mt-0.5 flex-shrink-0" />
            <div>
              <p className="text-sm font-medium text-gray-900">Local accounts are switched off for this instance</p>
              <p className="text-xs text-gray-600 mt-1">
                An owner disabled them in the Stratum cloud console. The accounts below still exist but are
                refused at sign-in. The break-glass account is the one exception — a policy fetched from the
                cloud must never be what locks an operator out of a building. Re-enable local accounts in the
                console to restore the rest.
              </p>
            </div>
          </div>
        )}

        <section>
          <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">
            Accounts on this supervisor
          </h2>
          <div className="bg-white rounded-lg border border-gray-200 overflow-hidden">
            {users.length === 0 ? (
              <p className="px-5 py-8 text-sm text-gray-500 text-center">
                No local accounts yet. Everyone signs in with their Stratum cloud account.
              </p>
            ) : (
              <table className="w-full">
                <thead>
                  <tr className="bg-gray-50 border-b border-gray-200">
                    <th className="px-4 py-2 text-left text-[11px] font-semibold text-gray-500 uppercase tracking-wider">Account</th>
                    <th className="px-4 py-2 text-left text-[11px] font-semibold text-gray-500 uppercase tracking-wider">Role</th>
                    <th className="px-4 py-2 text-left text-[11px] font-semibold text-gray-500 uppercase tracking-wider">Last sign-in</th>
                    <th className="px-4 py-2 text-left text-[11px] font-semibold text-gray-500 uppercase tracking-wider">Created</th>
                    <th className="px-4 py-2" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-100">
                  {users.map(u => (
                    <UserRow
                      key={u.id}
                      user={u}
                      isSelf={me?.source === 'local' && me.user_id === u.id}
                    />
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </section>

        <section>
          <div className="flex items-baseline justify-between mb-3">
            <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider">Sign-in activity</h2>
            <p className="text-[11px] text-gray-400 flex items-center gap-1">
              <AlertTriangle size={11} /> Also reported to the cloud console on each heartbeat
            </p>
          </div>
          <div className="bg-white rounded-lg border border-gray-200 overflow-hidden">
            <AuditTrail events={eventsData?.events ?? []} />
          </div>
        </section>
      </div>

      {creating && (
        <NewUserModal askBreakGlass={!hasBreakGlass} onClose={() => setCreating(false)} />
      )}
    </div>
  )
}
