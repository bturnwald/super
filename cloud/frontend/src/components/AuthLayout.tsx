import { Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import NetworkBackdrop from './NetworkBackdrop'

/**
 * AuthLayout — the shell for every unauthenticated form page.
 *
 * Split-screen, which is the settled convention for auth pages (Stripe, Linear,
 * Vercel, Atlassian, Auth0's own templates) for one concrete reason: the form
 * gets a solid, uninterrupted surface. Credentials over artwork is a legibility
 * problem no amount of scrim really fixes, so the drawing is fenced into its own
 * panel where it can be fully present without competing.
 *
 * Below `lg` the visual panel is dropped entirely rather than moved behind the
 * form — a phone has no room to spare, and the form is the whole job there.
 * The form panel is also first in DOM order, so tab order and the mobile
 * stack both start with the thing the user came to do.
 */

/** Teal bloom replacing the app shell's Linear-purple one. */
const GLOW = {
  backgroundImage:
    'radial-gradient(ellipse 80% 50% at 50% -10%, rgba(11,110,127,0.20), transparent 70%)',
}

export const authLabel = 'block font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-muted'

export const authInput =
  'w-full rounded-[4px] border border-st-line bg-st-surface-2 px-3 py-2.5 font-display text-[13px] text-st-text ' +
  'placeholder:text-st-text-faint transition-colors focus:border-st-teal-bright focus:outline-none focus:ring-2 focus:ring-st-teal-bright/25'

export function AuthButton({
  children,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      {...props}
      className="flex w-full items-center justify-center rounded-[4px] bg-st-amber-bright px-4 py-2.5 text-[13px] font-semibold tracking-[0.01em] text-st-bg transition-colors hover:bg-[#F29A42] focus:outline-none focus:ring-2 focus:ring-st-amber-bright/50 focus:ring-offset-2 focus:ring-offset-st-bg disabled:cursor-not-allowed disabled:opacity-55"
    >
      {children}
    </button>
  )
}

/** Inline status block. `tone` picks the signal colour. */
export function AuthAlert({
  tone = 'error',
  children,
}: {
  tone?: 'error' | 'success' | 'info'
  children: React.ReactNode
}) {
  const tones = {
    error: 'border-st-red/45 bg-st-red-wash text-st-red-bright',
    success: 'border-st-green/40 bg-st-green-wash text-st-green-bright',
    info: 'border-st-teal/40 bg-st-teal-wash text-st-teal-bright',
  }
  return (
    <div role={tone === 'error' ? 'alert' : 'status'} className={`rounded-[5px] border px-3 py-2.5 ${tones[tone]}`}>
      <p className="font-serif text-[13px] leading-relaxed">{children}</p>
    </div>
  )
}

export default function AuthLayout({
  eyebrow,
  title,
  subtitle,
  children,
  below,
}: {
  eyebrow: string
  title: string
  subtitle?: React.ReactNode
  children: React.ReactNode
  /** Links or secondary actions placed under the form. */
  below?: React.ReactNode
}) {
  return (
    <div className="min-h-screen bg-st-bg font-display text-st-text lg:grid lg:grid-cols-2">
      {/* ── Form panel — solid, nothing behind the fields ─────────────────────
          Kept first in the DOM while rendering second on wide screens: the
          aside holds no focusable elements, so this puts the form first for
          keyboard and screen-reader users and first in the mobile stack, while
          the drawing still reads on the left visually. */}
      <div className="flex min-h-screen flex-col px-6 sm:px-10 lg:order-2" style={GLOW}>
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

        <main className="flex flex-1 items-center justify-center py-8">
          <div className="w-full max-w-[400px]">
            <div className="mb-6">
              <p className="mb-2 font-mono text-[10px] uppercase tracking-[0.16em] text-st-teal-bright">
                {eyebrow}
              </p>
              <h1 className="text-[26px] font-semibold leading-[1.15] tracking-tight">{title}</h1>
              {subtitle && (
                <p className="mt-2 font-serif text-[14px] leading-relaxed text-st-text-muted">
                  {subtitle}
                </p>
              )}
            </div>

            {children}

            {below && <div className="mt-5">{below}</div>}
          </div>
        </main>

        <footer className="flex h-[56px] flex-shrink-0 items-center">
          <p className="font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint">
            ecoLogik · Building Automation
          </p>
        </footer>
      </div>

      {/* ── Visual panel — the drawing gets its own territory ─────────────── */}
      <aside className="relative hidden overflow-hidden border-r border-st-line bg-st-sunken lg:order-1 lg:block">
        <NetworkBackdrop />
        <div className="absolute inset-0 bg-gradient-to-t from-st-sunken via-st-sunken/55 to-transparent" />

        <div className="absolute inset-0 z-10 flex flex-col justify-end p-12">
          <p className="font-mono text-[10px] uppercase tracking-[0.16em] text-st-teal-bright">
            Supervisor network
          </p>
          <p className="mt-3 max-w-md font-serif text-[19px] leading-relaxed text-st-text">
            Live data from every site you manage — no VPN, no drive out to the
            building, no phone call to the integrator.
          </p>
          <div className="mt-7 flex flex-wrap items-center gap-x-3 gap-y-2 font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint">
            <span>BACnet/IP</span>
            <span className="text-st-line-strong">·</span>
            <span>MS/TP via router</span>
            <span className="text-st-line-strong">·</span>
            <span>COV subscriptions</span>
          </div>
        </div>
      </aside>
    </div>
  )
}
