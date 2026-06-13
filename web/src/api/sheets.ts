import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

export interface SheetSummary {
  id: string
  name: string
}

export interface SheetNode {
  id: string
  type: string
  config?: Record<string, unknown>
  x?: number
  y?: number
}

export interface SheetLink {
  from_node: string
  from_slot: string
  to_node: string
  to_slot: string
}

export interface SheetDetail {
  id: string
  name: string
  nodes: SheetNode[]
  links: SheetLink[]
  slot_values?: Record<string, Record<string, unknown>>
}

export function useSheets() {
  return useQuery({
    queryKey: ['sheets'],
    queryFn: () => api.get<SheetSummary[]>('/sheets'),
  })
}

export function useSheet(id: string, pollMs: number | false = 2000) {
  return useQuery({
    queryKey: ['sheet', id],
    queryFn: () => api.get<SheetDetail>(`/sheets/${id}`),
    refetchInterval: pollMs,
    enabled: !!id,
  })
}

export interface SheetSavePayload {
  id: string
  name: string
  nodes: { id: string; type: string; config?: Record<string, unknown> | null; x?: number; y?: number }[]
  links: { from_node: string; from_slot: string; to_node: string; to_slot: string }[]
}

export function useAddSheet() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: { id: string; name: string }) =>
      api.post<SheetSummary>('/sheets', { ...payload, nodes: [], links: [] }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sheets'] }),
  })
}

export function useDeleteSheet() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/sheets/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sheets'] }),
  })
}

export function useUpdateSheet() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: SheetSavePayload) =>
      api.put<SheetSummary>(`/sheets/${payload.id}`, payload),
    onSuccess: (_data, { id }) => {
      qc.invalidateQueries({ queryKey: ['sheet', id] })
      qc.invalidateQueries({ queryKey: ['sheets'] })
    },
  })
}
