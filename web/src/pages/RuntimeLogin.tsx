import { useState } from 'react'
import { CloudOff } from 'lucide-react'
import { useLogin } from '../api/auth'
import { useHealth } from '../api/license'

function Cityscape() {
  const G = 210

  const bldgs = [
    { x: 20,   w: 52,  h: 88  },
    { x: 92,   w: 68,  h: 148 },
    { x: 180,  w: 46,  h: 62  },
    { x: 248,  w: 62,  h: 118 },
    { x: 334,  w: 84,  h: 172 },
    { x: 442,  w: 52,  h: 80  },
    { x: 516,  w: 70,  h: 136 },
    { x: 612,  w: 78,  h: 100 },
    { x: 718,  w: 86,  h: 162 },
    { x: 832,  w: 54,  h: 88  },
    { x: 910,  w: 72,  h: 142 },
    { x: 1010, w: 62,  h: 112 },
    { x: 1100, w: 80,  h: 175 },
    { x: 1210, w: 48,  h: 70  },
    { x: 1282, w: 66,  h: 128 },
    { x: 1376, w: 56,  h: 96  },
  ]

  const tops = bldgs.map(b => ({ x: b.x + b.w / 2, y: G - b.h }))

  const conns = [
    { a: 0,  b: 1,  dur: 3.2, t0: 0.0 },
    { a: 1,  b: 3,  dur: 4.1, t0: 1.3 },
    { a: 2,  b: 3,  dur: 3.7, t0: 0.6 },
    { a: 3,  b: 4,  dur: 2.9, t0: 2.1 },
    { a: 4,  b: 5,  dur: 4.4, t0: 0.4 },
    { a: 4,  b: 6,  dur: 3.5, t0: 1.8 },
    { a: 5,  b: 6,  dur: 5.1, t0: 0.9 },
    { a: 6,  b: 7,  dur: 3.8, t0: 2.4 },
    { a: 7,  b: 8,  dur: 4.2, t0: 0.2 },
    { a: 6,  b: 8,  dur: 6.1, t0: 1.5 },
    { a: 8,  b: 10, dur: 3.1, t0: 0.7 },
    { a: 9,  b: 10, dur: 4.8, t0: 1.1 },
    { a: 10, b: 11, dur: 3.6, t0: 2.3 },
    { a: 10, b: 12, dur: 5.4, t0: 0.5 },
    { a: 11, b: 12, dur: 3.3, t0: 1.9 },
    { a: 12, b: 14, dur: 4.0, t0: 0.3 },
    { a: 13, b: 14, dur: 3.7, t0: 1.6 },
    { a: 14, b: 15, dur: 4.5, t0: 0.8 },
  ]

  return (
    <svg
      viewBox={`0 0 1460 ${G}`}
      className="w-full h-full"
      preserveAspectRatio="xMidYMax meet"
      aria-hidden="true"
    >
      <defs>
        {conns.map((c, i) => (
          <path key={i} id={`ln${i}`} d={`M ${tops[c.a].x} ${tops[c.a].y} L ${tops[c.b].x} ${tops[c.b].y}`} />
        ))}
        <filter id="glow">
          <feGaussianBlur stdDeviation="2.5" result="blur" />
          <feMerge><feMergeNode in="blur" /><feMergeNode in="SourceGraphic" /></feMerge>
        </filter>
      </defs>

      {/* Ground line */}
      <line x1={0} y1={G} x2={1460} y2={G} stroke="hsl(185 70% 40%)" strokeOpacity={0.2} strokeWidth={1} />

      {/* Buildings */}
      {bldgs.map((b, i) => {
        const floorCount = Math.max(2, Math.floor(b.h / 22))
        const floorH = b.h / floorCount
        return (
          <g key={i}>
            <rect
              x={b.x} y={G - b.h}
              width={b.w} height={b.h}
              fill="none"
              stroke="hsl(185 55% 42%)"
              strokeOpacity={0.5}
              strokeWidth={0.8}
            />
            {Array.from({ length: floorCount - 1 }, (_, row) => (
              <line
                key={row}
                x1={b.x + 1}       y1={G - b.h + (row + 1) * floorH}
                x2={b.x + b.w - 1} y2={G - b.h + (row + 1) * floorH}
                stroke="hsl(185 55% 42%)"
                strokeOpacity={0.12}
                strokeWidth={0.5}
              />
            ))}
            {/* Rooftop beacon */}
            <circle cx={tops[i].x} cy={tops[i].y} r={2} fill="hsl(185 100% 65%)" filter="url(#glow)">
              <animate attributeName="opacity" values="1;0.15;1" dur={`${2.2 + i * 0.31}s`} repeatCount="indefinite" />
            </circle>
            <circle cx={tops[i].x} cy={tops[i].y} r={3} fill="none" stroke="hsl(185 90% 60%)">
              <animate attributeName="r"              values="2;9;2"     dur={`${2.2 + i * 0.31}s`} repeatCount="indefinite" />
              <animate attributeName="stroke-opacity" values="0.5;0;0.5" dur={`${2.2 + i * 0.31}s`} repeatCount="indefinite" />
            </circle>
          </g>
        )
      })}

      {/* Connection lines */}
      {conns.map((c, i) => (
        <line
          key={i}
          x1={tops[c.a].x} y1={tops[c.a].y}
          x2={tops[c.b].x} y2={tops[c.b].y}
          stroke="hsl(185 70% 50%)"
          strokeOpacity={0.18}
          strokeWidth={0.75}
        />
      ))}

      {/* Data pulses */}
      {conns.map((c, i) => (
        <circle key={i} r={2.5} fill="hsl(185 100% 72%)" filter="url(#glow)">
          <animateMotion dur={`${c.dur}s`} begin={`${c.t0}s`} repeatCount="indefinite">
            <mpath xlinkHref={`#ln${i}`} />
          </animateMotion>
        </circle>
      ))}
    </svg>
  )
}

// Turn the client's `API 502: {"error":"..."}` into the sentence the server
// actually wrote, which for a cloud outage is the one that tells an operator
// what to do next.
function loginErrorText(err: unknown): string {
  if (!(err instanceof Error)) return 'Login failed. Please try again.'
  const match = err.message.match(/\{"error":"(.*)"\}/)
  if (match) return match[1]
  if (err.message.includes('401')) return 'Invalid email or password.'
  return 'Login failed. Please try again.'
}

export default function RuntimeLogin() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const login = useLogin()
  const { data: health } = useHealth()

  // Cloud sign-in is the default path, so an operator standing at a supervisor
  // whose uplink is down needs to be told that before they try their Stratum
  // password three times and conclude the machine is broken.
  const cloudDown = health?.cloud?.reachable === false
  const localAvailable = health?.local_login_available ?? false

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    login.mutate({ email, password })
  }

  return (
    <div className="min-h-screen bg-gray-950 flex flex-col">
      {/* Login — pinned near top */}
      <div className="flex flex-col items-center pt-20 px-4">
        <div className="mb-7 text-center">
          <p className="text-xs tracking-[0.25em] text-teal-500 uppercase font-medium mb-3">
            ecoLogik
          </p>
          <h1 className="text-3xl font-bold text-white tracking-tight">Stratum</h1>
          <p className="mt-1.5 text-sm text-gray-500">Sign in to access your building</p>
          <p className="mt-1 text-xs text-gray-600">
            Use your Stratum account, or an account held on this supervisor.
          </p>
        </div>

        {cloudDown && (
          <div className="w-full max-w-sm mb-4 rounded-lg border border-amber-800/60 bg-amber-950/40 px-4 py-3 flex items-start gap-2.5">
            <CloudOff size={15} className="text-amber-500 mt-0.5 flex-shrink-0" />
            <div className="text-xs leading-relaxed">
              <p className="font-medium text-amber-300">Stratum cloud unreachable</p>
              <p className="text-amber-200/70 mt-0.5">
                {localAvailable
                  ? 'Stratum account sign-in is unavailable until the connection returns. Sign in with an account held on this supervisor.'
                  : 'Stratum account sign-in is unavailable until the connection returns, and this supervisor has no local account to fall back on.'}
              </p>
            </div>
          </div>
        )}

        <form
          onSubmit={handleSubmit}
          className="w-full max-w-sm space-y-4 rounded-xl border border-teal-900/60 bg-gray-950/90 backdrop-blur-sm p-6"
        >
          <div>
            <label className="block text-xs font-medium text-gray-400 mb-1.5 tracking-wide uppercase">
              Email
            </label>
            <input
              type="email"
              required
              autoFocus
              autoComplete="email"
              value={email}
              onChange={e => setEmail(e.target.value)}
              placeholder="you@example.com"
              className="w-full rounded-lg bg-gray-900 border border-gray-800 px-3 py-2.5 text-sm text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          <div>
            <label className="block text-xs font-medium text-gray-400 mb-1.5 tracking-wide uppercase">
              Password
            </label>
            <input
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={e => setPassword(e.target.value)}
              className="w-full rounded-lg bg-gray-900 border border-gray-800 px-3 py-2.5 text-sm text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-teal-500 focus:border-teal-700 transition-colors"
            />
          </div>

          {login.isError && (
            <p className="text-xs text-red-400">{loginErrorText(login.error)}</p>
          )}

          <button
            type="submit"
            disabled={login.isPending}
            className="w-full rounded-lg bg-teal-600 hover:bg-teal-500 disabled:opacity-50 px-4 py-2.5 text-sm font-semibold text-white transition-colors"
          >
            {login.isPending ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
      </div>

      {/* Spacer */}
      <div className="flex-1 min-h-[40px]" />

      {/* Cityscape strip */}
      <div className="h-56 flex-shrink-0">
        <Cityscape />
      </div>
    </div>
  )
}
