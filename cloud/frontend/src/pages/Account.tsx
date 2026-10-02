import { CheckCircle2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useChangePassword, useMe, useUpdateProfile } from '../api/auth'
import { useSubscription } from '../api/subscription'
import { Alert, Button, FieldRow, PageHeader, Panel, consoleInput } from '../components/console'
import { Skeleton } from '../components/ui/skeleton'

// ─── Profile section ──────────────────────────────────────────────────────────

function ProfileSection() {
  const { data: me, isLoading } = useMe()
  const updateProfile = useUpdateProfile()
  const [name, setName] = useState('')
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    if (me?.name) setName(me.name)
  }, [me?.name])

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    updateProfile.mutate(
      { name },
      {
        onSuccess: () => {
          setSaved(true)
          setTimeout(() => setSaved(false), 3000)
        },
      },
    )
  }

  return (
    <Panel title="Profile">
      <div className="space-y-4">
        <FieldRow label="Full name">
          {isLoading ? (
            <Skeleton className="h-9 w-full bg-st-surface-2" />
          ) : (
            <form onSubmit={handleSave} className="flex gap-2">
              <input
                type="text"
                value={name}
                onChange={e => setName(e.target.value)}
                placeholder="Your name"
                required
                className={consoleInput}
              />
              <Button
                type="submit"
                disabled={updateProfile.isPending || name === me?.name}
                className="flex-shrink-0"
              >
                {updateProfile.isPending ? 'Saving…' : 'Save'}
              </Button>
            </form>
          )}
          {saved && (
            <p className="mt-1.5 flex items-center gap-1.5 text-[11px] text-st-green-bright">
              <CheckCircle2 size={12} /> Saved
            </p>
          )}
          {updateProfile.isError && (
            <p className="mt-1.5 text-[11px] text-st-red-bright">
              {updateProfile.error instanceof Error ? updateProfile.error.message : 'Failed to save'}
            </p>
          )}
        </FieldRow>

        <FieldRow label="Email address">
          {isLoading ? (
            <Skeleton className="h-9 w-full bg-st-surface-2" />
          ) : (
            <input type="email" value={me?.email ?? ''} disabled className={consoleInput} />
          )}
          <p className="mt-1.5 text-[11px] text-st-text-faint">
            Email changes aren't supported yet.
          </p>
        </FieldRow>
      </div>
    </Panel>
  )
}

// ─── Password section ─────────────────────────────────────────────────────────

function PasswordSection() {
  const changePassword = useChangePassword()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [saved, setSaved] = useState(false)

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    changePassword.mutate(
      { current_password: current, new_password: next },
      {
        onSuccess: () => {
          setCurrent('')
          setNext('')
          setSaved(true)
          setTimeout(() => setSaved(false), 3000)
        },
      },
    )
  }

  return (
    <Panel title="Security">
      <form onSubmit={handleSubmit} className="space-y-4">
        <FieldRow label="Current password">
          <input
            type="password"
            value={current}
            onChange={e => setCurrent(e.target.value)}
            placeholder="••••••••"
            required
            autoComplete="current-password"
            className={consoleInput}
          />
        </FieldRow>

        <FieldRow label="New password">
          <input
            type="password"
            value={next}
            onChange={e => setNext(e.target.value)}
            placeholder="Min. 8 characters"
            required
            minLength={8}
            autoComplete="new-password"
            className={consoleInput}
          />
        </FieldRow>

        {changePassword.isError && (
          <Alert>
            {changePassword.error instanceof Error
              ? changePassword.error.message
              : 'Failed to update password'}
          </Alert>
        )}

        {saved && (
          <p className="flex items-center gap-1.5 text-[12px] text-st-green-bright">
            <CheckCircle2 size={13} /> Password updated
          </p>
        )}

        <div className="flex justify-end pt-1">
          <Button type="submit" disabled={changePassword.isPending || !current || !next}>
            {changePassword.isPending ? 'Updating…' : 'Update password'}
          </Button>
        </div>
      </form>
    </Panel>
  )
}

// ─── Subscription section ─────────────────────────────────────────────────────

function SubscriptionSection() {
  const { data: sub, isLoading } = useSubscription()

  const statusColor =
    sub?.status === 'active'
      ? 'text-st-green-bright'
      : sub?.status === 'lapsed'
        ? 'text-st-red-bright'
        : 'text-st-text-muted'

  const statusLabel =
    sub?.status === 'active' ? 'Active' : sub?.status === 'lapsed' ? 'Lapsed' : 'No subscription'

  return (
    <Panel title="Subscription">
      <div className="space-y-4">
        <FieldRow label="Plan">
          {isLoading ? (
            <Skeleton className="mt-2 h-4 w-28 bg-st-surface-2" />
          ) : (
            <p className="pt-[9px] text-[13px] text-st-text">{sub?.plan_name ?? '—'}</p>
          )}
        </FieldRow>

        <FieldRow label="Status">
          {isLoading ? (
            <Skeleton className="mt-2 h-4 w-16 bg-st-surface-2" />
          ) : (
            <p className={`pt-[9px] text-[13px] font-medium ${statusColor}`}>{statusLabel}</p>
          )}
        </FieldRow>

        <FieldRow label="Renewal date">
          {isLoading ? (
            <Skeleton className="mt-2 h-4 w-24 bg-st-surface-2" />
          ) : (
            <p className="pt-[9px] font-mono text-[12.5px] text-st-text">
              {sub?.renewal_date
                ? new Date(sub.renewal_date).toLocaleDateString('en-US', {
                    month: 'long',
                    day: 'numeric',
                    year: 'numeric',
                  })
                : '—'}
            </p>
          )}
        </FieldRow>

        <FieldRow label="Instances">
          {isLoading ? (
            <Skeleton className="mt-2 h-4 w-16 bg-st-surface-2" />
          ) : (
            <p className="pt-[9px] text-[13px] text-st-text">
              <span className="font-mono text-[12.5px]">
                {sub?.instance_count ?? 0}
                {sub?.instance_limit != null ? ` / ${sub.instance_limit}` : ''}
              </span>{' '}
              provisioned
            </p>
          )}
        </FieldRow>
      </div>
    </Panel>
  )
}

// ─── Page ─────────────────────────────────────────────────────────────────────

export default function Account() {
  return (
    <div className="max-w-2xl space-y-6 p-8">
      <PageHeader
        eyebrow="Settings"
        title="Account"
        subtitle="Manage your profile and subscription."
      />

      <ProfileSection />
      <PasswordSection />
      <SubscriptionSection />
    </div>
  )
}
