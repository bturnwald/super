import {
  ArrowLeft, HardDrive, History, Minus, Plus, RefreshCw, ShieldAlert, Users,
} from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  type AuthEvent,
  type LocalAccount,
  type Role,
  useInstance,
  useInstanceAuthEvents,
  useInstanceLocalAccounts,
  useInstanceMembers,
  useInviteMember,
  useRemoveMember,
  useSetLocalAccountsPolicy,
  useTransferOwnership,
  useUpdateMemberRole,
} from '../api/instances'
import {
  Alert, Button, Panel, Pill, StatusPip, consoleInputSm, monoLabel,
} from '../components/console'
import { Skeleton } from '../components/ui/skeleton'

// ─── Helpers ──────────────────────────────────────────────────────────────────

function timeAgo(ts: number | string | null): string {
  if (!ts) return 'never'
  const diff = Math.floor((Date.now() - new Date(ts).getTime()) / 1000)
  if (diff < 60) return `${diff}s ago`
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  return `${Math.floor(diff / 86400)}d ago`
}

function onlineStatus(lastHeartbeat: string | null): 'online' | 'offline' | 'never' {
  if (!lastHeartbeat) return 'never'
  return Date.now() - new Date(lastHeartbeat).getTime() < 120_000 ? 'online' : 'offline'
}

const ROLE_TONE: Record<Role, 'amber' | 'teal' | 'neutral'> = {
  owner: 'amber',
  technician: 'teal',
  viewer: 'neutral',
}

function RoleBadge({ role }: { role: Role }) {
  return <Pill tone={ROLE_TONE[role]}>{role}</Pill>
}

// ─── Overview card ────────────────────────────────────────────────────────────

function OverviewCard({ id }: { id: string }) {
  const { data: inst, isLoading } = useInstance(id)

  const status = onlineStatus(inst?.last_heartbeat ?? null)

  return (
    <div className="rounded-[6px] border border-st-line bg-st-surface p-5">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          {isLoading ? (
            <Skeleton className="mb-1 h-5 w-40 bg-st-surface-2" />
          ) : (
            <h2 className="truncate text-[17px] font-semibold tracking-tight text-st-text">
              {inst?.nickname ?? (
                <span className="font-mono text-[13px] text-st-text-muted">{inst?.id}</span>
              )}
            </h2>
          )}
          {isLoading ? (
            <Skeleton className="mt-1 h-3.5 w-28 bg-st-surface-2" />
          ) : (
            <p className="mt-0.5 font-mono text-[12px] text-st-text-muted">{inst?.address ?? '—'}</p>
          )}
        </div>
        {inst && <StatusPip status={status} />}
      </div>

      {inst && (
        <div className="mt-4 grid grid-cols-3 gap-4 border-t border-st-line pt-4">
          <div>
            <p className={`${monoLabel} mb-1.5`}>Version</p>
            <p className="font-mono text-[12.5px] text-st-text">{inst.platform_version ?? '—'}</p>
          </div>
          <div>
            <p className={`${monoLabel} mb-1.5`}>Last seen</p>
            <p className="font-mono text-[12.5px] text-st-text">{timeAgo(inst.last_heartbeat)}</p>
          </div>
          <div>
            <p className={`${monoLabel} mb-1.5`}>Your role</p>
            {inst.role && <RoleBadge role={inst.role} />}
          </div>
        </div>
      )}
    </div>
  )
}

// ─── Members section ──────────────────────────────────────────────────────────

function InviteRow({ instanceId }: { instanceId: string }) {
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('technician')
  const invite = useInviteMember(instanceId)

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    invite.mutate(
      { email, role },
      {
        onSuccess: () => {
          setEmail('')
          setRole('technician')
        },
      },
    )
  }

  return (
    <form onSubmit={handleSubmit} className="mt-4 border-t border-st-line pt-4">
      <div className="flex items-center gap-2">
        <input
          type="email"
          required
          placeholder="colleague@company.com"
          value={email}
          onChange={e => setEmail(e.target.value)}
          className={`${consoleInputSm} flex-1`}
        />
        <select
          value={role}
          onChange={e => setRole(e.target.value as Role)}
          className={`${consoleInputSm} pr-6`}
        >
          <option value="technician">Technician</option>
          <option value="viewer">Viewer</option>
        </select>
        <Button type="submit" size="sm" disabled={invite.isPending}>
          <Plus size={12} strokeWidth={2.25} />
          {invite.isPending ? 'Adding…' : 'Add'}
        </Button>
      </div>
      {invite.isError && (
        <p className="mt-2 text-[11px] text-st-red-bright">
          {invite.error instanceof Error ? invite.error.message : 'Failed'}
        </p>
      )}
    </form>
  )
}

function MembersSection({ instanceId, myRole }: { instanceId: string; myRole: Role | undefined }) {
  const { data: members, isLoading } = useInstanceMembers(instanceId)
  const removeMember = useRemoveMember(instanceId)
  const updateRole = useUpdateMemberRole(instanceId)
  const isOwner = myRole === 'owner'

  return (
    <Panel title="Members" icon={Users}>
      {isLoading && (
        <div className="space-y-3">
          {[1, 2].map(i => (
            <Skeleton key={i} className="h-8 w-full bg-st-surface-2" />
          ))}
        </div>
      )}

      {!isLoading && members && (
        <div className="space-y-2">
          {members.map(m => (
            <div key={m.user_id} className="flex items-center gap-3">
              <div className="min-w-0 flex-1">
                <p className="truncate font-mono text-[12px] text-st-text-muted">{m.user_id}</p>
              </div>
              <RoleBadge role={m.role} />
              {isOwner && m.role !== 'owner' && (
                <>
                  <select
                    value={m.role}
                    onChange={e =>
                      updateRole.mutate({ userId: m.user_id, role: e.target.value as Role })
                    }
                    className="rounded-[4px] border border-st-line bg-st-surface-2 px-1.5 py-0.5 font-display text-[11px] text-st-text transition-colors focus:border-st-teal-bright focus:outline-none"
                  >
                    <option value="technician">Technician</option>
                    <option value="viewer">Viewer</option>
                  </select>
                  <button
                    onClick={() => removeMember.mutate(m.user_id)}
                    disabled={removeMember.isPending}
                    className="rounded-[4px] p-1 text-st-text-muted transition-colors hover:bg-st-red-wash hover:text-st-red-bright disabled:opacity-50"
                    title="Remove member"
                  >
                    <Minus size={12} strokeWidth={2.25} />
                  </button>
                </>
              )}
            </div>
          ))}
        </div>
      )}

      {isOwner && <InviteRow instanceId={instanceId} />}
    </Panel>
  )
}

// ─── Local accounts section ───────────────────────────────────────────────────

function unixAgo(ts: number | undefined): string {
  if (!ts) return 'never'
  return timeAgo(ts * 1000)
}

function LocalAccountRow({ account }: { account: LocalAccount }) {
  return (
    <div className="flex items-center gap-3">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <p
            className={`truncate text-[12.5px] ${
              account.disabled ? 'text-st-text-faint line-through' : 'text-st-text'
            }`}
          >
            {account.email}
          </p>
          {account.break_glass && (
            <Pill
              tone="amber"
              title="Created at activation. Cannot be removed or disabled, and is exempt from the setting below."
            >
              break-glass
            </Pill>
          )}
          {account.disabled && <Pill>disabled</Pill>}
        </div>
        <p className="mt-0.5 font-mono text-[11px] text-st-text-faint">
          {account.name ? `${account.name} · ` : ''}last sign-in {unixAgo(account.last_login_at)}
        </p>
      </div>
      <RoleBadge role={account.role} />
    </div>
  )
}

/** The local-accounts policy: its state shown to everyone, its switch offered
 *  only to owners.
 *
 *  Splitting those matters. A technician troubleshooting "the operator can't
 *  sign in on site" needs to see that local sign-in is switched off; hiding the
 *  state along with the control would leave them debugging the supervisor for a
 *  setting made here. */
function PolicyRow({
  instanceId, enabled, canEdit,
}: { instanceId: string; enabled: boolean; canEdit: boolean }) {
  const [confirm, setConfirm] = useState(false)
  const setPolicy = useSetLocalAccountsPolicy(instanceId)

  function handleClick() {
    // Turning them off can strand the people who use them, so it asks twice.
    // Turning them back on cannot hurt anyone, so it does not.
    if (enabled && !confirm) {
      setConfirm(true)
      return
    }
    setPolicy.mutate(!enabled, { onSuccess: () => setConfirm(false) })
  }

  return (
    <div className="mt-4 border-t border-st-line pt-4">
      <div className="flex items-start justify-between gap-4">
        <div className="flex-1">
          <p className={`text-[12.5px] ${enabled ? 'text-st-text' : 'text-st-amber-bright'}`}>
            Local sign-in {enabled ? 'allowed' : 'blocked'} on this instance
          </p>
          <p className="mt-1 font-serif text-[12.5px] leading-relaxed text-st-text-muted">
            {enabled
              ? 'Anyone with a local account here can sign in to the supervisor without a Stratum account.'
              : 'Local accounts are refused at sign-in. The break-glass account still works — a setting fetched over the network must never be what locks an operator out of a building.'}
            {!canEdit && ' Only an owner of this instance can change it.'}
          </p>
        </div>
        {canEdit && (
          <Button
            variant={enabled ? 'danger' : 'teal'}
            size="sm"
            onClick={handleClick}
            disabled={setPolicy.isPending}
            className="flex-shrink-0"
          >
            {setPolicy.isPending
              ? 'Saving…'
              : enabled
                ? confirm
                  ? 'Confirm — block local sign-in'
                  : 'Block local sign-in'
                : 'Allow local sign-in'}
          </Button>
        )}
      </div>
      {confirm && enabled && (
        <p className="mt-2.5 font-serif text-[12px] leading-relaxed text-st-amber-bright">
          Operators who only have a local account will lose access to this supervisor, including
          during a network outage. Takes effect within 5 minutes.
        </p>
      )}
      {setPolicy.isError && (
        <p className="mt-2 text-[11px] text-st-red-bright">
          {setPolicy.error instanceof Error
            ? setPolicy.error.message
            : 'Could not change the setting'}
        </p>
      )}
    </div>
  )
}

function LocalAccountsSection({ instanceId, myRole }: { instanceId: string; myRole: Role | undefined }) {
  const { data, isLoading } = useInstanceLocalAccounts(instanceId)
  const isOwner = myRole === 'owner'

  const accounts = data?.accounts ?? []
  const hasBreakGlass = accounts.some(a => a.break_glass)

  return (
    <Panel
      title="Local accounts"
      icon={HardDrive}
      meta={
        data?.reported_at && (
          <span className="font-mono text-[10px] text-st-text-faint" title={data.reported_at}>
            reported {timeAgo(data.reported_at)}
          </span>
        )
      }
      description="Accounts stored on the supervisor and authenticated there. This is a read-only mirror of what it last reported — they are created and removed on the supervisor itself."
    >
      {isLoading && (
        <div className="space-y-3">
          {[1, 2].map(i => (
            <Skeleton key={i} className="h-8 w-full bg-st-surface-2" />
          ))}
        </div>
      )}

      {!isLoading && !data?.reported_at && (
        <p className="text-[12.5px] text-st-text-muted">
          This supervisor has not reported yet. Local accounts appear here after its next heartbeat.
        </p>
      )}

      {!isLoading && accounts.length > 0 && (
        <div className="space-y-2.5">
          {accounts.map(a => (
            <LocalAccountRow key={a.id} account={a} />
          ))}
        </div>
      )}

      {/* Either way this means the same thing — no way into this supervisor
          while it cannot reach Stratum — so it is one warning with two
          wordings rather than a neutral empty state plus a warning that
          restates it. This screen is the only place that condition is visible
          across the whole fleet. */}
      {!isLoading && data?.reported_at && !hasBreakGlass && (
        <div className={accounts.length > 0 ? 'mt-3' : ''}>
          <Alert tone="warn" icon={ShieldAlert}>
            {accounts.length === 0
              ? 'No local accounts. Everyone signs in here with a Stratum account, which means nobody can sign in at all while this supervisor cannot reach Stratum.'
              : 'No break-glass account. If this supervisor loses its connection to Stratum, nobody can sign in to it.'}{' '}
            Create one from the supervisor's Local Accounts page.
          </Alert>
        </div>
      )}

      {data && (
        <PolicyRow instanceId={instanceId} enabled={data.local_accounts_enabled} canEdit={isOwner} />
      )}
    </Panel>
  )
}

// ─── Sign-in activity section ─────────────────────────────────────────────────

const EVENT_LABELS: Record<string, string> = {
  local_login: 'Signed in',
  break_glass_login: 'Break-glass sign-in',
  local_login_failed: 'Failed sign-in',
  cloud_login: 'Signed in (Stratum account)',
  local_user_created: 'Account created',
  local_user_updated: 'Account changed',
  local_user_deleted: 'Account deleted',
  local_password_changed: 'Password changed',
}

function eventTone(kind: string): string {
  if (kind === 'break_glass_login') return 'text-st-amber-bright'
  if (kind === 'local_login_failed') return 'text-st-red-bright'
  return 'text-st-text'
}

function AuthEventRow({ event }: { event: AuthEvent }) {
  return (
    <div className="flex items-baseline gap-3">
      <span className="w-16 flex-shrink-0 font-mono text-[11px] text-st-text-faint">
        {unixAgo(event.ts)}
      </span>
      <span className={`flex-shrink-0 text-[12px] ${eventTone(event.kind)}`}>
        {EVENT_LABELS[event.kind] ?? event.kind}
      </span>
      <span className="truncate font-mono text-[11px] text-st-text-muted">
        {event.email}
        {event.remote_addr ? ` · ${event.remote_addr}` : ''}
        {event.detail ? ` · ${event.detail}` : ''}
      </span>
    </div>
  )
}

function AuthEventsSection({ instanceId }: { instanceId: string }) {
  const { data: events, isLoading } = useInstanceAuthEvents(instanceId)

  return (
    <Panel
      title="Sign-in activity"
      icon={History}
      description="Reported by the supervisor on each heartbeat. A supervisor that has been offline delivers its backlog when it reconnects, so recent gaps are not necessarily quiet periods."
    >
      {isLoading && (
        <div className="space-y-3">
          {[1, 2, 3].map(i => (
            <Skeleton key={i} className="h-4 w-full bg-st-surface-2" />
          ))}
        </div>
      )}

      {!isLoading && (events?.length ?? 0) === 0 && (
        <p className="text-[12.5px] text-st-text-muted">Nothing reported yet.</p>
      )}

      {!isLoading && events && events.length > 0 && (
        <div className="space-y-2">
          {events.map(e => (
            <AuthEventRow key={e.event_id} event={e} />
          ))}
        </div>
      )}
    </Panel>
  )
}

// ─── Transfer ownership section ───────────────────────────────────────────────

function DangerZone({ instanceId }: { instanceId: string }) {
  const [toUserId, setToUserId] = useState('')
  const [confirm, setConfirm] = useState(false)
  const transfer = useTransferOwnership(instanceId)

  function handleTransfer(e: React.FormEvent) {
    e.preventDefault()
    if (!confirm) {
      setConfirm(true)
      return
    }
    transfer.mutate(toUserId, {
      onSuccess: () => {
        setToUserId('')
        setConfirm(false)
      },
    })
  }

  return (
    <Panel
      title="Danger zone"
      tone="danger"
      description="Transfer ownership to another member. They must already have access to this instance. You will be downgraded to technician."
    >
      <form onSubmit={handleTransfer} className="flex items-center gap-2">
        <input
          type="text"
          required
          placeholder="Target user ID"
          value={toUserId}
          onChange={e => {
            setToUserId(e.target.value)
            setConfirm(false)
          }}
          className={`${consoleInputSm} flex-1`}
        />
        <Button variant="danger" size="sm" type="submit" disabled={transfer.isPending || !toUserId}>
          <RefreshCw size={12} strokeWidth={2.25} />
          {confirm ? 'Confirm transfer' : 'Transfer ownership'}
        </Button>
      </form>
      {transfer.isError && (
        <p className="mt-2 text-[11px] text-st-red-bright">
          {transfer.error instanceof Error ? transfer.error.message : 'Transfer failed'}
        </p>
      )}
      {transfer.isSuccess && (
        <p className="mt-2 text-[11px] text-st-green-bright">Ownership transferred successfully.</p>
      )}
    </Panel>
  )
}

// ─── Page ─────────────────────────────────────────────────────────────────────

export default function InstanceDetail() {
  const { id } = useParams<{ id: string }>()
  const { data: inst } = useInstance(id!)

  if (!id) return null

  const myRole = inst?.role

  return (
    <div className="max-w-[760px] p-8">
      {/* Back */}
      <Link
        to="/instances"
        className="mb-6 inline-flex items-center gap-1.5 text-[12px] text-st-text-muted transition-colors hover:text-st-teal-bright"
      >
        <ArrowLeft size={13} strokeWidth={2} />
        All instances
      </Link>

      <div className="space-y-4">
        <OverviewCard id={id} />
        <MembersSection instanceId={id} myRole={myRole} />
        <LocalAccountsSection instanceId={id} myRole={myRole} />
        <AuthEventsSection instanceId={id} />
        {myRole === 'owner' && <DangerZone instanceId={id} />}
      </div>
    </div>
  )
}
