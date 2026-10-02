import { ChevronLeft, Settings2, User, Zap } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { type AccountType, useRegister } from '../api/auth'
import AuthLayout, { AuthAlert, AuthButton, authInput, authLabel } from '../components/AuthLayout'

/** Teal bloom, matching AuthLayout's form panel. */
const GLOW = {
  backgroundImage:
    'radial-gradient(ellipse 65% 45% at 50% -8%, rgba(11,110,127,0.20), transparent 70%)',
}

// ─── Step 1: account type selection ──────────────────────────────────────────

const TYPES: {
  id: AccountType
  icon: React.ElementType
  label: string
  sub: string
  bullets: string[]
  accent: 'teal' | 'green'
}[] = [
  {
    id: 'integrator',
    icon: Settings2,
    label: 'BAS Integrator',
    sub: 'I install and manage building automation systems for clients.',
    bullets: [
      'Manage a fleet of sites from one console',
      'Remote provisioning via one-time codes',
      'Role-based client access',
      'Point read / write and live diagnostics',
    ],
    accent: 'teal',
  },
  {
    id: 'user',
    icon: User,
    label: 'User / Operator',
    sub: 'I have been invited to monitor or operate a building system.',
    bullets: [
      'Live device and point status',
      'Fault and offline alerts',
      'Full event history and audit trail',
      'No VPN or integrator call required',
    ],
    accent: 'green',
  },
]

/**
 * The chooser sits on a wide centred page rather than in AuthLayout's narrow
 * form rail — two comparison cards need the width, and there is nothing here to
 * protect from the backdrop, so the page stays clean instead.
 */
function TypeStep({ onSelect }: { onSelect: (t: AccountType) => void }) {
  return (
    <div className="flex min-h-screen flex-col bg-st-bg px-6 font-display text-st-text" style={GLOW}>
      <header className="flex h-[64px] flex-shrink-0 items-center">
        <Link to="/" className="group flex items-center gap-2">
          <span className="flex h-[22px] w-[22px] items-center justify-center rounded-[4px] border border-st-teal/40 bg-st-teal-wash">
            <Zap size={12} className="text-st-teal-bright" strokeWidth={2} />
          </span>
          <span className="text-[13px] font-semibold tracking-tight transition-colors group-hover:text-st-teal-bright">
            Stratum
          </span>
        </Link>
      </header>

      <main className="flex flex-1 items-center justify-center py-10">
        <div className="w-full max-w-[720px]">
          <div className="mb-9 text-center">
            <p className="mb-2 font-mono text-[10px] uppercase tracking-[0.16em] text-st-teal-bright">
              Create account
            </p>
            <h1 className="text-[28px] font-semibold leading-[1.15] tracking-tight">
              What best describes your role?
            </h1>
            <p className="mx-auto mt-2 max-w-md font-serif text-[14px] leading-relaxed text-st-text-muted">
              This sets what you see first. You can be invited to other sites later either way.
            </p>
          </div>

          <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
            {TYPES.map(({ id, icon: Icon, label, sub, bullets, accent }) => {
              const ring = accent === 'teal' ? 'border-st-teal/45' : 'border-st-green/40'
              const chip =
                accent === 'teal'
                  ? 'border-st-teal/40 bg-st-teal-wash text-st-teal-bright'
                  : 'border-st-green/40 bg-st-green-wash text-st-green-bright'
              const dot = accent === 'teal' ? 'bg-st-teal-bright' : 'bg-st-green-bright'
              return (
                <button
                  key={id}
                  onClick={() => onSelect(id)}
                  className={`group rounded-[7px] border ${ring} bg-st-surface p-6 text-left transition-colors hover:border-st-teal-bright/60 hover:bg-st-surface-2 focus:outline-none focus:ring-2 focus:ring-st-teal-bright/35`}
                >
                  <span
                    className={`mb-4 flex h-10 w-10 items-center justify-center rounded-[6px] border ${chip}`}
                  >
                    <Icon size={18} strokeWidth={1.9} />
                  </span>
                  <p className="mb-1.5 text-[15px] font-semibold">{label}</p>
                  <p className="mb-4 font-serif text-[13.5px] leading-relaxed text-st-text-muted">
                    {sub}
                  </p>
                  <ul className="space-y-1.5">
                    {bullets.map(b => (
                      <li
                        key={b}
                        className="flex items-start gap-2 font-serif text-[13px] leading-snug text-st-text-muted"
                      >
                        <span className={`mt-[6px] h-1 w-1 flex-shrink-0 rounded-full ${dot}`} />
                        {b}
                      </li>
                    ))}
                  </ul>
                  <span className="mt-5 inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-st-amber-bright">
                    Get started
                    <span className="inline-block transition-transform group-hover:translate-x-0.5">
                      →
                    </span>
                  </span>
                </button>
              )
            })}
          </div>

          <p className="mt-7 text-center font-serif text-[13px] text-st-text-muted">
            Already have an account?{' '}
            <Link
              to="/login"
              className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
            >
              Sign in
            </Link>
          </p>
        </div>
      </main>

      <footer className="flex h-[56px] flex-shrink-0 items-center">
        <p className="font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint">
          ecoLogik · Building Automation
        </p>
      </footer>
    </div>
  )
}

// ─── Step 2: account details ──────────────────────────────────────────────────

function DetailsStep({ accountType, onBack }: { accountType: AccountType; onBack: () => void }) {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const navigate = useNavigate()
  const register = useRegister()

  const typeLabel = accountType === 'integrator' ? 'BAS Integrator' : 'User / Operator'

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    register.mutate(
      { name, email, password, account_type: accountType },
      { onSuccess: () => navigate('/verify-email', { state: { email } }) },
    )
  }

  return (
    <AuthLayout
      eyebrow={typeLabel}
      title="Create your account"
      subtitle="One account covers every site you're given access to."
      below={
        <button
          onClick={onBack}
          className="flex w-full items-center justify-center gap-1.5 text-[12px] text-st-text-muted transition-colors hover:text-st-teal-bright"
        >
          <ChevronLeft size={13} />
          Change account type
        </button>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="space-y-1.5">
          <label htmlFor="name" className={authLabel}>
            Full name
          </label>
          <input
            id="name"
            type="text"
            required
            autoFocus
            autoComplete="name"
            value={name}
            onChange={e => setName(e.target.value)}
            placeholder="Jane Smith"
            className={authInput}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="email" className={authLabel}>
            Email
          </label>
          <input
            id="email"
            type="email"
            required
            autoComplete="email"
            value={email}
            onChange={e => setEmail(e.target.value)}
            placeholder="you@company.com"
            className={authInput}
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor="password" className={authLabel}>
            Password
          </label>
          <input
            id="password"
            type="password"
            required
            autoComplete="new-password"
            minLength={8}
            value={password}
            onChange={e => setPassword(e.target.value)}
            placeholder="Min. 8 characters"
            className={authInput}
          />
        </div>

        {register.isError && (
          <AuthAlert>
            {register.error instanceof Error ? register.error.message : 'Registration failed'}
          </AuthAlert>
        )}

        <AuthButton type="submit" disabled={register.isPending}>
          {register.isPending ? 'Creating account…' : 'Create account'}
        </AuthButton>
      </form>
    </AuthLayout>
  )
}

// ─── Page orchestrator ────────────────────────────────────────────────────────

/**
 * Landing's owner CTA historically linked `?type=owner`, which matches neither
 * arm of AccountType and silently dropped the preselection. Kept as an alias so
 * any link already in the wild still lands on the right step.
 */
function normalizeType(raw: string | null): AccountType | null {
  if (raw === 'integrator') return 'integrator'
  if (raw === 'user' || raw === 'owner') return 'user'
  return null
}

export default function Register() {
  const [params] = useSearchParams()
  const [accountType, setAccountType] = useState<AccountType | null>(
    normalizeType(params.get('type')),
  )

  if (!accountType) {
    return <TypeStep onSelect={setAccountType} />
  }

  return <DetailsStep accountType={accountType} onBack={() => setAccountType(null)} />
}
