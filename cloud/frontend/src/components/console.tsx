/**
 * Shared primitives for the authenticated console.
 *
 * Button colour is a system, not a preference — amber is the accent and loses
 * its meaning if every button uses it:
 *
 *   teal   — ordinary affirmative actions (save, add, submit). The default.
 *   amber  — the ONE headline action on a page, where there is one.
 *   red    — destructive or access-removing actions.
 *
 * Every fill/label pair here clears 4.5:1 in both rest and hover states, which
 * is why the hover hexes are hand-picked rather than an opacity shift: alpha
 * over a dark ground darkens the fill and quietly breaks contrast.
 */

export const consoleInput =
  'w-full rounded-[4px] border border-st-line bg-st-surface-2 px-3 py-2 font-display text-[13px] text-st-text ' +
  'placeholder:text-st-text-faint transition-colors focus:border-st-teal-bright focus:outline-none focus:ring-2 ' +
  'focus:ring-st-teal-bright/25 disabled:cursor-not-allowed disabled:opacity-50'

/** Compact variant for inline rows (invite, transfer). */
export const consoleInputSm =
  'rounded-[4px] border border-st-line bg-st-surface-2 px-2.5 py-1.5 font-display text-[12px] text-st-text ' +
  'placeholder:text-st-text-faint transition-colors focus:border-st-teal-bright focus:outline-none focus:ring-2 ' +
  'focus:ring-st-teal-bright/25'

/** Mono small-caps label — the control-panel voice, shared with the public pages. */
export const monoLabel = 'font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint'

const VARIANTS = {
  teal: 'bg-st-teal text-white hover:bg-[#0E7C8E] focus:ring-st-teal-bright/45',
  amber: 'bg-st-amber-bright text-st-bg hover:bg-[#F29A42] focus:ring-st-amber-bright/50',
  danger: 'bg-st-red text-white hover:bg-[#A93A28] focus:ring-st-red-bright/45',
  ghost:
    'border border-st-line text-st-text-muted hover:border-st-line-strong hover:bg-st-surface-2 hover:text-st-text focus:ring-st-teal-bright/35',
} as const

const SIZES = {
  sm: 'px-3 py-1.5 text-[12px]',
  md: 'px-4 py-2 text-[12.5px]',
  lg: 'px-4 py-2.5 text-[13px]',
} as const

export function Button({
  variant = 'teal',
  size = 'md',
  className = '',
  children,
  ...props
}: {
  variant?: keyof typeof VARIANTS
  size?: keyof typeof SIZES
} & React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      {...props}
      className={`inline-flex items-center justify-center gap-1.5 rounded-[4px] font-semibold transition-colors focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-offset-st-bg disabled:cursor-not-allowed disabled:opacity-45 ${VARIANTS[variant]} ${SIZES[size]} ${className}`}
    >
      {children}
    </button>
  )
}

/** Page title block. `eyebrow` carries the section name in mono small-caps. */
export function PageHeader({
  eyebrow,
  title,
  subtitle,
}: {
  eyebrow: string
  title: string
  subtitle?: React.ReactNode
}) {
  return (
    <div>
      <p className="mb-1.5 font-mono text-[10px] uppercase tracking-[0.16em] text-st-teal-bright">
        {eyebrow}
      </p>
      <h1 className="text-[20px] font-semibold tracking-tight text-st-text">{title}</h1>
      {subtitle && (
        <p className="mt-1 font-serif text-[13.5px] leading-relaxed text-st-text-muted">
          {subtitle}
        </p>
      )}
    </div>
  )
}

/** Bordered panel with a recessed header strip. */
export function Panel({
  title,
  icon: Icon,
  meta,
  description,
  children,
  tone = 'default',
}: {
  title: string
  icon?: React.ElementType
  /** Right-aligned header detail, e.g. "reported 4m ago". */
  meta?: React.ReactNode
  description?: React.ReactNode
  children: React.ReactNode
  tone?: 'default' | 'danger'
}) {
  const border = tone === 'danger' ? 'border-st-red/40' : 'border-st-line'
  return (
    <div className={`overflow-hidden rounded-[6px] border ${border} bg-st-surface`}>
      <div
        className={`flex items-center gap-2 border-b ${border} bg-st-sunken px-5 py-2.5`}
      >
        {Icon && (
          <Icon
            size={12}
            className={tone === 'danger' ? 'text-st-red-bright' : 'text-st-teal-bright'}
            strokeWidth={2.25}
          />
        )}
        <p
          className={`font-mono text-[10px] uppercase tracking-[0.14em] ${
            tone === 'danger' ? 'text-st-red-bright' : 'text-st-text-muted'
          }`}
        >
          {title}
        </p>
        {meta && <div className="ml-auto">{meta}</div>}
      </div>
      <div className="p-5">
        {description && (
          <p className="mb-4 font-serif text-[13px] leading-relaxed text-st-text-muted">
            {description}
          </p>
        )}
        {children}
      </div>
    </div>
  )
}

/** Label/control pair used by the settings forms. */
export function FieldRow({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[180px_1fr] items-start gap-6">
      <span className={`${monoLabel} pt-[10px]`}>{label}</span>
      <div>{children}</div>
    </div>
  )
}

const ALERT_TONES = {
  error: 'border-st-red/45 bg-st-red-wash text-st-red-bright',
  warn: 'border-st-amber/50 bg-st-amber-wash text-st-amber-bright',
  success: 'border-st-green/40 bg-st-green-wash text-st-green-bright',
  info: 'border-st-teal/40 bg-st-teal-wash text-st-teal-bright',
} as const

export function Alert({
  tone = 'error',
  icon: Icon,
  children,
}: {
  tone?: keyof typeof ALERT_TONES
  icon?: React.ElementType
  children: React.ReactNode
}) {
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={`flex items-start gap-2 rounded-[5px] border px-3 py-2.5 ${ALERT_TONES[tone]}`}
    >
      {Icon && <Icon size={13} className="mt-[2px] flex-shrink-0" strokeWidth={2} />}
      <p className="font-serif text-[12.5px] leading-relaxed">{children}</p>
    </div>
  )
}

/** Small bordered chip — roles, flags, states. */
export function Pill({
  tone = 'neutral',
  title,
  children,
}: {
  tone?: 'neutral' | 'amber' | 'teal' | 'green'
  title?: string
  children: React.ReactNode
}) {
  const tones = {
    neutral: 'border-st-line bg-st-surface-2 text-st-text-muted',
    amber: 'border-st-amber/50 bg-st-amber-wash text-st-amber-bright',
    teal: 'border-st-teal/45 bg-st-teal-wash text-st-teal-bright',
    green: 'border-st-green/45 bg-st-green-wash text-st-green-bright',
  }
  return (
    <span
      title={title}
      className={`inline-flex items-center rounded-[4px] border px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.1em] ${tones[tone]}`}
    >
      {children}
    </span>
  )
}

/** Online/offline dot + label, shared by the fleet list and the detail header. */
export function StatusPip({ status }: { status: 'online' | 'offline' | 'never' }) {
  const online = status === 'online'
  return (
    <span className="flex items-center gap-2">
      <span
        className={`h-[6px] w-[6px] flex-shrink-0 rounded-full ${online ? 'bg-st-green-bright' : 'bg-st-line-strong'}`}
      />
      <span className={`text-[12px] ${online ? 'text-st-green-bright' : 'text-st-text-muted'}`}>
        {status === 'never' ? 'Never connected' : status}
      </span>
    </span>
  )
}
