import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useForgotPassword } from '../api/auth'
import AuthLayout, { AuthAlert, AuthButton, authInput, authLabel } from '../components/AuthLayout'

export default function ForgotPassword() {
  const [email, setEmail] = useState('')
  const forgot = useForgotPassword()

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    forgot.mutate(email)
  }

  return (
    <AuthLayout
      eyebrow="Account recovery"
      title="Reset your password"
      subtitle="We'll email you a link to set a new one."
      below={
        <p className="text-center font-serif text-[13px] text-st-text-muted">
          <Link
            to="/login"
            className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
          >
            Back to sign in
          </Link>
        </p>
      }
    >
      {forgot.isSuccess ? (
        <div className="rounded-[6px] border border-st-line bg-st-surface p-5">
          <p className="text-[14px] font-semibold">Check your inbox</p>
          <p className="mt-2 font-serif text-[13.5px] leading-relaxed text-st-text-muted">
            If that email is registered, a reset link is on its way. Check your spam folder if you
            don't see it.
          </p>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="email" className={authLabel}>
              Email
            </label>
            <input
              id="email"
              type="email"
              required
              autoFocus
              autoComplete="email"
              value={email}
              onChange={e => setEmail(e.target.value)}
              placeholder="you@company.com"
              className={authInput}
            />
          </div>

          {forgot.isError && <AuthAlert>Something went wrong. Please try again.</AuthAlert>}

          <AuthButton type="submit" disabled={forgot.isPending}>
            {forgot.isPending ? 'Sending…' : 'Send reset link'}
          </AuthButton>
        </form>
      )}
    </AuthLayout>
  )
}
