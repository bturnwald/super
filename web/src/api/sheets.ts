import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

export interface SheetSummary {
  id: string
  name: string
  // Omitted by the API when empty (root) — matches the desc?/folder_id?
  // omitempty convention used elsewhere in this app; treat undefined as root.
  folder_id?: string
}

export interface SheetFolder {
  id: string
  name: string
  parent_id?: string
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
  folder_id?: string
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
    mutationFn: (payload: { id: string; name: string; folder_id?: string }) =>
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

export function useMoveSheet() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, folder_id }: { id: string; folder_id: string }) =>
      api.put<SheetSummary>(`/sheets/${id}/folder`, { folder_id }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sheets'] }),
  })
}

// ---- Sheet folders ----

export function useSheetFolders() {
  return useQuery({
    queryKey: ['sheet-folders'],
    queryFn: () => api.get<SheetFolder[]>('/sheets/folders'),
  })
}

export function useAddSheetFolder() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: { name: string; parent_id?: string }) =>
      api.post<SheetFolder>('/sheets/folders', payload),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sheet-folders'] }),
  })
}

// Handles both rename and move (reparent) — same endpoint, same shape.
export function useUpdateSheetFolder() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, name, parent_id }: { id: string; name: string; parent_id?: string }) =>
      api.put<SheetFolder>(`/sheets/folders/${id}`, { name, parent_id }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sheet-folders'] }),
  })
}

export function useDeleteSheetFolder() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/sheets/folders/${id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sheet-folders'] })
      qc.invalidateQueries({ queryKey: ['sheets'] })
    },
  })
}
