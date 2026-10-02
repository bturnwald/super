import { Mail } from 'lucide-react'
import { useEffect } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { useVerifyEmail } from '../api/auth'
import AuthLayout, { AuthAlert } from '../components/AuthLayout'

const backToSignIn = (
  <p className="text-center font-serif text-[13px] text-st-text-muted">
    <Link
      to="/login"
      className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
    >
      Back to sign in
    </Link>
  </p>
)

export default function VerifyEmail() {
  const [params] = useSearchParams()
  const location = useLocation()
  const navigate = useNavigate()

  const token = params.get('token')
  const email = (location.state as { email?: string } | null)?.email

  const verify = useVerifyEmail(token)

  useEffect(() => {
    if (verify.isSuccess) {
      const id = setTimeout(() => navigate('/login', { state: { verified: true } }), 2000)
      return () => clearTimeout(id)
    }
  }, [verify.isSuccess])

  // Arrived from the email link — show the verification result.
  if (token) {
    return (
      <AuthLayout
        eyebrow="Email verification"
        title={
          verify.isSuccess ? 'Email verified' : verify.isError ? 'Verification failed' : 'Verifying…'
        }
        subtitle={
          verify.isSuccess
            ? 'Redirecting you to sign in.'
            : verify.isError
              ? undefined
              : 'One moment while we confirm your link.'
        }
        below={verify.isError ? backToSignIn : undefined}
      >
        {verify.isError && (
          <div className="space-y-4">
            <AuthAlert>
              {verify.error instanceof Error ? verify.error.message : 'Invalid or expired link'}
            </AuthAlert>
            <p className="font-serif text-[13.5px] leading-relaxed text-st-text-muted">
              Verification links expire. Register again to get a fresh one, or contact support if
              this keeps happening.
            </p>
          </div>
        )}
        {verify.isSuccess && <AuthAlert tone="success">Your account is now active.</AuthAlert>}
      </AuthLayout>
    )
  }

  // Arrived straight after registration — the "check your inbox" screen.
  return (
    <AuthLayout
      eyebrow="Email verification"
      title="Check your inbox"
      below={
        <p className="text-center font-serif text-[13px] text-st-text-muted">
          Already verified?{' '}
          <Link
            to="/login"
            className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
          >
            Sign in
          </Link>
        </p>
      }
    >
      <div className="rounded-[6px] border border-st-line bg-st-surface p-6">
        <span className="mb-4 flex h-11 w-11 items-center justify-center rounded-[6px] border border-st-teal/40 bg-st-teal-wash">
          <Mail size={19} className="text-st-teal-bright" strokeWidth={1.9} />
        </span>
        <p className="font-serif text-[14px] leading-relaxed text-st-text-muted">
          We sent a verification link to{' '}
          {email ? (
            <span className="font-mono text-[13px] text-st-text">{email}</span>
          ) : (
            'your email address'
          )}
          . Click it to activate your account.
        </p>
      </div>
    </AuthLayout>
  )
}
