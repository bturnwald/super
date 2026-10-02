import { useState } from 'react'
import { useActivateLogin } from '../../api/activation'

interface Props {
  onSuccess: (email: string, password: string) => void
}

export default function Login({ onSuccess }: Props) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const login = useActivateLogin()

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    login.mutate({ email, password }, { onSuccess: () => onSuccess(email, password) })
  }

  return (
    <div
      className="min-h-screen flex flex-col items-center justify-center p-6 bg-slate-950 relative overflow-hidden"
      style={{
        backgroundImage: 'radial-gradient(circle, rgba(255,255,255,0.03) 1px, transparent 1px)',
        backgroundSize: '28px 28px',
      }}
    >
      <div
        className="absolute inset-0 pointer-events-none"
        style={{ background: 'radial-gradient(ellipse 60% 50% at 50% 80%, rgba(251,191,36,0.04), transparent)' }}
      />

      <div className="relative z-10 w-full max-w-sm flex flex-col items-center gap-7">
        {/* Not Provisioned badge */}
        <div className="flex flex-col items-center gap-3 text-center">
          <div className="relative">
            <div className="w-16 h-16 rounded-2xl bg-amber-500/10 border border-amber-500/20 flex items-center justify-center">
              <svg width="30" height="30" viewBox="0 0 36 36" fill="none" className="text-amber-400">
                <rect x="4" y="14" width="20" height="18" rx="2" stroke="currentColor" strokeWidth="1.75" />
                <rect x="8" y="20" width="4" height="5" rx="0.5" fill="currentColor" opacity="0.5" />
                <rect x="16" y="20" width="4" height="5" rx="0.5" fill="currentColor" opacity="0.5" />
                <path d="M10 14v-3a4 4 0 018 0v3" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
                <circle cx="28" cy="10" r="6" fill="hsl(38 92% 50% / 0.15)" stroke="currentColor" strokeWidth="1.5" />
                <path d="M28 8v2.5l1.5 1.5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </div>
            <span className="absolute -top-1 -right-1 flex h-3.5 w-3.5">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-amber-400 opacity-50" />
              <span className="relative inline-flex rounded-full h-3.5 w-3.5 bg-amber-400 border-2 border-slate-950" />
            </span>
          </div>
          <div>
            <p className="text-xs uppercase tracking-widest text-amber-400/70 font-semibold mb-1">Not Provisioned</p>
            <h1 className="text-xl font-bold text-white">Activate this device</h1>
            <p className="text-sm text-slate-400 mt-1">Sign in with your integrator account to begin.</p>
          </div>
        </div>

        {/* Login form */}
        <form
          onSubmit={handleSubmit}
          className="w-full space-y-3 rounded-xl border border-slate-800 bg-slate-900/80 backdrop-blur-sm p-5"
        >
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">Email</label>
            <input
              type="email"
              required
              autoFocus
              autoComplete="email"
              value={email}
              onChange={e => setEmail(e.target.value)}
              placeholder="you@company.com"
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">Password</label>
            <input
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={e => setPassword(e.target.value)}
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          {login.isError && (
            <p className="text-xs text-red-400 bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
              {login.error instanceof Error ? login.error.message : 'Login failed'}
            </p>
          )}

          <button
            type="submit"
            disabled={login.isPending}
            className="w-full rounded-lg bg-teal-600 hover:bg-teal-500 disabled:opacity-50 px-4 py-2.5 text-sm font-semibold text-white transition-colors"
          >
            {login.isPending ? 'Signing in...' : 'Sign in'}
          </button>
        </form>

        <p className="text-xs text-slate-700">Stratum · ecoLogik Building Automation</p>
      </div>
    </div>
  )
}
