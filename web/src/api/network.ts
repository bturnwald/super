import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'

// ---- Types ----

export interface Network {
  id: string
  path: string
  name: string
  desc?: string
  protocol: string
  props: Record<string, unknown>
  device_count: number
}

export interface DeviceSummary {
  id: string
  path: string
  name: string
  desc?: string
  network_path: string
  host?: string
  props: Record<string, unknown>
  point_count: number
}

export interface PointSummary {
  id: string
  path: string
  name: string
  desc?: string
  device_path: string
  value_type: string
  direction: string
  units?: string
  scan_rate_ms: number
  props?: Record<string, unknown>
  enabled: boolean
  value: unknown
  status: number
  detail?: string
  timestamp: string
}

export interface DeviceDetail extends DeviceSummary {
  points: PointSummary[]
}

export interface DiscoveredDevice {
  device_instance: number
  vendor_id: number
  max_apdu: number
  host: string
  port: number
  bacnet_network?: number  // non-zero: device is on a routed sub-network (MS/TP, Ethernet, etc.)
  bacnet_mac?: string      // device MAC address on that network as a hex string (e.g. "03")
}

export interface DiscoveredObject {
  type: number
  instance: number
  name?: string
  value?: unknown
}

export interface PrioritySlot {
  priority: number   // 1 (highest) to 16 (lowest)
  active: boolean
  value?: unknown
}

export interface PriorityArrayResult {
  slots: PrioritySlot[]
  relinquish_default?: unknown
}

export interface AddNetworkPayload {
  name: string
  desc?: string
  protocol: string
  props: Record<string, unknown>
}

export interface AddDevicePayload {
  name: string
  desc?: string
  network_path: string
  props: Record<string, unknown>
}

export interface AddPointPayload {
  name: string
  desc?: string
  value_type: string
  direction: string
  units?: string
  scan_rate_ms: number
  props: Record<string, unknown>
  // Only ever set by useUpdatePoint — create payloads never include this;
  // new points always start enabled (see makeAddPoint on the backend).
  enabled?: boolean
}

// ---- BACnet helpers ----

const OBJ_TYPES: Record<number, string> = {
  0: 'AI', 1: 'AO', 2: 'AV',
  3: 'BI', 4: 'BO', 5: 'BV',
  8: 'Device', 13: 'MSI', 14: 'MSO', 19: 'MSV',
}
export function objectTypeName(t: number): string {
  return OBJ_TYPES[t] ?? `Type${t}`
}

// Infer value_type and direction from BACnet object type.
export function inferPointMeta(objType: number): { value_type: string; direction: string } {
  switch (objType) {
    case 0: return { value_type: 'float', direction: 'in' }  // AI
    case 1: return { value_type: 'float', direction: 'out' } // AO
    case 2: return { value_type: 'float', direction: 'inout' } // AV
    case 3: return { value_type: 'bool', direction: 'in' }   // BI
    case 4: return { value_type: 'bool', direction: 'out' }  // BO
    case 5: return { value_type: 'bool', direction: 'inout' } // BV
    case 13: return { value_type: 'enum', direction: 'in' }  // MSI
    case 14: return { value_type: 'enum', direction: 'out' } // MSO
    case 19: return { value_type: 'enum', direction: 'inout' } // MSV
    default: return { value_type: 'float', direction: 'inout' }
  }
}

// ---- Project hooks ----

export interface Project {
  name: string
  network_count: number
  device_count: number
  point_count: number
}

// ---- License ----

export interface LicenseStatus {
  licensed: boolean
  instance_id?: string
  integrator_id?: string
  provisioned_at?: string
  reason?: string
}

export function useLicense() {
  return useQuery({
    queryKey: ['license'],
    queryFn: () => api.get<LicenseStatus>('/license'),
    staleTime: 10_000,
  })
}

export function useActivate() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { otp_code: string; nickname?: string; address?: string }) =>
      api.post<{ licensed: boolean; instance_id: string; integrator_id: string }>('/activate', body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['license'] }),
  })
}

// ---- Project ----

export function useProject() {
  return useQuery({
    queryKey: ['project'],
    queryFn: () => api.get<Project>('/project'),
    refetchInterval: 30_000,
  })
}

export function useUpdateProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => api.put<Project>('/project', { name }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['project'] }),
  })
}

export function useResetProject() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<Project>('/project/reset', {}),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['project'] })
      qc.invalidateQueries({ queryKey: ['networks'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['points'] })
      qc.invalidateQueries({ queryKey: ['sheets'] })
    },
  })
}

// ---- Settings hooks ----

export interface AutoRestartSetting {
  enabled: boolean
}

export function useAutoRestart() {
  return useQuery({
    queryKey: ['settings', 'auto-restart'],
    queryFn: () => api.get<AutoRestartSetting>('/settings/auto-restart'),
  })
}

export function useSetAutoRestart() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (enabled: boolean) => api.put<AutoRestartSetting>('/settings/auto-restart', { enabled }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['settings', 'auto-restart'] }),
  })
}

// ---- Diagnostics hooks ----

export interface DiagLogEntry {
  seq: number
  time: string
  line: string
}

export interface DiagStatus {
  uptime_seconds: number
  start_time: string
  recovered_panics: number
  goroutines: number
}

export function useDiagLogs(limit = 500) {
  return useQuery({
    queryKey: ['diagnostics', 'logs', limit],
    queryFn: () => api.get<DiagLogEntry[]>(`/diagnostics/logs?limit=${limit}`),
    refetchInterval: 3000,
  })
}

export function useDiagStatus() {
  return useQuery({
    queryKey: ['diagnostics', 'status'],
    queryFn: () => api.get<DiagStatus>('/diagnostics/status'),
    refetchInterval: 5000,
  })
}

// ---- Network hooks ----

export function useNetworks() {
  return useQuery({
    queryKey: ['networks'],
    queryFn: () => api.get<Network[]>('/networks'),
    refetchInterval: 10_000,
  })
}

export function useNetwork(path: string) {
  return useQuery({
    queryKey: ['network', path],
    queryFn: () => api.get<Network>(`/networks${path}`),
    enabled: !!path,
  })
}

export function useAddNetwork() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: AddNetworkPayload) => api.post<Network>('/networks', payload),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['networks'] }),
  })
}

export interface UpdateNetworkPayload {
  name: string
  desc?: string
  props: Record<string, unknown>
}

export function useUpdateNetwork() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ path, ...body }: UpdateNetworkPayload & { path: string }) =>
      api.put<Network>(`/networks${path}`, body),
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['networks'] })
      qc.invalidateQueries({ queryKey: ['network', vars.path] })
    },
  })
}

export function useRemoveNetwork() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (path: string) => api.delete<void>(`/networks${path}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['networks'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
    },
  })
}

// ---- Device hooks ----

export function useDevices() {
  return useQuery({
    queryKey: ['devices'],
    queryFn: () => api.get<DeviceSummary[]>('/devices'),
    refetchInterval: 5000,
  })
}

export function useDevice(path: string, pollMs = 2000) {
  return useQuery({
    queryKey: ['device', path],
    queryFn: () => api.get<DeviceDetail>(`/devices${path}`),
    refetchInterval: pollMs,
    enabled: !!path,
  })
}

export function useDiscover(networkPath: string, enabled: boolean) {
  return useQuery({
    queryKey: ['discover', networkPath],
    queryFn: () =>
      api.get<DiscoveredDevice[]>(`/discover?network=${encodeURIComponent(networkPath)}`),
    enabled: enabled && !!networkPath,
    staleTime: 0,
    gcTime: 0,
  })
}

export function useBrowseObjects(devicePath: string, enabled: boolean) {
  return useQuery({
    queryKey: ['objects', devicePath],
    queryFn: () =>
      api.get<DiscoveredObject[]>(`/devices/objects?path=${encodeURIComponent(devicePath)}`),
    enabled: enabled && !!devicePath,
    staleTime: 0,
    gcTime: 0,
  })
}

export function useAddDevice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: AddDevicePayload) => api.post<DeviceSummary>('/devices', payload),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['networks'] })
    },
  })
}

export function useRemoveDevice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (path: string) => api.delete<void>(`/devices${path}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['networks'] })
    },
  })
}

// ---- Point hooks ----

export function useWritePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ path, value }: { path: string; value: unknown }) =>
      api.put<void>(`/points${path}`, { value }),
    onSuccess: (_, vars) => {
      // invalidate the device that owns this point
      qc.invalidateQueries({ queryKey: ['device'] })
      void vars
    },
  })
}

export function useAddPoint(devicePath: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: AddPointPayload) =>
      api.post<PointSummary>(
        `/devices/points?path=${encodeURIComponent(devicePath)}`,
        payload,
      ),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['device', devicePath] })
      qc.invalidateQueries({ queryKey: ['devices'] })
    },
  })
}

export function useUpdatePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ path, ...payload }: AddPointPayload & { path: string }) =>
      api.patch<PointSummary>(`/points${path}`, payload),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['device'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['points'] })
    },
  })
}

export function usePollPointNow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (pointPath: string) =>
      api.post<PointSummary>(`/points/poll?path=${encodeURIComponent(pointPath)}`, {}),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['device'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['points'] })
    },
  })
}

export function useRemovePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (pointPath: string) => api.delete<void>(`/points${pointPath}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['device'] })
    },
  })
}

// ---- Priority array hooks ----

export function usePriorityArray(pointPath: string, enabled: boolean) {
  return useQuery({
    queryKey: ['priority', pointPath],
    queryFn: () => api.get<PriorityArrayResult>(`/points/priority?path=${encodeURIComponent(pointPath)}`),
    enabled: enabled && !!pointPath,
    staleTime: 0,
    gcTime: 0,
  })
}

export function useOverridePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ path, value, priority }: { path: string; value: unknown; priority: number }) =>
      api.post<void>(`/points/override?path=${encodeURIComponent(path)}`, { value, priority }),
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['priority', vars.path] })
      qc.invalidateQueries({ queryKey: ['device'] })
    },
  })
}

export function useReleasePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ path, priority }: { path: string; priority: number }) =>
      api.delete<void>(`/points/override?path=${encodeURIComponent(path)}&priority=${priority}`),
    onSuccess: (_, vars) => {
      qc.invalidateQueries({ queryKey: ['priority', vars.path] })
      qc.invalidateQueries({ queryKey: ['device'] })
    },
  })
}

// ---- All-points hook (for wire sheet point picker) ----

export function usePoints() {
  return useQuery({
    queryKey: ['points'],
    queryFn: () => api.get<PointSummary[]>('/points'),
    refetchInterval: 10_000,
  })
}
