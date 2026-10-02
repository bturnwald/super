import { useMutation } from '@tanstack/react-query'
import { cloudApi } from './client'

export interface OTPResponse {
  code: string
  expires_at: string
}

export function useGenerateOTP() {
  return useMutation({
    mutationFn: () => cloudApi.post<OTPResponse>('/integrators/me/otp', {}),
  })
}
