import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

const TOKEN_KEY = 'stratum:session'

export function getStoredToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setStoredToken(token: string | null): void {
  if (token === null) {
    localStorage.removeItem(TOKEN_KEY)
  } else {
    localStorage.setItem(TOKEN_KEY, token)
  }
}

/** Which authority issued the current session. Reported by the server from the
 *  key that verified the token, never inferred from the token's own claims. */
export type SessionSource = 'cloud' | 'local'

export interface SessionUser {
  user_id: string
  email: string
  integrator_id: string
  instance_id: string
  role: 'owner' | 'technician' | 'viewer'
  source: SessionSource
}

interface LoginRequest {
  email: string
  password: string
}

interface LoginResponse {
  token: string
  source: SessionSource
}

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (creds: LoginRequest) =>
      api.post<LoginResponse>('/auth/login', creds),
    onSuccess: (data) => {
      setStoredToken(data.token)
      qc.invalidateQueries({ queryKey: ['me'] })
    },
  })
}

export function useMe() {
  return useQuery<SessionUser>({
    queryKey: ['me'],
    queryFn: () => api.get<SessionUser>('/auth/me'),
    retry: false,
    staleTime: 5 * 60 * 1000,
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<void>('/auth/logout', {}),
    onSettled: () => {
      setStoredToken(null)
      qc.clear()
    },
  })
}

/** Change your own password. Local sessions only — a cloud account's password
 *  lives in the cloud and is changed in the console.
 *
 *  The server bumps the account's token version, which ends this session too,
 *  so the token is discarded here and the app falls back to the login form. */
export function useChangeOwnPassword() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { current_password: string; new_password: string }) =>
      api.post<{ ok: boolean; session_ended: boolean }>('/auth/password', body),
    onSuccess: () => {
      setStoredToken(null)
      qc.clear()
    },
  })
}
