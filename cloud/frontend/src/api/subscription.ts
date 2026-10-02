import { useQuery } from '@tanstack/react-query'
import { cloudApi } from './client'

export interface Subscription {
  status: 'active' | 'lapsed' | 'never_subscribed'
  renewal_date: string | null
  plan_name: string
  instance_count: number
  instance_limit: number | null
}

export function useSubscription() {
  return useQuery({
    queryKey: ['subscription'],
    queryFn: () => cloudApi.get<Subscription>('/integrators/me/subscription'),
  })
}
