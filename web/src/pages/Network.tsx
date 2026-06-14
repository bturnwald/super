import React, { useState, useMemo, useEffect, useRef } from 'react'
import {
  Activity, Plus, Trash2, Search, Loader2, AlertCircle,
  ChevronRight, ChevronDown, Server, RefreshCw, X, Check, Network as NetworkIcon, Pencil,
} from 'lucide-react'
import {
  useNetworks, useAddNetwork, useUpdateNetwork, useRemoveNetwork,
  useDevices, useDevice, useDiscover, useBrowseObjects,
  useAddDevice, useRemoveDevice, useAddPoint, useRemovePoint, useWritePoint,
  usePriorityArray, useOverridePoint, useReleasePoint, usePoints,
  objectTypeName, inferPointMeta,
  type Network, type DeviceSummary, type DiscoveredDevice, type DiscoveredObject,
  type AddDevicePayload, type AddPointPayload,
} from '../api/network'

// ---- Utilities ----

function statusDot(status: number) {
  const ok = status === 0
  return (
    <span
      className={`inline-block w-2 h-2 rounded-full flex-shrink-0 ${ok ? 'bg-emerald-400' : 'bg-red-400'}`}
      title={ok ? 'OK' : `Status ${status}`}
    />
  )
}

function fmtVal(v: unknown): string {
  if (v === null || v === undefined) return '—'
  if (typeof v === 'number') return Number.isInteger(v) ? String(v) : v.toFixed(3)
  if (typeof v === 'boolean') return v ? 'true' : 'false'
  return String(v)
}

function protocolBadge(protocol: string) {
  const labels: Record<string, string> = {
    'bacnet-ip': 'BACnet/IP',
    'bacnet-sc': 'BACnet/SC',
    'modbus-tcp': 'Modbus TCP',
    'virtual': 'Virtual',
  }
  return labels[protocol] ?? protocol
}

// ---- Add Network Modal ----

interface AddNetworkModalProps {
  onClose: () => void
}

const PROTOCOLS = [
  { id: 'bacnet-ip', label: 'BACnet/IP', available: true },
  { id: 'virtual',   label: 'Virtual',   available: true },
  { id: 'bacnet-sc', label: 'BACnet/SC', available: false },
  { id: 'modbus-tcp',label: 'Modbus TCP',available: false },
]

function AddNetworkModal({ onClose }: AddNetworkModalProps) {
  const [protocol, setProtocol] = useState('bacnet-ip')
  const [name, setName] = useState('')
  const [port, setPort] = useState('47808')
  const [bbmd, setBbmd] = useState('')
  const { mutate, isPending, error } = useAddNetwork()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const props: Record<string, unknown> = {}
    if (protocol === 'bacnet-ip') {
      props.port = parseInt(port, 10)
      if (bbmd.trim()) props.bbmd = bbmd.trim()
    }
    mutate(
      { name: name.trim(), protocol, props },
      { onSuccess: onClose },
    )
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[440px] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Add Network</p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700"><X size={16} /></button>
        </div>

        <div className="px-5 py-4 space-y-3">
          <div>
            <span className="text-xs text-gray-500 block mb-1.5">Protocol</span>
            <div className="flex flex-wrap gap-2">
              {PROTOCOLS.map(p => (
                <button
                  key={p.id}
                  type="button"
                  disabled={!p.available}
                  onClick={() => setProtocol(p.id)}
                  className={`text-xs px-3 py-1.5 rounded-md border transition-colors ${
                    protocol === p.id
                      ? 'bg-blue-600 text-white border-blue-600'
                      : p.available
                        ? 'text-gray-600 border-gray-200 hover:border-gray-400'
                        : 'text-gray-300 border-gray-100 cursor-not-allowed'
                  }`}
                  title={!p.available ? 'Coming soon' : undefined}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          <label className="block">
            <span className="text-xs text-gray-500">Name</span>
            <input
              autoFocus
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={name} onChange={e => setName(e.target.value)} required
              placeholder={protocol === 'virtual' ? 'Virtual Points' : 'Main Floor BACnet'}
            />
          </label>

          {protocol === 'bacnet-ip' && (
            <div className="grid grid-cols-2 gap-3">
              <label className="block">
                <span className="text-xs text-gray-500">UDP Port</span>
                <input
                  type="number"
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                  value={port} onChange={e => setPort(e.target.value)} required
                />
              </label>
              <label className="block">
                <span className="text-xs text-gray-500">BBMD <span className="text-gray-300">(optional)</span></span>
                <input
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                  value={bbmd} onChange={e => setBbmd(e.target.value)} placeholder="192.168.1.1"
                />
              </label>
            </div>
          )}

          {protocol === 'virtual' && (
            <div className="rounded-md bg-purple-50 border border-purple-100 px-3 py-2 text-xs text-purple-700">
              Virtual points are memory-backed — no device communication required. Use them as setpoints, intermediate values, or wire sheet inputs/outputs.
            </div>
          )}

          {error && (
            <p className="text-xs text-red-500 flex items-center gap-1"><AlertCircle size={12} /> {error.message}</p>
          )}
        </div>

        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">Cancel</button>
          <button type="submit" disabled={isPending} className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors">
            {isPending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
            Add Network
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Discover Modal ----

interface DiscoverModalProps {
  networkPath: string
  onClose: () => void
  onAddDevice: (d: DiscoveredDevice) => void
}

function DiscoverModal({ networkPath, onClose, onAddDevice }: DiscoverModalProps) {
  const [tab, setTab] = useState<'scan' | 'manual'>('scan')
  const [run, setRun] = useState(false)
  const { data, isLoading, error, refetch } = useDiscover(networkPath, run)

  // Manual entry state
  const [manualHost, setManualHost] = useState('127.0.0.1')
  const [manualPort, setManualPort] = useState('47808')
  const [manualInstance, setManualInstance] = useState('1234')
  const [showRouting, setShowRouting] = useState(false)
  const [manualNetwork, setManualNetwork] = useState('')
  const [manualMac, setManualMac] = useState('')

  function submitManual(e: React.FormEvent) {
    e.preventDefault()
    const d: DiscoveredDevice = {
      host: manualHost.trim(),
      port: parseInt(manualPort, 10) || 47808,
      device_instance: parseInt(manualInstance, 10) || 0,
      vendor_id: 0,
      max_apdu: 0,
    }
    if (showRouting && manualNetwork.trim()) {
      d.bacnet_network = parseInt(manualNetwork, 10) || 0
      d.bacnet_mac = manualMac.trim()
    }
    onAddDevice(d)
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[520px] max-h-[70vh] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <div>
            <p className="font-semibold text-gray-900 text-sm">Add BACnet Device</p>
            <p className="text-xs text-gray-400 font-mono mt-0.5">{networkPath}</p>
          </div>
          <button onClick={onClose} className="text-gray-400 hover:text-gray-700 transition-colors">
            <X size={16} />
          </button>
        </div>

        {/* Tabs */}
        <div className="flex border-b border-gray-100">
          {(['scan', 'manual'] as const).map(t => (
            <button
              key={t}
              onClick={() => setTab(t)}
              className={`px-5 py-2.5 text-xs font-medium transition-colors border-b-2 -mb-px ${
                tab === t
                  ? 'border-blue-500 text-blue-600'
                  : 'border-transparent text-gray-500 hover:text-gray-700'
              }`}
            >
              {t === 'scan' ? 'Discover' : 'Manual Entry'}
            </button>
          ))}
        </div>

        {tab === 'scan' && (
          <>
            <div className="px-5 py-3 border-b border-gray-100 flex items-center gap-3">
              <button
                onClick={() => { setRun(true); refetch() }}
                disabled={isLoading}
                className="flex items-center gap-2 text-sm bg-blue-600 text-white px-3 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
              >
                {isLoading ? <Loader2 size={13} className="animate-spin" /> : <Search size={13} />}
                {isLoading ? 'Scanning…' : 'Scan Now'}
              </button>
              {data && (
                <span className="text-xs text-gray-400">{data.length} device{data.length !== 1 ? 's' : ''} found</span>
              )}
            </div>

            <div className="flex-1 overflow-y-auto">
              {error && (
                <div className="flex items-center gap-2 text-red-500 text-xs px-5 py-4">
                  <AlertCircle size={13} /> {error.message}
                </div>
              )}
              {!run && !data && (
                <div className="flex flex-col items-center justify-center py-12 text-gray-400">
                  <Search size={28} className="mb-3 opacity-40" />
                  <p className="text-sm">Click Scan Now to discover devices</p>
                  <p className="text-xs mt-1 text-gray-300">Device must be on port 47808 to respond to broadcast</p>
                </div>
              )}
              {data && data.length === 0 && (
                <div className="flex flex-col items-center justify-center py-12 text-gray-400">
                  <p className="text-sm">No devices found</p>
                  <p className="text-xs mt-1">Check reachability, or use the Manual Entry tab</p>
                </div>
              )}
              {data && data.length > 0 && (
                <table className="w-full text-xs">
                  <thead className="bg-gray-50 border-b border-gray-100">
                    <tr>
                      <th className="text-left px-5 py-2 text-gray-500 font-medium">Instance</th>
                      <th className="text-left px-3 py-2 text-gray-500 font-medium">Host</th>
                      <th className="text-left px-3 py-2 text-gray-500 font-medium">Port</th>
                      <th className="text-left px-3 py-2 text-gray-500 font-medium">Vendor</th>
                      <th className="w-16" />
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-50">
                    {data.map(d => (
                      <tr key={`${d.host}:${d.device_instance}`} className="hover:bg-blue-50 group">
                        <td className="px-5 py-2.5 font-mono text-gray-800">{d.device_instance}</td>
                        <td className="px-3 py-2.5 font-mono text-gray-600">{d.host}</td>
                        <td className="px-3 py-2.5 font-mono text-gray-600">{d.port}</td>
                        <td className="px-3 py-2.5 text-gray-500">{d.vendor_id}</td>
                        <td className="px-3 py-2.5 text-right">
                          <button
                            onClick={() => onAddDevice(d)}
                            className="opacity-0 group-hover:opacity-100 text-blue-600 hover:text-blue-800 font-medium transition-opacity flex items-center gap-1 ml-auto"
                          >
                            <Plus size={12} /> Add
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </>
        )}

        {tab === 'manual' && (
          <form onSubmit={submitManual} className="flex flex-col flex-1">
            <div className="px-5 py-4 space-y-3 flex-1">
              <p className="text-xs text-gray-400">
                Enter the device address directly. Use this when the device is on a different port or doesn't respond to broadcast discovery.
              </p>
              <div className="grid grid-cols-2 gap-3">
                <label className="block col-span-2">
                  <span className="text-xs text-gray-500">Host / IP Address <span className="text-gray-300">(router address for routed devices)</span></span>
                  <input
                    autoFocus
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={manualHost}
                    onChange={e => setManualHost(e.target.value)}
                    placeholder="127.0.0.1"
                    required
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">UDP Port</span>
                  <input
                    type="number"
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={manualPort}
                    onChange={e => setManualPort(e.target.value)}
                    required
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Device Instance</span>
                  <input
                    type="number"
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={manualInstance}
                    onChange={e => setManualInstance(e.target.value)}
                    required
                  />
                </label>
              </div>
              <button
                type="button"
                onClick={() => setShowRouting(r => !r)}
                className="text-xs text-blue-500 hover:text-blue-700 transition-colors"
              >
                {showRouting ? '▾ Hide routing options' : '▸ Routed device (MS/TP, Ethernet, etc.)'}
              </button>
              {showRouting && (
                <div className="grid grid-cols-2 gap-3 border border-blue-100 rounded-lg p-3 bg-blue-50">
                  <p className="col-span-2 text-xs text-blue-600">
                    For devices behind a BACnet router. Enter the router&apos;s IP above, then specify the destination network and device MAC on that sub-network.
                  </p>
                  <label className="block">
                    <span className="text-xs text-gray-500">Network Number (DNET)</span>
                    <input
                      type="number"
                      className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300 bg-white"
                      value={manualNetwork}
                      onChange={e => setManualNetwork(e.target.value)}
                      placeholder="5"
                    />
                  </label>
                  <label className="block">
                    <span className="text-xs text-gray-500">Device MAC (hex)</span>
                    <input
                      className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300 bg-white"
                      value={manualMac}
                      onChange={e => setManualMac(e.target.value)}
                      placeholder="03"
                    />
                  </label>
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
              <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
                Cancel
              </button>
              <button
                type="submit"
                className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 transition-colors"
              >
                <Plus size={13} /> Add Device
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}

// ---- Add Virtual Device Modal ----

interface AddVirtualDeviceModalProps {
  networkPath: string
  onClose: () => void
}

function AddVirtualDeviceModal({ networkPath, onClose }: AddVirtualDeviceModalProps) {
  const [name, setName] = useState('Virtual Points')
  const { mutate, isPending, error } = useAddDevice()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const payload: AddDevicePayload = {
      name: name.trim(),
      network_path: networkPath,
      props: {},
    }
    mutate(payload, { onSuccess: onClose })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[400px] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Add Virtual Device</p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700"><X size={16} /></button>
        </div>
        <div className="px-5 py-4 space-y-3">
          <p className="text-xs text-gray-400">A virtual device is a container for virtual points. You can create multiple to organise points by function.</p>
          <label className="block">
            <span className="text-xs text-gray-500">Name</span>
            <input
              autoFocus
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={name} onChange={e => setName(e.target.value)} required placeholder="Setpoints"
            />
          </label>
          {error && <p className="text-xs text-red-500 flex items-center gap-1"><AlertCircle size={12} /> {error.message}</p>}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">Cancel</button>
          <button type="submit" disabled={isPending} className="flex items-center gap-1.5 text-sm bg-purple-600 text-white px-4 py-1.5 rounded-md hover:bg-purple-700 disabled:opacity-50 transition-colors">
            {isPending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
            Add Device
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Add Device Form Modal ----

interface AddDeviceFormProps {
  discovered: DiscoveredDevice
  networkPath: string
  onClose: () => void
}

function AddDeviceForm({ discovered, networkPath, onClose }: AddDeviceFormProps) {
  const [name, setName] = useState(`Device ${discovered.device_instance}`)
  const { mutate, isPending, error } = useAddDevice()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const props: Record<string, unknown> = {
      host: discovered.host,
      port: discovered.port,
      device_instance: discovered.device_instance,
    }
    if (discovered.max_apdu > 0) props.max_apdu = discovered.max_apdu
    if (discovered.bacnet_network) props.bacnet_network = discovered.bacnet_network
    if (discovered.bacnet_mac) props.bacnet_mac = discovered.bacnet_mac
    const payload: AddDevicePayload = {
      name: name.trim(),
      network_path: networkPath,
      props,
    }
    mutate(payload, { onSuccess: onClose })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <form
        onSubmit={submit}
        className="bg-white rounded-xl shadow-2xl w-[440px] flex flex-col"
      >
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Add BACnet Device</p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>

        <div className="px-5 py-4 space-y-3">
          <div className="grid grid-cols-2 gap-3 text-xs bg-gray-50 rounded-lg p-3">
            <div><span className="text-gray-400">Host</span><p className="font-mono text-gray-700">{discovered.host}</p></div>
            <div><span className="text-gray-400">Port</span><p className="font-mono text-gray-700">{discovered.port}</p></div>
            <div><span className="text-gray-400">Instance</span><p className="font-mono text-gray-700">{discovered.device_instance}</p></div>
            <div><span className="text-gray-400">Vendor</span><p className="font-mono text-gray-700">{discovered.vendor_id}</p></div>
          </div>

          <label className="block">
            <span className="text-xs text-gray-500">Display Name</span>
            <input
              autoFocus
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={name}
              onChange={e => setName(e.target.value)}
              required
              placeholder="AHU-1 Controller"
            />
          </label>

          {error && (
            <p className="text-xs text-red-500 flex items-center gap-1">
              <AlertCircle size={12} /> {error.message}
            </p>
          )}
        </div>

        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
            Cancel
          </button>
          <button
            type="submit"
            disabled={isPending}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {isPending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
            Add Device
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Add Point Modal ----

interface AddPointModalProps {
  devicePath: string
  isVirtual?: boolean
  onClose: () => void
}

function AddPointModal({ devicePath, isVirtual = false, onClose }: AddPointModalProps) {
  const [selected, setSelected] = useState<DiscoveredObject | null>(null)
  const [name, setName] = useState('')
  const [units, setUnits] = useState('')
  const [valueType, setValueType] = useState('float')
  const [direction, setDirection] = useState(isVirtual ? 'inout' : 'in')
  const [scanRate, setScanRate] = useState(isVirtual ? '1000' : '5000')
  const [initialValue, setInitialValue] = useState('')
  const [webhookUrl, setWebhookUrl] = useState('')
  const [jsonPath, setJsonPath] = useState('')
  const [browsing, setBrowsing] = useState(!isVirtual)

  const { data: objects, isLoading: browseLoading, error: browseError } = useBrowseObjects(devicePath, browsing && !isVirtual)
  const { mutate, isPending, error: addError } = useAddPoint(devicePath)

  // For virtual, we go straight to config step
  const showConfig = isVirtual || selected !== null

  function pickObject(obj: DiscoveredObject) {
    const meta = inferPointMeta(obj.type)
    setSelected(obj)
    setName(obj.name || `${objectTypeName(obj.type)}${obj.instance}`)
    setValueType(meta.value_type)
    setDirection(meta.direction)
    setBrowsing(false)
  }

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const props: Record<string, unknown> = {}
    if (selected) {
      props.object_type = selected.type
      props.object_instance = selected.instance
    }
    // Parse initial value for virtual points
    let parsedInitial: unknown = undefined
    if (isVirtual && initialValue.trim() !== '') {
      if (valueType === 'float') parsedInitial = parseFloat(initialValue)
      else if (valueType === 'bool') parsedInitial = initialValue.toLowerCase() === 'true'
      else parsedInitial = initialValue
    }
    if (parsedInitial !== undefined) props.initial_value = parsedInitial
    if (isVirtual && webhookUrl.trim()) {
      props.webhook_url = webhookUrl.trim()
      if (jsonPath.trim()) props.json_path = jsonPath.trim()
    }

    const effectiveDirection = (isVirtual && webhookUrl.trim()) ? 'in' : direction
    const effectiveScanRate = (isVirtual && webhookUrl.trim() && parseInt(scanRate, 10) === 0)
      ? 5000
      : parseInt(scanRate, 10)

    const payload: AddPointPayload = {
      name,
      value_type: valueType,
      direction: effectiveDirection,
      units: units || undefined,
      scan_rate_ms: effectiveScanRate,
      props,
    }
    mutate(payload, { onSuccess: onClose })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[560px] max-h-[80vh] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <div>
            <p className="font-semibold text-gray-900 text-sm">Add Point</p>
            <p className="text-xs text-gray-400 font-mono mt-0.5">{devicePath}</p>
          </div>
          <button onClick={onClose} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>

        {!showConfig ? (
          <div className="flex-1 overflow-y-auto">
            <div className="px-5 py-2.5 border-b border-gray-100 flex items-center justify-between">
              <span className="text-xs text-gray-500">Select a BACnet object</span>
              {browseLoading && <Loader2 size={13} className="animate-spin text-gray-400" />}
            </div>

            {browseError && (
              <div className="flex items-center gap-2 text-red-500 text-xs px-5 py-4">
                <AlertCircle size={13} /> {browseError.message}
              </div>
            )}
            {objects && objects.length === 0 && (
              <p className="text-xs text-gray-400 px-5 py-6 text-center">No objects found</p>
            )}
            {objects && objects.length > 0 && (
              <table className="w-full text-xs">
                <thead className="bg-gray-50 border-b border-gray-100">
                  <tr>
                    <th className="text-left px-5 py-2 text-gray-500 font-medium">Type</th>
                    <th className="text-left px-3 py-2 text-gray-500 font-medium">Instance</th>
                    <th className="text-left px-3 py-2 text-gray-500 font-medium">Name</th>
                    <th className="w-16" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-50">
                  {objects.map(obj => (
                    <tr
                      key={`${obj.type}:${obj.instance}`}
                      className="hover:bg-blue-50 cursor-pointer group"
                      onClick={() => pickObject(obj)}
                    >
                      <td className="px-5 py-2.5 font-mono text-gray-700">
                        {objectTypeName(obj.type)}
                        <span className="text-gray-400 ml-1 text-[10px]">({obj.type})</span>
                      </td>
                      <td className="px-3 py-2.5 font-mono text-gray-700">{obj.instance}</td>
                      <td className="px-3 py-2.5 text-gray-500">{obj.name ?? '—'}</td>
                      <td className="px-3 py-2.5 text-right">
                        <ChevronRight size={12} className="opacity-0 group-hover:opacity-100 text-blue-500 ml-auto" />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        ) : (
          <form onSubmit={submit} className="flex flex-col flex-1 overflow-y-auto">
            {selected && (
              <div className="px-5 py-3 border-b border-gray-100">
                <div className="flex items-center gap-2 bg-blue-50 rounded-md px-3 py-2 text-xs">
                  <span className="text-blue-700 font-mono font-semibold">
                    {objectTypeName(selected.type)} {selected.instance}
                  </span>
                  <button type="button" onClick={() => { setSelected(null); setBrowsing(true) }} className="ml-auto text-blue-400 hover:text-blue-700">
                    <RefreshCw size={11} />
                  </button>
                </div>
              </div>
            )}
            {isVirtual && (
              <div className="px-5 pt-3">
                <div className="flex items-center gap-1.5 bg-purple-50 rounded-md px-3 py-2 text-xs text-purple-700">
                  Virtual point — memory-backed, no device required
                </div>
              </div>
            )}

            <div className="px-5 py-4 space-y-3 flex-1">
              <div className="grid grid-cols-2 gap-3">
                <label className="block">
                  <span className="text-xs text-gray-500">Name</span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={name} onChange={e => setName(e.target.value)} required placeholder="Zone Setpoint"
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Units</span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={units} onChange={e => setUnits(e.target.value)} placeholder="°F"
                  />
                </label>
              </div>

              <div className="grid grid-cols-3 gap-3">
                <label className="block">
                  <span className="text-xs text-gray-500">Value Type</span>
                  <select className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300 bg-white" value={valueType} onChange={e => setValueType(e.target.value)}>
                    <option value="float">Float</option>
                    <option value="bool">Bool</option>
                    <option value="enum">Enum</option>
                    <option value="string">String</option>
                  </select>
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Direction</span>
                  <select className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300 bg-white" value={direction} onChange={e => setDirection(e.target.value)}>
                    <option value="in">In (Read)</option>
                    <option value="out">Out (Write)</option>
                    <option value="inout">In/Out</option>
                  </select>
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Scan Rate (ms)</span>
                  <input type="number" min={isVirtual ? '0' : '100'} className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300" value={scanRate} onChange={e => setScanRate(e.target.value)} required />
                </label>
              </div>

              {isVirtual && (
                <label className="block">
                  <span className="text-xs text-gray-500">Initial Value <span className="text-gray-300">(optional)</span></span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={initialValue} onChange={e => setInitialValue(e.target.value)}
                    placeholder={valueType === 'bool' ? 'true / false' : valueType === 'float' ? '0.0' : ''}
                  />
                </label>
              )}

              {isVirtual && (
                <div className="space-y-2 pt-1 border-t border-gray-100">
                  <p className="text-xs text-gray-400 pt-1">Webhook — poll an HTTP endpoint on each scan tick</p>
                  <label className="block">
                    <span className="text-xs text-gray-500">Webhook URL <span className="text-gray-300">(optional)</span></span>
                    <input
                      type="url"
                      className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                      value={webhookUrl} onChange={e => setWebhookUrl(e.target.value)}
                      placeholder="http://sensor-api/temperature"
                    />
                  </label>
                  {webhookUrl.trim() && (
                    <label className="block">
                      <span className="text-xs text-gray-500">JSON Path <span className="text-gray-300">(e.g. data.temperature)</span></span>
                      <input
                        className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                        value={jsonPath} onChange={e => setJsonPath(e.target.value)}
                        placeholder="data.temperature"
                      />
                    </label>
                  )}
                </div>
              )}

              {addError && (
                <p className="text-xs text-red-500 flex items-center gap-1"><AlertCircle size={12} /> {addError.message}</p>
              )}
            </div>

            <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
              <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">Cancel</button>
              <button type="submit" disabled={isPending} className={`flex items-center gap-1.5 text-sm text-white px-4 py-1.5 rounded-md disabled:opacity-50 transition-colors ${isVirtual ? 'bg-purple-600 hover:bg-purple-700' : 'bg-emerald-600 hover:bg-emerald-700'}`}>
                {isPending ? <Loader2 size={13} className="animate-spin" /> : <Plus size={13} />}
                Add Point
              </button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}

// ---- Network Config Panel ----

interface BbmdEntry {
  addr: string
  ttl: number
}

interface NetworkConfigProps {
  path: string
}

function NetworkConfig({ path }: NetworkConfigProps) {
  const { data: networks } = useNetworks()
  const net = networks?.find(n => n.path === path)
  const { mutate: updateNetwork, isPending, error, isSuccess } = useUpdateNetwork()

  // General
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  // BACnet/IP
  const [port, setPort] = useState('47808')
  const [iface, setIface] = useState('')
  const [broadcast, setBroadcast] = useState('')
  // Foreign Device
  const [fdEnabled, setFdEnabled] = useState(false)
  const [fdAddr, setFdAddr] = useState('')
  const [fdTtl, setFdTtl] = useState('60')
  // BBMD table
  const [bbmds, setBbmds] = useState<BbmdEntry[]>([])
  const [bbmdAddr, setBbmdAddr] = useState('')
  const [bbmdTtl, setBbmdTtl] = useState('60')

  const [initialised, setInitialised] = useState(false)

  // Populate form when network data loads
  if (net && !initialised) {
    setName(net.name || '')
    setDesc(net.desc || '')
    setPort(String(net.props?.port ?? 47808))
    setIface(String(net.props?.iface ?? ''))
    setBroadcast(String(net.props?.broadcast ?? ''))
    const fd = net.props?.fd_addr as string | undefined
    setFdEnabled(!!fd)
    setFdAddr(fd ?? '')
    setFdTtl(String(net.props?.fd_ttl ?? 60))
    const rawBbmds = net.props?.bbmds as Array<{ addr: string; ttl: number }> | undefined
    setBbmds(rawBbmds ?? (net.props?.bbmd ? [{ addr: String(net.props.bbmd), ttl: 60 }] : []))
    setInitialised(true)
  }

  // Reset form if network path changes
  const [lastPath, setLastPath] = useState(path)
  if (path !== lastPath) {
    setLastPath(path)
    setInitialised(false)
  }

  function addBbmd() {
    const addr = bbmdAddr.trim()
    if (!addr) return
    setBbmds(prev => [...prev, { addr, ttl: parseInt(bbmdTtl, 10) || 60 }])
    setBbmdAddr('')
    setBbmdTtl('60')
  }

  function removeBbmd(i: number) {
    setBbmds(prev => prev.filter((_, idx) => idx !== i))
  }

  function save(e: React.FormEvent) {
    e.preventDefault()
    const props: Record<string, unknown> = {
      port: parseInt(port, 10) || 47808,
    }
    if (iface.trim()) props.iface = iface.trim()
    if (broadcast.trim()) props.broadcast = broadcast.trim()
    if (fdEnabled && fdAddr.trim()) {
      props.fd_addr = fdAddr.trim()
      props.fd_ttl = parseInt(fdTtl, 10) || 60
    }
    if (bbmds.length > 0) props.bbmds = bbmds

    updateNetwork({ path, name: name || path, desc, props })
  }

  if (!net) {
    return (
      <div className="flex-1 flex items-center justify-center text-gray-400">
        <Loader2 size={16} className="animate-spin" />
      </div>
    )
  }

  return (
    <div className="flex-1 flex flex-col overflow-hidden bg-gray-50">
      {/* Header */}
      <div className="px-6 py-4 border-b border-gray-200 bg-white flex-shrink-0">
        <div className="flex items-center justify-between">
          <div>
            <h2 className="text-base font-semibold text-gray-900">{net.name || net.path}</h2>
            <div className="flex items-center gap-2 mt-1">
              <span className="text-[10px] font-medium bg-blue-100 text-blue-700 px-2 py-0.5 rounded-full">
                {protocolBadge(net.protocol)}
              </span>
              <span className="text-xs text-gray-400 font-mono">{net.path}</span>
            </div>
          </div>
          {isSuccess && (
            <span className="flex items-center gap-1 text-xs text-emerald-600">
              <Check size={12} /> Saved
            </span>
          )}
        </div>
      </div>

      <form onSubmit={save} className="flex-1 overflow-y-auto">
        <div className="max-w-2xl px-6 py-5 space-y-6">

          {/* General */}
          <section>
            <h3 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">General</h3>
            <div className="bg-white rounded-lg border border-gray-200 divide-y divide-gray-100">
              <div className="grid grid-cols-2 gap-4 px-4 py-3">
                <label className="block">
                  <span className="text-xs text-gray-500">Name</span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={name}
                    onChange={e => setName(e.target.value)}
                    placeholder={net.path}
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Description</span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={desc}
                    onChange={e => setDesc(e.target.value)}
                    placeholder="Optional"
                  />
                </label>
              </div>
              <div className="px-4 py-3 grid grid-cols-2 gap-4">
                <div>
                  <span className="text-xs text-gray-500">ID</span>
                  <p className="mt-1 text-xs font-mono text-gray-400 break-all">{net.id}</p>
                </div>
                <div>
                  <span className="text-xs text-gray-500">Path</span>
                  <p className="mt-1 text-xs font-mono text-gray-400 break-all">{net.path}</p>
                </div>
              </div>
            </div>
          </section>

          {/* BACnet/IP Transport */}
          <section>
            <h3 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">BACnet/IP Transport</h3>
            <div className="bg-white rounded-lg border border-gray-200 divide-y divide-gray-100">
              <div className="grid grid-cols-3 gap-4 px-4 py-3">
                <label className="block">
                  <span className="text-xs text-gray-500">UDP Port</span>
                  <input
                    type="number"
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={port}
                    onChange={e => setPort(e.target.value)}
                    required
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Bind Interface <span className="text-gray-300">(optional)</span></span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={iface}
                    onChange={e => setIface(e.target.value)}
                    placeholder="eth0 or 192.168.1.x"
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-gray-500">Broadcast Address <span className="text-gray-300">(optional)</span></span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={broadcast}
                    onChange={e => setBroadcast(e.target.value)}
                    placeholder="192.168.1.255"
                  />
                </label>
              </div>
            </div>
          </section>

          {/* BBMD Table */}
          <section>
            <h3 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-1">BBMD Broadcast Distribution Table</h3>
            <p className="text-xs text-gray-400 mb-3">Add remote BACnet/IP networks for cross-subnet routing.</p>
            <div className="bg-white rounded-lg border border-gray-200">
              {bbmds.length > 0 && (
                <table className="w-full text-xs border-b border-gray-100">
                  <thead className="bg-gray-50">
                    <tr>
                      <th className="text-left px-4 py-2 text-gray-500 font-medium">Address</th>
                      <th className="text-left px-3 py-2 text-gray-500 font-medium w-24">TTL (s)</th>
                      <th className="w-10" />
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-50">
                    {bbmds.map((b, i) => (
                      <tr key={i} className="group">
                        <td className="px-4 py-2.5 font-mono text-gray-700">{b.addr}</td>
                        <td className="px-3 py-2.5 text-gray-500">{b.ttl}</td>
                        <td className="px-3 py-2.5 text-right">
                          <button
                            type="button"
                            onClick={() => removeBbmd(i)}
                            className="opacity-0 group-hover:opacity-100 text-red-400 hover:text-red-600 transition-opacity"
                          >
                            <Trash2 size={12} />
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
              <div className="flex items-end gap-2 px-4 py-3">
                <label className="block flex-1">
                  <span className="text-xs text-gray-500">IP Address</span>
                  <input
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={bbmdAddr}
                    onChange={e => setBbmdAddr(e.target.value)}
                    placeholder="192.168.2.1"
                    onKeyDown={e => e.key === 'Enter' && (e.preventDefault(), addBbmd())}
                  />
                </label>
                <label className="block w-24">
                  <span className="text-xs text-gray-500">TTL (s)</span>
                  <input
                    type="number"
                    className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                    value={bbmdTtl}
                    onChange={e => setBbmdTtl(e.target.value)}
                    min="10"
                  />
                </label>
                <button
                  type="button"
                  onClick={addBbmd}
                  className="flex items-center gap-1 text-xs bg-gray-100 hover:bg-gray-200 text-gray-700 px-3 py-1.5 rounded-md transition-colors mb-0.5"
                >
                  <Plus size={12} /> Add
                </button>
              </div>
            </div>
          </section>

          {/* Foreign Device */}
          <section>
            <h3 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-1">Foreign Device Registration</h3>
            <p className="text-xs text-gray-400 mb-3">Register this device with a remote BBMD to receive broadcasts across subnets.</p>
            <div className="bg-white rounded-lg border border-gray-200 divide-y divide-gray-100">
              <div className="flex items-center gap-3 px-4 py-3">
                <button
                  type="button"
                  role="switch"
                  aria-checked={fdEnabled}
                  onClick={() => setFdEnabled(v => !v)}
                  className={`relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors ${fdEnabled ? 'bg-blue-600' : 'bg-gray-200'}`}
                >
                  <span className={`pointer-events-none inline-block h-4 w-4 rounded-full bg-white shadow ring-0 transition-transform ${fdEnabled ? 'translate-x-4' : 'translate-x-0'}`} />
                </button>
                <span className="text-sm text-gray-700">Enable Foreign Device Registration</span>
              </div>
              {fdEnabled && (
                <div className="grid grid-cols-2 gap-4 px-4 py-3">
                  <label className="block">
                    <span className="text-xs text-gray-500">BBMD Address</span>
                    <input
                      className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                      value={fdAddr}
                      onChange={e => setFdAddr(e.target.value)}
                      required={fdEnabled}
                      placeholder="192.168.2.1:47808"
                    />
                  </label>
                  <label className="block">
                    <span className="text-xs text-gray-500">Registration TTL (s)</span>
                    <input
                      type="number"
                      min="10"
                      className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                      value={fdTtl}
                      onChange={e => setFdTtl(e.target.value)}
                    />
                  </label>
                </div>
              )}
            </div>
          </section>

          {error && (
            <p className="text-xs text-red-500 flex items-center gap-1">
              <AlertCircle size={12} /> {error.message}
            </p>
          )}
        </div>

        {/* Sticky save footer */}
        <div className="sticky bottom-0 border-t border-gray-200 bg-white px-6 py-3 flex justify-end">
          <button
            type="submit"
            disabled={isPending}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-5 py-2 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {isPending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
            Save Changes
          </button>
        </div>
      </form>
    </div>
  )
}

// ---- Selection type ----

type Selection =
  | { kind: 'network'; path: string }
  | { kind: 'device'; path: string }
  | null

// ---- Sidebar Tree ----

interface SidebarTreeProps {
  selection: Selection
  onSelectNetwork: (path: string) => void
  onSelectDevice: (path: string) => void
  onAddNetwork: () => void
  onDiscover: (networkPath: string) => void
  onAddVirtual: (networkPath: string) => void
}

function SidebarTree({
  selection,
  onSelectNetwork,
  onSelectDevice,
  onAddNetwork,
  onDiscover,
  onAddVirtual,
}: SidebarTreeProps) {
  const { data: networks, isLoading: netLoading, error: netError } = useNetworks()
  const { data: allDevices } = useDevices()
  const { mutate: removeNetwork } = useRemoveNetwork()
  const { mutate: removeDevice } = useRemoveDevice()

  const selectedNetPath = selection?.kind === 'network' ? selection.path : null
  const selectedDevPath = selection?.kind === 'device' ? selection.path : null

  const selectedDevNet = useMemo(() => {
    if (!selectedDevPath || !allDevices) return null
    return allDevices.find(d => d.path === selectedDevPath)?.network_path ?? null
  }, [selectedDevPath, allDevices])

  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())

  useEffect(() => {
    if (selectedNetPath) setExpanded(prev => new Set([...prev, selectedNetPath]))
  }, [selectedNetPath])

  useEffect(() => {
    if (selectedDevNet) setExpanded(prev => new Set([...prev, selectedDevNet]))
  }, [selectedDevNet])

  function toggleExpand(netPath: string, e: React.MouseEvent) {
    e.stopPropagation()
    setExpanded(prev => {
      const next = new Set(prev)
      if (next.has(netPath)) next.delete(netPath)
      else next.add(netPath)
      return next
    })
  }

  return (
    <aside className="w-60 flex-shrink-0 border-r border-gray-200 flex flex-col bg-white">
      <div className="flex items-center justify-between px-4 py-3 border-b border-gray-100">
        <span className="text-xs font-semibold text-gray-500 uppercase tracking-wider">Networks</span>
        <button
          onClick={onAddNetwork}
          className="p-1 text-blue-600 hover:text-blue-800 hover:bg-blue-50 rounded transition-colors"
          title="Add network"
        >
          <Plus size={12} />
        </button>
      </div>

      <div className="flex-1 overflow-y-auto">
        {netLoading && (
          <div className="flex items-center gap-2 text-gray-400 text-xs px-4 py-3">
            <Loader2 size={12} className="animate-spin" /> Loading…
          </div>
        )}
        {netError && (
          <div className="flex items-center gap-2 text-red-400 text-xs px-4 py-3">
            <AlertCircle size={12} /> {netError.message}
          </div>
        )}
        {networks && networks.length === 0 && (
          <div className="flex flex-col items-center justify-center py-10 text-gray-400 px-4 text-center">
            <NetworkIcon size={22} className="mb-2 opacity-40" />
            <p className="text-xs">No networks yet</p>
            <p className="text-xs mt-1 opacity-70">Click + to add one</p>
          </div>
        )}

        {networks?.map(net => {
          const isNetSelected = selection?.kind === 'network' && selection.path === net.path
          const isExpanded = expanded.has(net.path)
          const isVirtual = net.protocol === 'virtual'
          const netDevices = (allDevices ?? []).filter(d => d.network_path === net.path)

          return (
            <div key={net.path}>
              <div
                className={`group flex items-center gap-1.5 px-2 py-2 cursor-pointer transition-colors ${
                  isNetSelected ? 'bg-blue-50' : 'hover:bg-gray-50'
                }`}
                onClick={() => onSelectNetwork(net.path)}
              >
                <button
                  onClick={e => toggleExpand(net.path, e)}
                  className="flex-shrink-0 p-0.5 text-gray-400 hover:text-gray-600 rounded transition-colors"
                >
                  {isExpanded ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                </button>

                <NetworkIcon size={12} className={`flex-shrink-0 ${isNetSelected ? 'text-blue-500' : 'text-gray-400'}`} />

                <div className="flex-1 min-w-0">
                  <p className="text-xs font-medium text-gray-800 truncate">{net.name || net.path}</p>
                  <p className="text-[10px] text-gray-400 mt-0.5">
                    <span className={isVirtual ? 'text-purple-500 font-medium' : 'text-blue-500 font-medium'}>
                      {protocolBadge(net.protocol)}
                    </span>
                    {' · '}{net.device_count} device{net.device_count !== 1 ? 's' : ''}
                  </p>
                </div>

                <div className="flex items-center gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0">
                  {isVirtual ? (
                    <button
                      onClick={e => { e.stopPropagation(); onAddVirtual(net.path) }}
                      className="p-1 text-purple-500 hover:text-purple-700 hover:bg-purple-50 rounded transition-colors"
                      title="Add virtual device"
                    >
                      <Plus size={11} />
                    </button>
                  ) : (
                    <button
                      onClick={e => { e.stopPropagation(); onDiscover(net.path) }}
                      className="p-1 text-blue-500 hover:text-blue-700 hover:bg-blue-50 rounded transition-colors"
                      title="Discover devices"
                    >
                      <Search size={11} />
                    </button>
                  )}
                  <button
                    onClick={e => {
                      e.stopPropagation()
                      if (confirm(`Remove network ${net.name || net.path}?`)) removeNetwork(net.path)
                    }}
                    className="p-1 text-red-400 hover:text-red-600 hover:bg-red-50 rounded transition-colors"
                    title="Remove network"
                  >
                    <Trash2 size={11} />
                  </button>
                </div>
              </div>

              {isExpanded && (
                <div className="ml-5 border-l border-gray-100">
                  {netDevices.length === 0 ? (
                    <p className="px-3 py-1.5 text-[10px] text-gray-400 italic">
                      {isVirtual ? 'No devices' : 'No devices — click 🔍 to scan'}
                    </p>
                  ) : netDevices.map(dev => {
                    const isDevSelected = selection?.kind === 'device' && selection.path === dev.path
                    return (
                      <div
                        key={dev.path}
                        onClick={() => onSelectDevice(dev.path)}
                        className={`group flex items-center gap-2 px-3 py-1.5 cursor-pointer transition-colors ${
                          isDevSelected
                            ? 'bg-blue-50 border-l-2 border-blue-400 -ml-px pl-[11px]'
                            : 'hover:bg-gray-50'
                        }`}
                      >
                        <Server size={11} className={`flex-shrink-0 ${isDevSelected ? 'text-blue-500' : 'text-gray-400'}`} />
                        <div className="flex-1 min-w-0">
                          <p className="text-xs font-medium text-gray-800 truncate">{dev.name}</p>
                          <p className="text-[10px] text-gray-400 font-mono truncate">
                            {dev.host ?? `${dev.point_count} pt${dev.point_count !== 1 ? 's' : ''}`}
                          </p>
                        </div>
                        <button
                          onClick={e => {
                            e.stopPropagation()
                            if (confirm(`Remove ${dev.name}?`)) removeDevice(dev.path)
                          }}
                          className="opacity-0 group-hover:opacity-100 p-0.5 text-red-400 hover:text-red-600 rounded transition-opacity flex-shrink-0"
                        >
                          <Trash2 size={11} />
                        </button>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          )
        })}
      </div>
    </aside>
  )
}

// ---- Command Palette ----

interface CmdItem {
  kind: 'network' | 'device' | 'point'
  path: string
  name: string
  sub: string
  networkPath?: string
  devicePath?: string
}

interface CommandPaletteProps {
  onClose: () => void
  onSelectNetwork: (path: string) => void
  onSelectDevice: (path: string) => void
}

function CommandPalette({ onClose, onSelectNetwork, onSelectDevice }: CommandPaletteProps) {
  const [query, setQuery] = useState('')
  const [cursor, setCursor] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  const { data: networks } = useNetworks()
  const { data: devices } = useDevices()
  const { data: points } = usePoints()

  const items = useMemo<CmdItem[]>(() => {
    const all: CmdItem[] = []
    for (const n of networks ?? [])
      all.push({ kind: 'network', path: n.path, name: n.name || n.path, sub: protocolBadge(n.protocol) })
    for (const d of devices ?? [])
      all.push({ kind: 'device', path: d.path, name: d.name, sub: d.host ?? d.network_path, networkPath: d.network_path })
    for (const p of points ?? [])
      all.push({ kind: 'point', path: p.path, name: p.name, sub: `${p.value_type} · ${p.direction}`, devicePath: p.device_path })
    return all
  }, [networks, devices, points])

  const filtered = useMemo(() => {
    if (!query.trim()) return items.slice(0, 30)
    const q = query.toLowerCase()
    return items.filter(it =>
      it.name.toLowerCase().includes(q) ||
      it.path.toLowerCase().includes(q) ||
      it.sub.toLowerCase().includes(q)
    ).slice(0, 30)
  }, [items, query])

  useEffect(() => setCursor(0), [filtered])
  useEffect(() => { inputRef.current?.focus() }, [])

  function select(item: CmdItem) {
    if (item.kind === 'network') {
      onSelectNetwork(item.path)
    } else if (item.kind === 'device') {
      if (item.networkPath) onSelectNetwork(item.networkPath)
      onSelectDevice(item.path)
    } else {
      if (item.devicePath) onSelectDevice(item.devicePath)
    }
    onClose()
  }

  function handleKey(e: React.KeyboardEvent) {
    if (e.key === 'ArrowDown') { e.preventDefault(); setCursor(c => Math.min(c + 1, filtered.length - 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setCursor(c => Math.max(c - 1, 0)) }
    else if (e.key === 'Enter') { e.preventDefault(); if (filtered[cursor]) select(filtered[cursor]) }
    else if (e.key === 'Escape') { e.preventDefault(); onClose() }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center pt-[15vh] bg-black/40" onClick={onClose}>
      <div
        className="bg-white rounded-xl shadow-2xl w-[560px] max-h-[60vh] flex flex-col overflow-hidden"
        onClick={e => e.stopPropagation()}
        onKeyDown={handleKey}
      >
        <div className="flex items-center gap-3 px-4 py-3 border-b border-gray-100">
          <Search size={15} className="text-gray-400 flex-shrink-0" />
          <input
            ref={inputRef}
            className="flex-1 text-sm focus:outline-none placeholder-gray-400"
            placeholder="Search networks, devices, points…"
            value={query}
            onChange={e => setQuery(e.target.value)}
          />
          <kbd className="text-[10px] text-gray-400 bg-gray-100 px-1.5 py-0.5 rounded font-mono">Esc</kbd>
        </div>

        <div className="flex-1 overflow-y-auto py-1">
          {filtered.length === 0 && (
            <p className="text-xs text-gray-400 text-center py-8">No results for &quot;{query}&quot;</p>
          )}
          {filtered.map((item, i) => (
            <div
              key={item.path}
              className={`flex items-center gap-3 px-4 py-2.5 cursor-pointer transition-colors ${
                i === cursor ? 'bg-blue-50' : 'hover:bg-gray-50'
              }`}
              onClick={() => select(item)}
              onMouseEnter={() => setCursor(i)}
            >
              {item.kind === 'network' && <NetworkIcon size={13} className="text-blue-400 flex-shrink-0" />}
              {item.kind === 'device' && <Server size={13} className="text-gray-400 flex-shrink-0" />}
              {item.kind === 'point' && <Activity size={13} className="text-emerald-400 flex-shrink-0" />}
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-medium text-gray-800 truncate">{item.name}</span>
                  <span className={`text-[9px] font-semibold uppercase px-1.5 py-0.5 rounded flex-shrink-0 ${
                    item.kind === 'network' ? 'bg-blue-100 text-blue-600' :
                    item.kind === 'device' ? 'bg-gray-100 text-gray-500' :
                    'bg-emerald-100 text-emerald-600'
                  }`}>{item.kind}</span>
                </div>
                <p className="text-xs text-gray-400 truncate">{item.sub}</p>
              </div>
            </div>
          ))}
        </div>

        <div className="px-4 py-2 border-t border-gray-100 flex items-center gap-4 text-[10px] text-gray-400">
          <span><kbd className="bg-gray-100 px-1 rounded font-mono">↑↓</kbd> navigate</span>
          <span><kbd className="bg-gray-100 px-1 rounded font-mono">↵</kbd> open</span>
          <span><kbd className="bg-gray-100 px-1 rounded font-mono">Esc</kbd> close</span>
        </div>
      </div>
    </div>
  )
}

// ---- Priority Array Panel ----

const PRIORITY_LABELS: Record<number, string> = {
  1: 'Manual-Life Safety', 2: 'Auto-Life Safety', 3: 'Available', 4: 'Available',
  5: 'Critical Equip Ctrl', 6: 'Min On/Off', 7: 'Available', 8: 'Manual Operator',
  9: 'Available', 10: 'Available', 11: 'Available', 12: 'Available',
  13: 'Available', 14: 'Available', 15: 'Available', 16: 'Scheduling',
}

interface PriorityPanelProps {
  pointPath: string
  valueType: string
  colSpan: number
  onClose: () => void
}

function PriorityPanel({ pointPath, valueType, colSpan, onClose }: PriorityPanelProps) {
  const { data, isLoading, error } = usePriorityArray(pointPath, true)
  const { mutate: override, isPending: overriding } = useOverridePoint()
  const { mutate: release } = useReleasePoint()
  const [overrideValue, setOverrideValue] = useState('')
  const [overridePriority, setOverridePriority] = useState(8)
  const [releasingPriority, setReleasingPriority] = useState<number | null>(null)

  function handleOverride(e: React.FormEvent) {
    e.preventDefault()
    let parsed: unknown = overrideValue
    if (valueType === 'float') parsed = parseFloat(overrideValue) || 0
    else if (valueType === 'bool') parsed = overrideValue.toLowerCase() === 'true'
    override({ path: pointPath, value: parsed, priority: overridePriority })
  }

  function handleRelease(priority: number) {
    setReleasingPriority(priority)
    release({ path: pointPath, priority }, { onSettled: () => setReleasingPriority(null) })
  }

  return (
    <tr>
      <td colSpan={colSpan} className="p-0 border-t border-blue-100">
        <div className="px-4 py-2 bg-blue-50/30">
          <div className="bg-white rounded-lg border border-gray-200 overflow-hidden text-xs max-w-lg">
            <div className="flex items-center justify-between px-3 py-2 border-b border-gray-100 bg-gray-50/80">
              <span className="text-[10px] font-semibold text-gray-600 uppercase tracking-wider">Priority Array</span>
              <button onClick={onClose} className="text-gray-400 hover:text-gray-600 transition-colors"><X size={11} /></button>
            </div>

            {isLoading && (
              <div className="flex items-center justify-center gap-1.5 py-4 text-gray-400">
                <Loader2 size={11} className="animate-spin" /> Reading…
              </div>
            )}
            {error && (
              <div className="flex items-center gap-1.5 text-red-500 px-3 py-2">
                <AlertCircle size={11} /> {error.message}
              </div>
            )}

            {data && (
              <>
                <div className="max-h-44 overflow-y-auto divide-y divide-gray-50">
                  {data.slots.map(slot => (
                    <div
                      key={slot.priority}
                      className={`flex items-center gap-2 px-3 py-1 ${slot.active ? 'bg-amber-50' : ''}`}
                    >
                      <span className="text-gray-400 font-mono text-[10px] w-5 flex-shrink-0">P{slot.priority}</span>
                      <span className="text-gray-300 text-[9px] w-28 truncate flex-shrink-0">{PRIORITY_LABELS[slot.priority]}</span>
                      <span className={`flex-1 font-mono font-semibold text-[11px] ${slot.active ? 'text-amber-700' : 'text-gray-300'}`}>
                        {slot.active ? fmtVal(slot.value) : '—'}
                      </span>
                      {slot.active && (
                        <button
                          onClick={() => handleRelease(slot.priority)}
                          disabled={releasingPriority === slot.priority}
                          className="text-[9px] text-red-400 hover:text-red-600 font-medium disabled:opacity-50 flex-shrink-0"
                        >
                          {releasingPriority === slot.priority
                            ? <Loader2 size={9} className="animate-spin" />
                            : 'Release'}
                        </button>
                      )}
                    </div>
                  ))}
                </div>

                {data.relinquish_default != null && (
                  <div className="px-3 py-1.5 border-t border-gray-100 text-[10px] text-gray-500">
                    Relinquish Default: <span className="font-mono text-gray-700">{fmtVal(data.relinquish_default)}</span>
                  </div>
                )}

                <form onSubmit={handleOverride} className="flex items-center gap-2 px-3 py-2 border-t border-gray-100">
                  <span className="text-gray-600 font-medium flex-shrink-0 text-[10px]">Override</span>
                  <input
                    className="flex-1 min-w-0 border border-gray-200 rounded px-2 py-1 text-[10px] font-mono focus:outline-none focus:ring-1 focus:ring-blue-300"
                    placeholder={valueType === 'bool' ? 'true / false' : '0.0'}
                    value={overrideValue}
                    onChange={e => setOverrideValue(e.target.value)}
                    required
                  />
                  <span className="text-gray-500 text-[10px] flex-shrink-0">at</span>
                  <select
                    className="border border-gray-200 rounded px-1.5 py-1 text-[10px] bg-white focus:outline-none focus:ring-1 focus:ring-blue-300"
                    value={overridePriority}
                    onChange={e => setOverridePriority(Number(e.target.value))}
                  >
                    {Array.from({ length: 16 }, (_, i) => i + 1).map(p => (
                      <option key={p} value={p}>P{p}</option>
                    ))}
                  </select>
                  <button
                    type="submit"
                    disabled={overriding}
                    className="flex items-center gap-1 text-[10px] bg-blue-600 text-white px-2.5 py-1 rounded hover:bg-blue-700 disabled:opacity-50 transition-colors flex-shrink-0"
                  >
                    {overriding && <Loader2 size={8} className="animate-spin" />}
                    Set
                  </button>
                </form>
              </>
            )}
          </div>
        </div>
      </td>
    </tr>
  )
}

// ---- Device Detail Panel ----

function objTypeBadgeClass(type: number): string {
  if (type <= 2) return 'bg-blue-100 text-blue-700'
  if (type <= 5) return 'bg-green-100 text-green-700'
  if (type === 8) return 'bg-gray-100 text-gray-500'
  return 'bg-purple-100 text-purple-700'
}

interface DeviceDetailProps {
  path: string
  isVirtual?: boolean
  onAddPoint: () => void
}

function DeviceDetail({ path, isVirtual = false, onAddPoint }: DeviceDetailProps) {
  const { data, isLoading, error } = useDevice(path)
  const { mutate: removePoint } = useRemovePoint()
  const { mutate: writePoint } = useWritePoint()
  const { mutate: addPoint } = useAddPoint(path)

  const {
    data: objects,
    isLoading: browseLoading,
    error: browseError,
    refetch: refetchObjects,
  } = useBrowseObjects(path, !isVirtual)

  const [editingPath, setEditingPath] = useState<string | null>(null)
  const [editValue, setEditValue] = useState('')
  const [addingKey, setAddingKey] = useState<string | null>(null)
  const [priorityPath, setPriorityPath] = useState<string | null>(null)

  const addedKeys = useMemo(() => {
    const s = new Set<string>()
    for (const pt of data?.points ?? []) {
      const ot = pt.props?.object_type
      const oi = pt.props?.object_instance
      if (ot != null && oi != null) s.add(`${ot}:${oi}`)
    }
    return s
  }, [data?.points])

  function startEdit(ptPath: string, current: unknown) {
    setEditingPath(ptPath)
    setEditValue(current == null ? '' : String(current))
  }

  function commitEdit(ptPath: string, valueType: string) {
    let parsed: unknown = editValue
    if (valueType === 'float') parsed = parseFloat(editValue) || 0
    else if (valueType === 'bool') parsed = editValue.toLowerCase() === 'true'
    writePoint({ path: ptPath, value: parsed })
    setEditingPath(null)
  }

  function handleAddDiscovered(obj: DiscoveredObject) {
    const meta = inferPointMeta(obj.type)
    const rawName = obj.name || `${objectTypeName(obj.type)}${obj.instance}`
    const key = `${obj.type}:${obj.instance}`
    setAddingKey(key)
    addPoint(
      {
        name: rawName,
        value_type: meta.value_type,
        direction: meta.direction,
        scan_rate_ms: 5000,
        props: { object_type: obj.type, object_instance: obj.instance },
      },
      { onSettled: () => setAddingKey(null) },
    )
  }

  if (isLoading) {
    return (
      <div className="flex-1 flex items-center justify-center text-gray-400 gap-2 text-sm">
        <Loader2 size={14} className="animate-spin" /> Loading…
      </div>
    )
  }
  if (error) {
    return (
      <div className="flex-1 flex items-center justify-center">
        <div className="text-center text-red-500 text-sm">
          <AlertCircle size={24} className="mx-auto mb-2" />
          {error.message}
        </div>
      </div>
    )
  }
  if (!data) return null

  const points = data.points ?? []

  return (
    <div className="flex-1 flex flex-col overflow-hidden">

      {/* Header */}
      <div className="px-6 py-4 border-b border-gray-100 bg-white flex-shrink-0">
        <div className="flex items-start justify-between">
          <div>
            <h2 className="text-base font-semibold text-gray-900">{data.name}</h2>
            <div className="flex items-center gap-3 mt-1 text-xs text-gray-400 flex-wrap">
              <span className="font-mono text-[10px]" title="UUID">ID: {data.id || '—'}</span>
              {data.host && <span className="font-mono">{data.host}</span>}
              {data.props?.device_instance !== undefined && (
                <span>Instance {String(data.props.device_instance)}</span>
              )}
            </div>
          </div>
          {isVirtual && (
            <button
              onClick={onAddPoint}
              className="flex items-center gap-1.5 text-xs bg-purple-600 text-white px-3 py-1.5 rounded-md hover:bg-purple-700 transition-colors flex-shrink-0"
            >
              <Plus size={13} /> Add Point
            </button>
          )}
        </div>
      </div>

      {/* Points pane */}
      <div
        className="flex flex-col overflow-hidden border-b border-gray-200"
        style={isVirtual ? { flex: '1 1 auto' } : { flex: '0 0 45%' }}
      >
        <div className="flex items-center gap-2 px-4 py-2 bg-gray-50 border-b border-gray-100 flex-shrink-0">
          <span className="text-[10px] font-semibold text-gray-500 uppercase tracking-wider">Points</span>
          {points.length > 0 && (
            <span className="text-[10px] bg-gray-200 text-gray-500 px-1.5 py-0.5 rounded-full">{points.length}</span>
          )}
        </div>

        <div className="overflow-y-auto flex-1">
          {points.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-10 text-gray-400">
              <Activity size={22} className="mb-2 opacity-40" />
              <p className="text-xs">No points added</p>
              {!isVirtual && <p className="text-xs mt-1 opacity-60">Use Discovered Objects below to add</p>}
            </div>
          ) : (
            <table className="w-full text-xs">
              <thead className="bg-gray-50 border-b border-gray-100 sticky top-0">
                <tr>
                  <th className="w-4 px-4 py-2" />
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Name</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Value</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Units</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Type</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Dir</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">Scan</th>
                  <th className="text-left px-3 py-2 text-gray-500 font-medium">ID</th>
                  <th className="w-8" />
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-50">
                {points.map(pt => {
                  const isCommandable = !isVirtual && (pt.direction === 'out' || pt.direction === 'inout') && pt.props?.object_type != null
                  return (
                    <React.Fragment key={pt.path}>
                      <tr className="hover:bg-gray-50 group">
                        <td className="px-4 py-2.5">{statusDot(pt.status)}</td>
                        <td className="px-3 py-2.5 font-medium text-gray-800">
                          <span className="flex items-center gap-1.5">
                            {pt.name}
                            {!!pt.props?.webhook_url && (
                              <span className="text-[9px] font-semibold uppercase tracking-wide bg-indigo-100 text-indigo-600 px-1.5 py-0.5 rounded">webhook</span>
                            )}
                          </span>
                        </td>
                        <td className="px-3 py-2.5 font-mono">
                          {isVirtual && (pt.direction === 'out' || pt.direction === 'inout') ? (
                            editingPath === pt.path ? (
                              <input
                                autoFocus
                                className="w-24 border border-blue-300 rounded px-1.5 py-0.5 text-xs font-mono focus:outline-none focus:ring-1 focus:ring-blue-400"
                                value={editValue}
                                onChange={e => setEditValue(e.target.value)}
                                onBlur={() => commitEdit(pt.path, pt.value_type)}
                                onKeyDown={e => {
                                  if (e.key === 'Enter') commitEdit(pt.path, pt.value_type)
                                  if (e.key === 'Escape') setEditingPath(null)
                                }}
                              />
                            ) : (
                              <button
                                onClick={() => startEdit(pt.path, pt.value)}
                                className="flex items-center gap-1 text-blue-700 font-semibold hover:text-blue-900 group"
                              >
                                {fmtVal(pt.value)}
                                <Pencil size={10} className="opacity-0 group-hover:opacity-60 transition-opacity" />
                              </button>
                            )
                          ) : (
                            <span className="text-blue-700 font-semibold">{fmtVal(pt.value)}</span>
                          )}
                        </td>
                        <td className="px-3 py-2.5 text-gray-500">{pt.units ?? '—'}</td>
                        <td className="px-3 py-2.5 text-gray-500 uppercase text-[10px]">{pt.value_type}</td>
                        <td className="px-3 py-2.5 text-gray-500 text-[10px]">{pt.direction}</td>
                        <td className="px-3 py-2.5 text-gray-400">{pt.scan_rate_ms}ms</td>
                        <td className="px-3 py-2.5 font-mono text-gray-400 text-[10px]" title={pt.path}>{pt.id || '—'}</td>
                        <td className="px-3 py-2.5">
                          <div className="flex items-center gap-1 justify-end">
                            {isCommandable && (
                              <button
                                onClick={() => setPriorityPath(priorityPath === pt.path ? null : pt.path)}
                                title="Priority Array"
                                className={`text-[9px] font-semibold px-1.5 py-0.5 rounded transition-colors ${
                                  priorityPath === pt.path
                                    ? 'bg-amber-100 text-amber-700'
                                    : 'opacity-0 group-hover:opacity-100 bg-gray-100 text-gray-500 hover:bg-gray-200'
                                }`}
                              >
                                PA
                              </button>
                            )}
                            <button
                              onClick={() => { if (confirm(`Remove ${pt.name}?`)) removePoint(pt.path) }}
                              className="opacity-0 group-hover:opacity-100 text-red-400 hover:text-red-600 transition-opacity"
                            >
                              <Trash2 size={11} />
                            </button>
                          </div>
                        </td>
                      </tr>
                      {priorityPath === pt.path && (
                        <PriorityPanel
                          key={`pa-${pt.path}`}
                          pointPath={pt.path}
                          valueType={pt.value_type}
                          colSpan={9}
                          onClose={() => setPriorityPath(null)}
                        />
                      )}
                    </React.Fragment>
                  )
                })}
              </tbody>
            </table>
          )}
        </div>
      </div>

      {/* Discovered Objects pane (BACnet only) */}
      {!isVirtual && (
        <div className="flex flex-col overflow-hidden flex-1">
          <div className="flex items-center gap-2 px-4 py-2 bg-gray-50 border-b border-gray-100 flex-shrink-0">
            <span className="text-[10px] font-semibold text-gray-500 uppercase tracking-wider">Discovered Objects</span>
            {objects && (
              <span className="text-[10px] bg-gray-200 text-gray-500 px-1.5 py-0.5 rounded-full">{objects.length}</span>
            )}
            <div className="ml-auto flex items-center gap-2">
              {browseLoading && <Loader2 size={11} className="animate-spin text-gray-400" />}
              <button
                onClick={() => refetchObjects()}
                disabled={browseLoading}
                className="flex items-center gap-1 text-[10px] text-gray-500 hover:text-gray-700 px-2 py-1 rounded hover:bg-gray-200 transition-colors disabled:opacity-40"
              >
                <RefreshCw size={10} /> Refresh
              </button>
            </div>
          </div>

          <div className="overflow-y-auto flex-1">
            {browseError && (
              <div className="flex items-center gap-2 text-red-500 text-xs px-4 py-3">
                <AlertCircle size={12} /> {browseError.message}
              </div>
            )}
            {browseLoading && !objects && (
              <div className="flex items-center justify-center gap-2 py-10 text-gray-400 text-xs">
                <Loader2 size={13} className="animate-spin" /> Scanning device…
              </div>
            )}
            {objects && objects.length === 0 && (
              <p className="text-xs text-gray-400 text-center py-8">No objects found</p>
            )}
            {objects && objects.length > 0 && (
              <table className="w-full text-xs">
                <thead className="bg-gray-50 border-b border-gray-100 sticky top-0">
                  <tr>
                    <th className="text-left px-4 py-2 text-gray-500 font-medium">Object</th>
                    <th className="text-left px-3 py-2 text-gray-500 font-medium">Name</th>
                    <th className="text-left px-3 py-2 text-gray-500 font-medium w-28">Value</th>
                    <th className="w-20" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-50">
                  {objects.map(obj => {
                    const key = `${obj.type}:${obj.instance}`
                    const isAdded = addedKeys.has(key)
                    const isAddingThis = addingKey === key
                    const isDevice = obj.type === 8
                    return (
                      <tr key={key} className={`group ${isAdded ? 'bg-emerald-50/50' : 'hover:bg-blue-50/60'}`}>
                        <td className="px-4 py-2.5">
                          <span className={`inline-block text-[10px] font-semibold font-mono px-1.5 py-0.5 rounded ${objTypeBadgeClass(obj.type)}`}>
                            {objectTypeName(obj.type)}:{obj.instance}
                          </span>
                        </td>
                        <td className="px-3 py-2.5 text-gray-700 font-medium">{obj.name || '—'}</td>
                        <td className="px-3 py-2.5 font-mono text-blue-700 font-semibold">
                          {isDevice ? '—' : fmtVal(obj.value)}
                        </td>
                        <td className="px-3 py-2.5 text-right">
                          {isDevice ? null : isAdded ? (
                            <span className="flex items-center gap-1 text-emerald-600 justify-end text-[10px] font-medium">
                              <Check size={11} /> Added
                            </span>
                          ) : (
                            <button
                              onClick={() => handleAddDiscovered(obj)}
                              disabled={isAddingThis}
                              className="opacity-0 group-hover:opacity-100 flex items-center gap-1 text-blue-600 hover:text-blue-800 font-medium transition-opacity ml-auto disabled:opacity-50"
                            >
                              {isAddingThis
                                ? <Loader2 size={11} className="animate-spin" />
                                : <Plus size={11} />}
                              Add
                            </button>
                          )}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

// ---- Page ----

type Modal =
  | { kind: 'addNetwork' }
  | { kind: 'discover'; networkPath: string }
  | { kind: 'addDevice'; discovered: DiscoveredDevice; networkPath: string }
  | { kind: 'addVirtualDevice'; networkPath: string }
  | { kind: 'addPoint'; devicePath: string; isVirtual: boolean }
  | null

export default function NetworkPage() {
  const [selectedNetwork, setSelectedNetwork] = useState<string | null>(null)
  const [selectedDevice, setSelectedDevice] = useState<string | null>(null)
  const [modal, setModal] = useState<Modal>(null)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const { data: networks } = useNetworks()
  const { data: allDevices } = useDevices()

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        e.preventDefault()
        setPaletteOpen(v => !v)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (selectedNetwork && networks && !networks.find(n => n.path === selectedNetwork)) {
      setSelectedNetwork(null)
      setSelectedDevice(null)
    }
  }, [networks, selectedNetwork])

  useEffect(() => {
    if (selectedDevice && allDevices && !allDevices.find(d => d.path === selectedDevice)) {
      setSelectedDevice(null)
    }
  }, [allDevices, selectedDevice])

  function handleSelectNetwork(path: string) {
    setSelectedNetwork(path)
    setSelectedDevice(null)
  }

  function handleSelectDevice(path: string) {
    setSelectedDevice(path)
    const dev = allDevices?.find(d => d.path === path)
    if (dev) setSelectedNetwork(dev.network_path)
  }

  const selectedNetworkObj = networks?.find(n => n.path === selectedNetwork)
  const selectedDeviceNetObj = useMemo(() => {
    if (!selectedDevice || !allDevices || !networks) return null
    const dev = allDevices.find(d => d.path === selectedDevice)
    return networks.find(n => n.path === dev?.network_path) ?? null
  }, [selectedDevice, allDevices, networks])
  const isVirtualNetwork = (selectedNetworkObj ?? selectedDeviceNetObj)?.protocol === 'virtual'

  const selection: Selection = selectedDevice
    ? { kind: 'device', path: selectedDevice }
    : selectedNetwork
      ? { kind: 'network', path: selectedNetwork }
      : null

  return (
    <div className="flex h-full">
      <SidebarTree
        selection={selection}
        onSelectNetwork={handleSelectNetwork}
        onSelectDevice={handleSelectDevice}
        onAddNetwork={() => setModal({ kind: 'addNetwork' })}
        onDiscover={networkPath => setModal({ kind: 'discover', networkPath })}
        onAddVirtual={networkPath => setModal({ kind: 'addVirtualDevice', networkPath })}
      />

      {selectedDevice ? (
        <DeviceDetail
          path={selectedDevice}
          isVirtual={isVirtualNetwork}
          onAddPoint={() => setModal({ kind: 'addPoint', devicePath: selectedDevice, isVirtual: isVirtualNetwork ?? false })}
        />
      ) : selectedNetwork ? (
        <NetworkConfig path={selectedNetwork} />
      ) : (
        <div className="flex-1 flex flex-col items-center justify-center text-gray-400">
          <NetworkIcon size={40} className="mb-4 opacity-25" />
          <p className="text-sm">Select a network or device</p>
          <p className="text-xs mt-1 opacity-70">
            or press{' '}
            <kbd className="bg-gray-100 text-gray-500 px-1.5 py-0.5 rounded font-mono text-[11px]">Ctrl+K</kbd>
            {' '}to search
          </p>
        </div>
      )}

      {paletteOpen && (
        <CommandPalette
          onClose={() => setPaletteOpen(false)}
          onSelectNetwork={handleSelectNetwork}
          onSelectDevice={handleSelectDevice}
        />
      )}

      {modal?.kind === 'addNetwork' && (
        <AddNetworkModal onClose={() => setModal(null)} />
      )}
      {modal?.kind === 'discover' && (
        <DiscoverModal
          networkPath={modal.networkPath}
          onClose={() => setModal(null)}
          onAddDevice={d => setModal({ kind: 'addDevice', discovered: d, networkPath: modal.networkPath })}
        />
      )}
      {modal?.kind === 'addDevice' && (
        <AddDeviceForm
          discovered={modal.discovered}
          networkPath={modal.networkPath}
          onClose={() => setModal(null)}
        />
      )}
      {modal?.kind === 'addVirtualDevice' && (
        <AddVirtualDeviceModal
          networkPath={modal.networkPath}
          onClose={() => setModal(null)}
        />
      )}
      {modal?.kind === 'addPoint' && (
        <AddPointModal
          devicePath={modal.devicePath}
          isVirtual={modal.isVirtual}
          onClose={() => setModal(null)}
        />
      )}
    </div>
  )
}
