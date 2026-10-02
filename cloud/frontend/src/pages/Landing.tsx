import { Activity, AlertTriangle, Building2, Check as CheckIcon, Key, Server, Settings2, Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import NetworkBackdrop from '../components/NetworkBackdrop'

/** Replaces the app shell's purple bloom with a teal one on the public pages. */
const GLOW = {
  backgroundImage:
    'radial-gradient(ellipse 65% 40% at 50% -5%, rgba(11,110,127,0.22), transparent 70%)',
}

function Check({ text }: { text: string }) {
  return (
    <li className="flex items-start gap-2.5 font-serif text-[13.5px] leading-snug text-st-text-muted">
      <CheckIcon size={13} className="mt-[3px] flex-shrink-0 text-st-teal-bright" strokeWidth={2.5} />
      {text}
    </li>
  )
}

/** Small caps mono label — the control-panel voice. */
function Eyebrow({ children, className = '' }: { children: React.ReactNode; className?: string }) {
  return (
    <p className={`font-mono text-[10px] uppercase tracking-[0.16em] ${className}`}>{children}</p>
  )
}

// ─── Mini health preview (owner side) ────────────────────────────────────────

function HealthPreview() {
  const rows = [
    { name: 'AHU-1 Supply Air', value: '55.2 °F', ok: true },
    { name: 'VAV-01 Zone Temp', value: '71.4 °F', ok: true },
    { name: 'Chiller Plant', value: '44.1 °F', ok: true },
    { name: 'Parking L2 HVAC', value: '— — —', ok: false },
  ]
  return (
    <div className="w-full overflow-hidden rounded-[5px] border border-st-line bg-st-bg">
      <div className="flex items-center gap-2 border-b border-st-line bg-st-sunken px-3.5 py-2">
        <Activity size={11} className="text-st-teal-bright" strokeWidth={2.25} />
        <Eyebrow className="text-st-text-muted">System health</Eyebrow>
        <span className="ml-auto flex items-center gap-1.5 font-mono text-[10px] text-st-amber-bright">
          <AlertTriangle size={10} strokeWidth={2.25} />1 offline
        </span>
      </div>
      <div className="divide-y divide-st-line">
        {rows.map(r => (
          <div key={r.name} className="flex items-center gap-2.5 px-3.5 py-[7px]">
            <span
              className={`h-1.5 w-1.5 flex-shrink-0 rounded-full ${r.ok ? 'bg-st-green-bright' : 'bg-st-red-bright'}`}
            />
            <p className="flex-1 truncate text-[11.5px] text-st-text">{r.name}</p>
            <p className={`font-mono text-[11px] ${r.ok ? 'text-st-text-muted' : 'text-st-red-bright'}`}>
              {r.value}
            </p>
          </div>
        ))}
      </div>
    </div>
  )
}

// ─── Mini fleet preview (integrator side) ────────────────────────────────────

function FleetPreview() {
  const sites = [
    { name: 'Corporate HQ', devices: '8/8', online: true },
    { name: 'Warehouse A', devices: '12/12', online: true },
    { name: 'Retail Branch 4', devices: '3/5', online: false },
  ]
  return (
    <div className="w-full overflow-hidden rounded-[5px] border border-st-line bg-st-bg">
      <div className="flex items-center gap-2 border-b border-st-line bg-st-sunken px-3.5 py-2">
        <Server size={11} className="text-st-teal-bright" strokeWidth={2.25} />
        <Eyebrow className="text-st-text-muted">Fleet — 3 sites</Eyebrow>
        <span className="ml-auto font-mono text-[10px] text-st-green-bright">2 online</span>
      </div>
      <div className="divide-y divide-st-line">
        {sites.map(s => (
          <div key={s.name} className="flex items-center gap-2.5 px-3.5 py-[7px]">
            <span
              className={`h-1.5 w-1.5 flex-shrink-0 rounded-full ${s.online ? 'bg-st-green-bright' : 'bg-st-amber-bright'}`}
            />
            <p className="flex-1 truncate text-[11.5px] text-st-text">{s.name}</p>
            <p className="font-mono text-[11px] text-st-text-muted">{s.devices}</p>
          </div>
        ))}
      </div>
      <div className="flex items-center gap-2 border-t border-st-line bg-st-sunken px-3.5 py-2">
        <Key size={10} className="text-st-teal-bright" strokeWidth={2.25} />
        <span className="font-mono text-[10px] text-st-text-muted">OTP ready — activate new site</span>
      </div>
    </div>
  )
}

// ─── Page ─────────────────────────────────────────────────────────────────────

export default function Landing() {
  return (
    <div className="flex min-h-screen flex-col bg-st-bg font-display text-st-text" style={GLOW}>
      {/* Nav */}
      <header className="sticky top-0 z-20 flex h-[56px] items-center justify-between border-b border-st-line bg-st-bg/80 px-6 backdrop-blur md:px-10">
        <div className="flex items-center gap-2">
          <span className="flex h-[22px] w-[22px] items-center justify-center rounded-[4px] border border-st-teal/40 bg-st-teal-wash">
            <Zap size={12} className="text-st-teal-bright" strokeWidth={2} />
          </span>
          <span className="text-[13px] font-semibold tracking-tight">Stratum</span>
        </div>
        <Link
          to="/login"
          className="text-[12.5px] font-medium text-st-text-muted transition-colors hover:text-st-teal-bright"
        >
          Sign in
        </Link>
      </header>

      <main className="flex-1">
        {/* Hero */}
        <section className="relative overflow-hidden">
          <NetworkBackdrop fade />

          <div className="relative z-10 mx-auto max-w-3xl px-6 pb-28 pt-20 text-center md:pt-24">
            <span className="mb-6 inline-flex items-center gap-2 rounded-full border border-st-amber/50 bg-st-amber-wash px-3 py-1">
              <span className="h-1.5 w-1.5 rounded-full bg-st-amber-bright" />
              <Eyebrow className="text-st-amber-bright">Early access</Eyebrow>
            </span>

            <h1 className="mb-5 text-[40px] font-bold leading-[1.08] tracking-[-0.02em] md:text-[52px]">
              Building automation,
              <br />
              <span className="text-st-teal-bright">finally supervised.</span>
            </h1>

            <p className="mx-auto max-w-xl font-serif text-[17px] leading-relaxed text-st-text-muted">
              Stratum connects integrators and building owners to the systems they manage — with
              live data, remote access, and no VPN.
            </p>
          </div>
        </section>

        {/* Two paths */}
        <section className="mx-auto max-w-5xl px-6 pb-16">
          <div className="mb-8 flex items-center gap-4">
            <span className="h-px flex-1 bg-st-line" />
            <Eyebrow className="text-st-text-faint">Choose your path</Eyebrow>
            <span className="h-px flex-1 bg-st-line" />
          </div>

          <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
            {/* Building owner */}
            <div className="flex flex-col rounded-[7px] border border-st-line bg-st-surface p-7">
              <div className="mb-5 flex items-center gap-3">
                <span className="flex h-9 w-9 items-center justify-center rounded-[5px] border border-st-green/40 bg-st-green-wash">
                  <Building2 size={16} className="text-st-green-bright" strokeWidth={1.9} />
                </span>
                <div>
                  <Eyebrow className="text-st-text-faint">For</Eyebrow>
                  <h2 className="text-[14.5px] font-semibold leading-tight">
                    Building Owners &amp; Operators
                  </h2>
                </div>
              </div>

              <p className="mb-5 font-serif text-[14px] leading-relaxed text-st-text-muted">
                Get real visibility into the systems keeping your building running. Your integrator
                connects your site — you get a live dashboard, fault alerts, and full history. No
                phone call required.
              </p>

              <div className="mb-6 flex-1">
                <HealthPreview />
              </div>

              <ul className="mb-6 space-y-2">
                <Check text="Real-time device status and point readings" />
                <Check text="Instant fault and offline alerts" />
                <Check text="Full event history and audit trail" />
                <Check text="Access from any browser, no VPN" />
              </ul>

              <Link
                to="/register?type=user"
                className="flex items-center justify-center gap-2 rounded-[4px] border border-st-teal/50 bg-st-teal-wash px-4 py-2.5 text-[13px] font-semibold text-st-teal-bright transition-colors hover:border-st-teal-bright/60 hover:bg-st-teal/25"
              >
                <Building2 size={14} strokeWidth={2} />
                Create owner account
              </Link>
            </div>

            {/* Integrator */}
            <div className="flex flex-col rounded-[7px] border border-st-teal/45 bg-st-surface p-7 shadow-[0_20px_48px_-28px_rgba(0,0,0,0.8)]">
              <div className="mb-5 flex items-center gap-3">
                <span className="flex h-9 w-9 items-center justify-center rounded-[5px] border border-st-teal/40 bg-st-teal-wash">
                  <Settings2 size={16} className="text-st-teal-bright" strokeWidth={1.9} />
                </span>
                <div>
                  <Eyebrow className="text-st-text-faint">For</Eyebrow>
                  <h2 className="text-[14.5px] font-semibold leading-tight">BAS Integrators</h2>
                </div>
              </div>

              <p className="mb-5 font-serif text-[14px] leading-relaxed text-st-text-muted">
                Stop juggling VPNs, site visits, and disconnected tools. Manage your entire client
                portfolio from a single modern console — provision new sites with a code, diagnose
                issues remotely, and give clients the visibility they've been asking for.
              </p>

              <div className="mb-6 flex-1">
                <FleetPreview />
              </div>

              <ul className="mb-6 space-y-2">
                <Check text="Fleet-wide health monitoring across all sites" />
                <Check text="Remote provisioning via one-time activation code" />
                <Check text="Live point read / write and diagnostics" />
                <Check text="Role-based client access — read-only or full" />
              </ul>

              <Link
                to="/register?type=integrator"
                className="flex items-center justify-center gap-2 rounded-[4px] bg-st-amber-bright px-4 py-2.5 text-[13px] font-semibold text-st-bg transition-colors hover:bg-[#F29A42]"
              >
                <Settings2 size={14} strokeWidth={2} />
                Create integrator account
              </Link>
            </div>
          </div>

          <p className="mt-7 text-center font-serif text-[13.5px] text-st-text-muted">
            Already have an account?{' '}
            <Link
              to="/login"
              className="font-medium text-st-teal-bright underline-offset-2 transition-colors hover:text-st-text hover:underline"
            >
              Sign in
            </Link>
          </p>
        </section>
      </main>

      {/* Footer */}
      <footer className="flex items-center justify-between border-t border-st-line px-6 py-5 md:px-10">
        <div className="flex items-center gap-2">
          <span className="flex h-[16px] w-[16px] items-center justify-center rounded-[3px] border border-st-teal/40 bg-st-teal-wash">
            <Zap size={9} className="text-st-teal-bright" strokeWidth={2.25} />
          </span>
          <span className="font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint">
            Stratum by ecoLogik
          </span>
        </div>
        <p className="font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint">
          © {new Date().getFullYear()} ecoLogik
        </p>
      </footer>
    </div>
  )
}
