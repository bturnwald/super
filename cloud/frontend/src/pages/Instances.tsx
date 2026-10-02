import { Key, Server, ShieldAlert } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import { type Instance, useInstances } from '../api/instances'
import { Skeleton } from '../components/ui/skeleton'

function onlineStatus(lastHeartbeat: string | null): 'online' | 'offline' | 'never' {
  if (!lastHeartbeat) return 'never'
  return Date.now() - new Date(lastHeartbeat).getTime() < 120_000 ? 'online' : 'offline'
}

function timeAgo(iso: string | null): string {
  if (!iso) return 'never'
  const diff = Math.floor((Date.now() - new Date(iso).getTime()) / 1000)
  if (diff < 60) return `${diff}s ago`
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  return `${Math.floor(diff / 86400)}d ago`
}

const COL = 'font-mono text-[10px] uppercase tracking-[0.14em] text-st-text-faint'
const CELL = 'text-[13px] text-st-text'

// One column wider than before, for local accounts.
const GRID = 'grid grid-cols-[1fr_150px_100px_78px_92px_136px] gap-4'

/** Local-account state for one instance, at a glance.
 *
 *  This column is the reason the fleet list exists rather than making an
 *  integrator open forty instance pages to find out where local accounts are.
 *  It distinguishes three things that look alike but are not: an instance that
 *  has never reported, one with no local accounts, and one with accounts but no
 *  break-glass — the last being the only one that is a problem. */
function LocalAccountsCell({ inst }: { inst: Instance }) {
  const summary = inst.local_accounts

  if (!summary) {
    return <p className="font-mono text-[12px] text-st-text-faint">—</p>
  }
  if (summary.count === 0) {
    return <p className="text-[12px] text-st-text-muted">None</p>
  }

  const blocked = !inst.local_accounts_enabled

  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <span
        className={`font-mono text-[12px] ${blocked ? 'text-st-text-muted' : 'text-st-text'}`}
      >
        {summary.enabled_count}
        {summary.enabled_count !== summary.count && (
          <span className="text-st-text-muted"> of {summary.count}</span>
        )}
      </span>
      {blocked && (
        <span
          className="inline-flex items-center rounded-[4px] border border-st-line bg-st-surface-2 px-1.5 py-0.5 font-mono text-[10px] uppercase tracking-[0.1em] text-st-text-muted"
          title="Local sign-in is blocked on this instance"
        >
          blocked
        </span>
      )}
      {!summary.has_break_glass && (
        <span
          title="No break-glass account — nobody can sign in to this supervisor if it loses its connection to Stratum"
          className="flex-shrink-0"
        >
          <ShieldAlert size={12} className="text-st-amber-bright" strokeWidth={1.9} />
        </span>
      )}
    </div>
  )
}

export default function Instances() {
  const { data: instances, isLoading } = useInstances()
  const navigate = useNavigate()

  return (
    <div className="p-8">
      {/* Header */}
      <div className="mb-8">
        <p className="mb-1.5 font-mono text-[10px] uppercase tracking-[0.16em] text-st-teal-bright">
          Fleet
        </p>
        <h1 className="text-[20px] font-semibold tracking-tight text-st-text">Instances</h1>
        <p className="mt-1 font-serif text-[13.5px] text-st-text-muted">
          All provisioned Stratum runtimes on your account.
        </p>
      </div>

      {/* Table */}
      <div className="overflow-hidden rounded-[6px] border border-st-line bg-st-surface">
        {/* Header row */}
        <div className={`${GRID} border-b border-st-line bg-st-sunken px-4 py-2.5`}>
          <p className={COL}>Name</p>
          <p className={COL}>Address</p>
          <p className={COL}>Status</p>
          <p className={COL}>Version</p>
          <p className={COL}>Last seen</p>
          <p className={COL}>Local accounts</p>
        </div>

        {/* Loading */}
        {isLoading &&
          [1, 2, 3].map(i => (
            <div key={i} className={`${GRID} border-b border-st-line px-4 py-3.5`}>
              <Skeleton className="h-3.5 w-32 bg-st-surface-2" />
              <Skeleton className="h-3.5 w-24 bg-st-surface-2" />
              <Skeleton className="h-3.5 w-12 bg-st-surface-2" />
              <Skeleton className="h-3.5 w-10 bg-st-surface-2" />
              <Skeleton className="h-3.5 w-14 bg-st-surface-2" />
              <Skeleton className="h-3.5 w-16 bg-st-surface-2" />
            </div>
          ))}

        {/* Empty */}
        {!isLoading && (instances?.length ?? 0) === 0 && (
          <div className="flex flex-col items-center gap-4 px-4 py-16">
            <span className="flex h-12 w-12 items-center justify-center rounded-[8px] border border-st-line bg-st-surface-2">
              <Server size={20} className="text-st-text-muted" strokeWidth={1.5} />
            </span>
            <div className="text-center">
              <p className="mb-1 text-[14px] font-semibold text-st-text">No instances yet</p>
              <p className="max-w-[280px] font-serif text-[13px] leading-relaxed text-st-text-muted">
                Generate a provisioning code, install the Stratum runtime on site, and activate it
                with the code.
              </p>
            </div>
            <Link
              to="/otp"
              className="flex items-center gap-2 rounded-[4px] bg-st-amber-bright px-4 py-2 text-[12.5px] font-semibold text-st-bg transition-colors hover:bg-[#F29A42]"
            >
              <Key size={13} strokeWidth={2} />
              Generate activation code
            </Link>
          </div>
        )}

        {/* Rows */}
        {instances?.map(inst => {
          const status = onlineStatus(inst.last_heartbeat)
          return (
            <button
              key={inst.id}
              onClick={() => navigate(`/instances/${inst.id}`)}
              className={`w-full ${GRID} border-b border-st-line px-4 py-3.5 text-left transition-colors last:border-0 hover:bg-st-surface-2`}
            >
              <p className={`${CELL} truncate font-medium`}>
                {inst.nickname ?? (
                  <span className="font-mono text-[12px] text-st-text-muted">
                    {inst.id.slice(0, 8)}
                  </span>
                )}
              </p>
              <p className="truncate font-mono text-[12px] text-st-text-muted">
                {inst.address ?? '—'}
              </p>
              <div className="flex items-center gap-2">
                <span
                  className={`h-[6px] w-[6px] flex-shrink-0 rounded-full ${
                    status === 'online' ? 'bg-st-green-bright' : 'bg-st-line-strong'
                  }`}
                />
                <span
                  className={`text-[12px] ${status === 'online' ? 'text-st-green-bright' : 'text-st-text-muted'}`}
                >
                  {status === 'never' ? 'Never' : status}
                </span>
              </div>
              <p className="font-mono text-[12px] text-st-text-muted">{inst.platform_version}</p>
              <p className="font-mono text-[12px] text-st-text-muted">
                {timeAgo(inst.last_heartbeat)}
              </p>
              <LocalAccountsCell inst={inst} />
            </button>
          )
        })}
      </div>
    </div>
  )
}
