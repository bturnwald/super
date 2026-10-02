import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useResetPassword } from '../api/auth'
import AuthLayout, { AuthAlert, AuthButton, authInput, authLabel } from '../components/AuthLayout'

export default function ResetPassword() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const reset = useResetPassword()

  const token = params.get('token') ?? ''
  const mismatch = confirm.length > 0 && password !== confirm

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (password !== confirm) return
    reset.mutate(
      { token, new_password: password },
      {
        onSuccess: () =>
          setTimeout(() => navigate('/login', { state: { passwordReset: true } }), 1500),
      },
    )
  }

  if (!token) {
    return (
      <AuthLayout
        eyebrow="Account recovery"
        title="That link isn't valid"
        subtitle="Reset links are single-use and expire. Request a fresh one and we'll send it straight over."
      >
        <Link
          to="/forgot-password"
          className="flex w-full items-center justify-center rounded-[4px] bg-st-amber-bright px-4 py-2.5 text-[13px] font-semibold text-st-bg transition-colors hover:bg-[#F29A42]"
        >
          Request a new link
        </Link>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout
      eyebrow="Account recovery"
      title="Choose a new password"
      subtitle="Minimum 8 characters. You'll be signed out everywhere else."
    >
      {reset.isSuccess ? (
        <div className="rounded-[6px] border border-st-line bg-st-surface p-5">
          <p className="text-[14px] font-semibold">Password updated</p>
          <p className="mt-2 font-serif text-[13.5px] text-st-text-muted">Redirecting to sign in…</p>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="password" className={authLabel}>
              New password
            </label>
            <input
              id="password"
              type="password"
              required
              autoFocus
              minLength={8}
              autoComplete="new-password"
              value={password}
              onChange={e => setPassword(e.target.value)}
              placeholder="Min. 8 characters"
              className={authInput}
            />
          </div>

          <div className="space-y-1.5">
            <label htmlFor="confirm" className={authLabel}>
              Confirm password
            </label>
            <input
              id="confirm"
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              aria-invalid={mismatch}
              aria-describedby={mismatch ? 'confirm-error' : undefined}
              value={confirm}
              onChange={e => setConfirm(e.target.value)}
              placeholder="••••••••"
              className={authInput}
            />
            {mismatch && (
              <p id="confirm-error" className="font-serif text-[12px] text-st-red-bright">
                Passwords don't match
              </p>
            )}
          </div>

          {reset.isError && (
            <AuthAlert>
              {reset.error instanceof Error
                ? reset.error.message
                : 'Reset failed — link may have expired'}
            </AuthAlert>
          )}

          <AuthButton type="submit" disabled={reset.isPending || password !== confirm}>
            {reset.isPending ? 'Updating…' : 'Update password'}
          </AuthButton>
        </form>
      )}
    </AuthLayout>
  )
}
