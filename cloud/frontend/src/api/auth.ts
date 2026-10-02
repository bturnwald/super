import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { cloudApi, setSessionToken } from './client'

export interface LoginRequest {
  email: string
  password: string
  totp_code?: string
}

export type AccountType = 'integrator' | 'user'

export interface LoginResponse {
  token: string
  expires_at: number
  integrator_id: string
  account_type: AccountType
}

export interface RegisterRequest {
  email: string
  password: string
  name: string
  account_type: AccountType
}

export function useLogin(onSuccess: (res: LoginResponse) => void) {
  return useMutation({
    mutationFn: (body: LoginRequest) => cloudApi.post<LoginResponse>('/auth/login', body, { anonymous: true }),
    onSuccess: res => {
      setSessionToken(res.token)
      onSuccess(res)
    },
  })
}

export function useLogout(onLogout: () => void) {
  return useMutation({
    mutationFn: () => cloudApi.post<void>('/auth/logout', {}),
    onSettled: () => {
      setSessionToken(null)
      onLogout()
    },
  })
}

export function useRegister() {
  return useMutation({
    mutationFn: (body: RegisterRequest) =>
      cloudApi.post<{ user_id: string; message: string }>('/auth/register', body, {
        anonymous: true,
      }),
  })
}

export function useVerifyEmail(token: string | null) {
  return useQuery({
    queryKey: ['verify-email', token],
    queryFn: () => cloudApi.post<{ message: string }>('/auth/verify-email', { token }, { anonymous: true }),
    enabled: !!token,
    retry: false,
    staleTime: Infinity,
  })
}

export function useForgotPassword() {
  return useMutation({
    mutationFn: (email: string) =>
      cloudApi.post<{ message: string }>('/auth/forgot-password', { email }, { anonymous: true }),
  })
}

export function useResetPassword() {
  return useMutation({
    mutationFn: (body: { token: string; new_password: string }) =>
      cloudApi.post<{ message: string }>('/auth/reset-password', body, { anonymous: true }),
  })
}

export interface MeResponse {
  user_id: string
  email: string
  name: string | null
  account_type: AccountType
  integrator_id: string
}

export function useMe() {
  return useQuery({
    queryKey: ['me'],
    queryFn: () => cloudApi.get<MeResponse>('/auth/me'),
    staleTime: 60_000,
  })
}

export function useUpdateProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { name: string }) =>
      cloudApi.patch<{ message: string }>('/auth/me', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useChangePassword() {
  return useMutation({
    mutationFn: (body: { current_password: string; new_password: string }) =>
      cloudApi.post<{ message: string; token?: string }>('/auth/change-password', body),
    // Changing the password ends every other session. The server returns a
    // replacement token for this one, so the tab you changed it in keeps
    // working instead of bouncing you to the login page.
    onSuccess: (data) => {
      if (data.token) setSessionToken(data.token)
    },
  })
}
