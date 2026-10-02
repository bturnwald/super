import { useQuery } from '@tanstack/react-query'
import { api } from './client'

export interface CloudStatus {
  reachable: boolean
  last_success?: string
  last_attempt?: string
  last_error?: string
  consecutive_failures?: number
}

export interface HealthResponse {
  status: string
  mode: 'licensed' | 'provisioning'
  /** Version of the running binary, injected at build time. This is the only
   *  version to show anywhere — the one in the license reflects whenever the
   *  instance was provisioned, not what is running now. */
  version: string
  /** Whether this supervisor can currently reach the Stratum cloud. Cloud
   *  sign-in is unavailable while this is false. */
  cloud: CloudStatus
  /** Whether any local account could sign in right now. False means a WAN
   *  outage locks everyone out, which the login page warns about. */
  local_login_available: boolean
}

export interface LicenseInfo {
  instance_id: string
  integrator_id: string
  provisioned_at: string
  platform_version: string
}

export function useHealth() {
  return useQuery({
    queryKey: ['health'],
    queryFn: () => api.get<HealthResponse>('/health'),
    refetchInterval: 5_000,
    retry: false,
  })
}

export function useLicense() {
  return useQuery({
    queryKey: ['license'],
    queryFn: () => api.get<LicenseInfo>('/license'),
  })
}
