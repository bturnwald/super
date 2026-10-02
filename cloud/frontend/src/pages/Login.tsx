import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useLogin } from '../api/auth'
import AuthLayout, { AuthAlert, AuthButton, authInput, authLabel } from '../components/AuthLayout'
import { useAuth } from '../context/AuthContext'

export default function Login() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const state = location.state as { verified?: boolean; passwordReset?: boolean } | null

  const loginMutation = useLogin(res => {
    login(res.account_type)
    navigate('/instances', { replace: true })
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    loginMutation.mutate({ email, password })
  }

  return (
    <AuthLayout
      eyebrow="Console access"
      title="Sign in to Stratum"
      subtitle="Supervisory control for the buildings you look after."
      below={
        <p className="text-center font-serif text-[13px] text-st-text-muted">
          Don't have an account?{' '}
          <Link
            to="/register"
            className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
          >
            Create one
          </Link>
        </p>
      }
    >
      {state?.verified && (
        <div className="mb-4">
          <AuthAlert tone="success">Email verified — sign in to get started.</AuthAlert>
        </div>
      )}
      {state?.passwordReset && (
        <div className="mb-4">
          <AuthAlert tone="success">Password updated — sign in with your new password.</AuthAlert>
        </div>
      )}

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

        <div className="space-y-1.5">
          <div className="flex items-baseline justify-between">
            <label htmlFor="password" className={authLabel}>
              Password
            </label>
            <Link
              to="/forgot-password"
              className="text-[11px] text-st-text-muted underline-offset-2 transition-colors hover:text-st-teal-bright hover:underline"
            >
              Forgot password?
            </Link>
          </div>
          <input
            id="password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={e => setPassword(e.target.value)}
            placeholder="••••••••"
            className={authInput}
          />
        </div>

        {loginMutation.isError && (
          <AuthAlert>
            {loginMutation.error instanceof Error
              ? loginMutation.error.message
              : 'Invalid credentials'}
          </AuthAlert>
        )}

        <AuthButton type="submit" disabled={loginMutation.isPending}>
          {loginMutation.isPending ? 'Signing in…' : 'Continue'}
        </AuthButton>
      </form>
    </AuthLayout>
  )
}
