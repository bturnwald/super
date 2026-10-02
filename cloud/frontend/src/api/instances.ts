import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { cloudApi } from './client'

export type Role = 'owner' | 'technician' | 'viewer'

export interface Instance {
  id: string
  integrator_id: string
  nickname: string | null
  address: string | null
  platform_version: string | null
  status: 'active' | 'transferred' | 'revoked'
  provisioned_at: number
  last_heartbeat: string | null
  role?: Role
  /** Whether accounts stored on the supervisor itself may sign in there.
   *  Set here; enforced by the runtime on its next access sync. */
  local_accounts_enabled: boolean
  /** Summary of what the supervisor last reported. Null means it has never
   *  reported — which is not the same as reporting zero accounts. */
  local_accounts: LocalAccountSummary | null
}

export interface LocalAccountSummary {
  count: number
  enabled_count: number
  has_break_glass: boolean
  reported_at: string
}

/** One account held on a supervisor, as it last reported itself.
 *
 *  This is a read-only mirror. The accounts live on the supervisor and are
 *  administered there — deliberately, since the case they exist for is the one
 *  where this console is unreachable. What the console offers instead is
 *  visibility across the fleet and the switch that turns them off. */
export interface LocalAccount {
  id: string
  email: string
  name?: string
  role: Role
  disabled: boolean
  break_glass: boolean
  created_at: number
  last_login_at?: number
}

export interface LocalAccountsResponse {
  accounts: LocalAccount[]
  reported_at: string | null
  local_accounts_enabled: boolean
}

export interface AuthEvent {
  event_id: number
  ts: number
  kind: string
  source: 'local' | 'cloud'
  user_id?: string
  email?: string
  remote_addr?: string
  detail?: string
}

export interface Member {
  user_id: string
  role: Role
  invited_by: string
  invited_at: number
  accepted: boolean
}

export function useInstances() {
  return useQuery({
    queryKey: ['instances'],
    queryFn: () =>
      cloudApi.get<{ instances: Instance[] }>('/integrators/me/instances').then(r => r.instances),
    refetchInterval: 30_000,
  })
}

export function useInstance(id: string) {
  return useQuery({
    queryKey: ['instances', id],
    queryFn: () => cloudApi.get<Instance>(`/instances/${id}`),
  })
}

export function useInstanceMembers(id: string) {
  return useQuery({
    queryKey: ['instances', id, 'members'],
    queryFn: () =>
      cloudApi.get<{ members: Member[] }>(`/instances/${id}/members`).then(r => r.members),
  })
}

export function useInviteMember(instanceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { email: string; role: Role }) =>
      cloudApi.post<{ message: string }>(`/instances/${instanceId}/members`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['instances', instanceId, 'members'] }),
  })
}

export function useUpdateMemberRole(instanceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: Role }) =>
      cloudApi.patch<{ message: string }>(`/instances/${instanceId}/members/${userId}`, { role }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['instances', instanceId, 'members'] }),
  })
}

export function useRemoveMember(instanceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (userId: string) =>
      cloudApi.delete<{ message: string }>(`/instances/${instanceId}/members/${userId}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['instances', instanceId, 'members'] }),
  })
}

export function useTransferOwnership(instanceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (toUserId: string) =>
      cloudApi.post<{ message: string }>(`/instances/${instanceId}/transfer`, { to_user_id: toUserId }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['instances', instanceId] })
      qc.invalidateQueries({ queryKey: ['instances', instanceId, 'members'] })
    },
  })
}

// ─── Local accounts ───────────────────────────────────────────────────────────

export function useInstanceLocalAccounts(id: string) {
  return useQuery({
    queryKey: ['instances', id, 'local-accounts'],
    queryFn: () => cloudApi.get<LocalAccountsResponse>(`/instances/${id}/local-accounts`),
    // The roster only changes when the supervisor heartbeats, so polling any
    // faster than that would just be noise.
    refetchInterval: 60_000,
  })
}

export function useInstanceAuthEvents(id: string, limit = 50) {
  return useQuery({
    queryKey: ['instances', id, 'auth-events', limit],
    queryFn: () =>
      cloudApi
        .get<{ events: AuthEvent[] }>(`/instances/${id}/auth-events?limit=${limit}`)
        .then(r => r.events),
    refetchInterval: 60_000,
  })
}

export function useSetLocalAccountsPolicy(instanceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (enabled: boolean) =>
      cloudApi.put<{ local_accounts_enabled: boolean; note: string }>(
        `/instances/${instanceId}/local-accounts-policy`,
        { enabled },
      ),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['instances', instanceId] })
      qc.invalidateQueries({ queryKey: ['instances', instanceId, 'local-accounts'] })
      qc.invalidateQueries({ queryKey: ['instances'] })
    },
  })
}
