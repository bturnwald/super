import { Check, Copy, Download, RefreshCw, Tag, Zap } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useGenerateOTP } from '../api/otp'
import { Alert, Button, PageHeader, Panel, monoLabel } from '../components/console'

// ─── Mock releases ────────────────────────────────────────────────────────────

const RELEASES = [
  {
    version: '0.1.3',
    date: '2026-07-20',
    latest: true,
    notes: 'BACnet hardening — improved COV renewal, BBMD stability, MaxAPDU auto-fetch.',
    assets: [
      { platform: 'Windows x64', filename: 'stratum-supervisor-0.1.3-windows-amd64.exe', size: '12.8 MB' },
    ],
  },
  {
    version: '0.1.2',
    date: '2026-06-30',
    latest: false,
    notes: 'Real-time wire sheet executor, WebSocket point push, sheet folder management.',
    assets: [
      { platform: 'Windows x64', filename: 'stratum-supervisor-0.1.2-windows-amd64.exe', size: '12.1 MB' },
    ],
  },
  {
    version: '0.1.0',
    date: '2026-05-01',
    latest: false,
    notes: 'Initial release. BACnet/IP driver, REST + WebSocket API, SQLite persistence.',
    assets: [
      { platform: 'Windows x64', filename: 'stratum-supervisor-0.1.0-windows-amd64.exe', size: '11.4 MB' },
    ],
  },
]

// ─── OTP section ──────────────────────────────────────────────────────────────

function Countdown({ expiresAt }: { expiresAt: string }) {
  const [remaining, setRemaining] = useState(() =>
    Math.max(0, Math.floor((new Date(expiresAt).getTime() - Date.now()) / 1000)),
  )

  useEffect(() => {
    const id = setInterval(() => setRemaining(prev => Math.max(0, prev - 1)), 1000)
    return () => clearInterval(id)
  }, [expiresAt])

  const mins = Math.floor(remaining / 60)
  const secs = remaining % 60
  const pct = Math.max(0, (remaining / 900) * 100)
  const isExpired = remaining === 0
  const isUrgent = remaining < 120

  return (
    <div className="space-y-2">
      <div className="h-[2px] w-full overflow-hidden rounded-full bg-st-surface-2">
        <div
          className={`h-full rounded-full transition-all duration-1000 ${
            isExpired ? 'bg-st-red' : isUrgent ? 'bg-st-amber-bright' : 'bg-st-teal-bright'
          }`}
          style={{ width: `${pct}%` }}
        />
      </div>
      <p
        className={`font-mono text-[11px] ${
          isExpired
            ? 'text-st-red-bright'
            : isUrgent
              ? 'text-st-amber-bright'
              : 'text-st-text-muted'
        }`}
      >
        {isExpired ? 'Code expired' : `Expires in ${mins}:${String(secs).padStart(2, '0')}`}
      </p>
    </div>
  )
}

function OTPSection() {
  const generate = useGenerateOTP()
  const [copied, setCopied] = useState(false)
  const code = generate.data?.code
  const expiresAt = generate.data?.expires_at

  function copy() {
    if (!code) return
    void navigator.clipboard.writeText(code).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    })
  }

  return (
    <Panel
      title="One-time code"
      icon={Zap}
      description="Generate a code and enter it in the activation wizard on the runtime machine. Codes expire in 15 minutes and can only be used once."
    >
      <div className="space-y-4">
        {code && expiresAt ? (
          <>
            <div className="flex items-center gap-3 rounded-[5px] border border-st-line bg-st-bg px-5 py-4">
              <span className="flex-1 select-all font-mono text-[28px] font-bold leading-none tracking-[0.3em] text-st-text">
                {code}
              </span>
              <button
                onClick={copy}
                title="Copy"
                className="flex-shrink-0 rounded-[4px] p-1.5 text-st-text-muted transition-colors hover:bg-st-surface-2 hover:text-st-text"
              >
                {copied ? <Check size={15} className="text-st-green-bright" /> : <Copy size={15} />}
              </button>
            </div>

            <Countdown expiresAt={expiresAt} />

            <button
              onClick={() => generate.mutate()}
              disabled={generate.isPending}
              className="flex items-center gap-1.5 text-[12px] text-st-text-muted transition-colors hover:text-st-teal-bright"
            >
              <RefreshCw size={12} className={generate.isPending ? 'animate-spin' : ''} />
              Generate new code
            </button>
          </>
        ) : (
          <Button
            variant="amber"
            size="lg"
            onClick={() => generate.mutate()}
            disabled={generate.isPending}
            className="w-full"
          >
            <Zap size={14} strokeWidth={2} />
            {generate.isPending ? 'Generating…' : 'Generate provisioning code'}
          </Button>
        )}

        {generate.isError && (
          <Alert>
            {generate.error instanceof Error ? generate.error.message : 'Failed to generate code'}
          </Alert>
        )}
      </div>
    </Panel>
  )
}

// ─── Page ─────────────────────────────────────────────────────────────────────

export default function Provisioning() {
  const latest = RELEASES[0]
  const previous = RELEASES.slice(1)

  return (
    <div className="max-w-4xl space-y-8 p-8">
      <PageHeader
        eyebrow="Deployment"
        title="Provisioning"
        subtitle="Download the runtime installer and generate activation codes for new sites."
      />

      {/* Workflow hint */}
      <div className="flex flex-wrap items-center gap-y-2 text-[12px] text-st-text-muted">
        {[
          'Download installer',
          'Install on site hardware',
          'Generate activation code',
          'Complete wizard on device',
        ].map((step, i, arr) => (
          <div key={step} className="flex items-center">
            <span className="flex items-center gap-1.5">
              <span className="inline-flex h-[18px] w-[18px] items-center justify-center rounded-full border border-st-line bg-st-surface-2 font-mono text-[10px] text-st-text">
                {i + 1}
              </span>
              {step}
            </span>
            {i < arr.length - 1 && <span className="mx-2.5 text-st-line-strong">→</span>}
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 items-start gap-5 lg:grid-cols-[1fr_320px]">
        {/* Downloads */}
        <div className="space-y-3">
          {/* Latest release */}
          <div className="overflow-hidden rounded-[6px] border border-st-teal/40 bg-st-surface">
            <div className="flex items-center justify-between gap-3 border-b border-st-teal/30 bg-st-teal-wash px-5 py-2.5">
              <p className="font-mono text-[10px] uppercase tracking-[0.14em] text-st-teal-bright">
                Latest release
              </p>
              <span className="inline-flex items-center gap-1 rounded-full border border-st-teal/45 bg-st-bg px-2 py-0.5 font-mono text-[10px] text-st-teal-bright">
                <Tag size={9} strokeWidth={2.25} />v{latest.version}
              </span>
            </div>
            <div className="px-5 py-5">
              <p className="mb-3 font-serif text-[13.5px] leading-relaxed text-st-text-muted">
                {latest.notes}
              </p>
              <p className={`${monoLabel} mb-4`}>
                Released{' '}
                {new Date(latest.date).toLocaleDateString('en-US', {
                  month: 'long',
                  day: 'numeric',
                  year: 'numeric',
                })}
              </p>
              {latest.assets.map(asset => (
                <Button key={asset.filename} variant="amber" size="lg" className="w-full">
                  <Download size={14} strokeWidth={2} />
                  <span className="flex-1 text-left">{asset.platform}</span>
                  <span className="font-mono text-[11px] font-normal opacity-70">{asset.size}</span>
                </Button>
              ))}
            </div>
          </div>

          {/* Previous versions */}
          <Panel title="Previous releases">
            <div className="-mx-5 -my-5 divide-y divide-st-line">
              {previous.map(rel => (
                <div key={rel.version} className="flex items-center gap-4 px-5 py-3.5">
                  <div className="min-w-0 flex-1">
                    <div className="mb-0.5 flex items-center gap-2">
                      <span className="font-mono text-[12.5px] font-medium text-st-text">
                        v{rel.version}
                      </span>
                      <span className="font-mono text-[11px] text-st-text-faint">
                        ·{' '}
                        {new Date(rel.date).toLocaleDateString('en-US', {
                          month: 'short',
                          day: 'numeric',
                          year: 'numeric',
                        })}
                      </span>
                    </div>
                    <p className="truncate font-serif text-[12.5px] text-st-text-muted">
                      {rel.notes}
                    </p>
                  </div>
                  {rel.assets.map(asset => (
                    <Button
                      key={asset.filename}
                      variant="ghost"
                      size="sm"
                      title={`Download ${asset.filename}`}
                      className="flex-shrink-0"
                    >
                      <Download size={12} strokeWidth={2} />
                      {asset.platform}
                    </Button>
                  ))}
                </div>
              ))}
            </div>
          </Panel>
        </div>

        {/* OTP */}
        <OTPSection />
      </div>
    </div>
  )
}
