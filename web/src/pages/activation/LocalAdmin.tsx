import { useState } from 'react'
import { useActivateLocalOwner } from '../../api/activation'
import { MIN_PASSWORD_LENGTH } from '../../api/users'

interface Props {
  onSuccess: () => void
  onBack: () => void
}

/**
 * Wizard step that collects the break-glass owner account.
 *
 * It is deliberately not skippable. A supervisor whose only way in is the cloud
 * has no way in at all during a WAN outage, and on a building controller the
 * outage and the reason someone needs to get in are frequently the same event.
 * Collecting this at activation is the one moment an integrator is guaranteed
 * to be standing at the machine.
 */
export default function LocalAdmin({ onSuccess, onBack }: Props) {
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const localOwner = useActivateLocalOwner()

  const mismatch = confirm.length > 0 && password !== confirm
  const tooShort = password.length > 0 && password.length < MIN_PASSWORD_LENGTH
  const ready = email.trim() !== '' && password.length >= MIN_PASSWORD_LENGTH && password === confirm

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!ready) return
    localOwner.mutate({ email: email.trim(), name: name.trim(), password }, { onSuccess })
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
        style={{ background: 'radial-gradient(ellipse 60% 50% at 50% 80%, rgba(20,184,166,0.04), transparent)' }}
      />

      <div className="relative z-10 w-full max-w-sm flex flex-col items-center gap-7">
        <div className="text-center">
          <p className="text-xs uppercase tracking-widest text-teal-400/70 font-semibold mb-1">Step 2 of 3</p>
          <h1 className="text-xl font-bold text-white">Create the on-site account</h1>
          <p className="text-sm text-slate-400 mt-1">
            One account stored on this supervisor, so someone can always get in when the internet is down.
          </p>
        </div>

        <form
          onSubmit={handleSubmit}
          className="w-full space-y-3 rounded-xl border border-slate-800 bg-slate-900/80 backdrop-blur-sm p-5"
        >
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">
              Sign-in email
            </label>
            <input
              type="email" required autoFocus autoComplete="off"
              value={email} onChange={e => setEmail(e.target.value)}
              placeholder="onsite@building.example"
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
            <p className="text-[11px] text-slate-500 mt-1">
              Does not have to be a real mailbox — nothing is ever sent to it.
            </p>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">
              Name <span className="text-slate-600 normal-case tracking-normal">(optional)</span>
            </label>
            <input
              value={name} onChange={e => setName(e.target.value)}
              placeholder="Site owner"
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white placeholder-slate-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">
              Password
            </label>
            <input
              type="password" required autoComplete="new-password"
              value={password} onChange={e => setPassword(e.target.value)}
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
            <p className={`text-[11px] mt-1 ${tooShort ? 'text-amber-400' : 'text-slate-500'}`}>
              At least {MIN_PASSWORD_LENGTH} characters. Store it somewhere you can reach without this
              building's network.
            </p>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">
              Confirm password
            </label>
            <input
              type="password" required autoComplete="new-password"
              value={confirm} onChange={e => setConfirm(e.target.value)}
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm text-white focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
            {mismatch && <p className="text-[11px] text-amber-400 mt-1">The two passwords do not match.</p>}
          </div>

          <p className="text-[11px] text-slate-500 bg-slate-800/60 border border-slate-700/60 rounded-lg px-3 py-2 leading-relaxed">
            This is the break-glass account. It is always an owner, cannot be deleted or disabled, and works
            even if local accounts are later switched off from the cloud console. Every sign-in with it is
            logged here and reported to your console.
          </p>

          {localOwner.isError && (
            <p className="text-xs text-red-400 bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
              {localOwner.error instanceof Error ? localOwner.error.message : 'Could not save the account'}
            </p>
          )}

          <button
            type="submit"
            disabled={localOwner.isPending || !ready}
            className="w-full rounded-lg bg-teal-600 hover:bg-teal-500 disabled:opacity-50 px-4 py-2.5 text-sm font-semibold text-white transition-colors"
          >
            {localOwner.isPending ? 'Saving…' : 'Continue'}
          </button>
        </form>

        <button onClick={onBack} className="text-xs text-slate-600 hover:text-slate-400 transition-colors">
          ← Back
        </button>
      </div>
    </div>
  )
}
