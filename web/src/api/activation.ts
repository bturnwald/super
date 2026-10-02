import { useMutation, useQuery } from '@tanstack/react-query'

const ACTIVATE_BASE = '/activate'

async function activateRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(ACTIVATE_BASE + path, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers as Record<string, string>) },
    ...init,
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: 'Unknown error' }))
    throw new Error((body as { error?: string }).error ?? `HTTP ${res.status}`)
  }
  return res.json() as Promise<T>
}

export interface ActivateInstanceResponse {
  instance_id: string
}

export interface ActivateStatusResponse {
  step: 'idle' | 'logging_in' | 'provisioning' | 'complete' | 'error'
  detail: string
}

export interface ActivateOkResponse {
  ok: boolean
  account_type?: string
  error?: string
}

export function useActivateInstance() {
  return useQuery({
    queryKey: ['activate', 'instance'],
    queryFn: () => activateRequest<ActivateInstanceResponse>('/instance'),
  })
}

export function useActivateStatus() {
  return useQuery({
    queryKey: ['activate', 'status'],
    queryFn: () => activateRequest<ActivateStatusResponse>('/status'),
    refetchInterval: 500,
  })
}

export function useActivateLogin() {
  return useMutation({
    mutationFn: (body: { email: string; password: string }) =>
      activateRequest<ActivateOkResponse>('/login', {
        method: 'POST',
        body: JSON.stringify(body),
      }),
  })
}

export function useActivateOTP() {
  return useMutation({
    mutationFn: (body: { code: string }) =>
      activateRequest<ActivateOkResponse>('/otp', {
        method: 'POST',
        body: JSON.stringify(body),
      }),
  })
}

export interface ActivateLocalOwnerResponse {
  ok: boolean
  email: string
}

/**
 * Record the break-glass owner account for this supervisor.
 *
 * Nothing is written to disk here — the runtime holds the account in memory and
 * creates it the moment provisioning succeeds. That ordering is what keeps the
 * supervisor from ever exposing an unauthenticated endpoint that mints an owner.
 */
export function useActivateLocalOwner() {
  return useMutation({
    mutationFn: (body: { email: string; name: string; password: string }) =>
      activateRequest<ActivateLocalOwnerResponse>('/local-owner', {
        method: 'POST',
        body: JSON.stringify(body),
      }),
  })
}
