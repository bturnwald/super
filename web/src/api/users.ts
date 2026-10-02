import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

export type Role = 'owner' | 'technician' | 'viewer'

export interface LocalUser {
  id: string
  email: string
  name: string
  role: Role
  disabled: boolean
  /** The account created during activation. It is the only way into this
   *  supervisor while the cloud is unreachable, so it cannot be deleted,
   *  disabled, or demoted. */
  break_glass: boolean
  created_at: string
  last_login_at?: string
}

export interface LocalUsersResponse {
  users: LocalUser[]
  /** Set from the cloud console. When false, every local account except the
   *  break-glass one is refused at sign-in. */
  local_accounts_enabled: boolean
  has_break_glass: boolean
}

export interface AuthEvent {
  id: number
  timestamp: string
  kind: string
  source: 'local' | 'cloud'
  user_id?: string
  email?: string
  remote_addr?: string
  detail?: string
}

export function useLocalUsers() {
  return useQuery({
    queryKey: ['users'],
    queryFn: () => api.get<LocalUsersResponse>('/users'),
  })
}

export function useAuthEvents(limit = 100) {
  return useQuery({
    queryKey: ['auth-events', limit],
    queryFn: () => api.get<{ events: AuthEvent[] }>(`/users/events?limit=${limit}`),
  })
}

interface CreateUserRequest {
  email: string
  name: string
  role: Role
  password: string
  break_glass?: boolean
}

export function useCreateLocalUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateUserRequest) => api.post<LocalUser>('/users', body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['auth-events'] })
      // A first break-glass account changes whether offline sign-in is possible.
      qc.invalidateQueries({ queryKey: ['health'] })
    },
  })
}

interface UpdateUserRequest {
  id: string
  name?: string
  role?: Role
  disabled?: boolean
}

export function useUpdateLocalUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...body }: UpdateUserRequest) => api.patch<LocalUser>(`/users/${id}`, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['auth-events'] })
    },
  })
}

export function useResetLocalUserPassword() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, password }: { id: string; password: string }) =>
      api.post<{ ok: boolean }>(`/users/${id}/password`, { password }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['auth-events'] }),
  })
}

export function useDeleteLocalUser() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<{ ok: boolean }>(`/users/${id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['users'] })
      qc.invalidateQueries({ queryKey: ['auth-events'] })
      qc.invalidateQueries({ queryKey: ['health'] })
    },
  })
}

/** Minimum accepted by the backend (internal/localuser.MinPasswordLength).
 *  Longer than the cloud's, because a supervisor has no MFA and no lockout
 *  beyond its own throttle. */
export const MIN_PASSWORD_LENGTH = 12
