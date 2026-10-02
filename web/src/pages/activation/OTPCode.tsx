import { useState } from 'react'
import { useActivateOTP } from '../../api/activation'

interface Props {
  onSuccess: () => void
  onBack: () => void
}

export default function OTPCode({ onSuccess, onBack }: Props) {
  const [code, setCode] = useState('')
  const otpMutation = useActivateOTP()

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    otpMutation.mutate({ code: code.trim() }, { onSuccess })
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
          <p className="text-xs uppercase tracking-widest text-teal-400/70 font-semibold mb-1">Provisioning</p>
          <h1 className="text-xl font-bold text-white">Enter provisioning code</h1>
          <p className="text-sm text-slate-400 mt-1">
            Generate a code in the Stratum console and paste it below. Codes expire after 15 minutes.
          </p>
        </div>

        <form
          onSubmit={handleSubmit}
          className="w-full space-y-3 rounded-xl border border-slate-800 bg-slate-900/80 backdrop-blur-sm p-5"
        >
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 tracking-wide uppercase">
              Provisioning code
            </label>
            <input
              type="text"
              required
              autoFocus
              value={code}
              onChange={e => setCode(e.target.value.toUpperCase())}
              placeholder="XXXXXXXX"
              maxLength={16}
              className="w-full rounded-lg bg-slate-800 border border-slate-700 px-3 py-2.5 text-sm font-mono tracking-widest text-white placeholder-slate-600 uppercase focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          {otpMutation.isError && (
            <p className="text-xs text-red-400 bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
              {otpMutation.error instanceof Error ? otpMutation.error.message : 'Invalid code'}
            </p>
          )}

          <button
            type="submit"
            disabled={otpMutation.isPending || !code.trim()}
            className="w-full rounded-lg bg-teal-600 hover:bg-teal-500 disabled:opacity-50 px-4 py-2.5 text-sm font-semibold text-white transition-colors"
          >
            {otpMutation.isPending ? 'Activating...' : 'Activate'}
          </button>
        </form>

        <button onClick={onBack} className="text-xs text-slate-600 hover:text-slate-400 transition-colors">
          ← Back
        </button>
      </div>
    </div>
  )
}
