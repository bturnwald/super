import { useEffect, useRef, useCallback, useState, createContext, useContext } from 'react'
import { useParams, Link } from 'react-router-dom'
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  useNodesState,
  useEdgesState,
  addEdge,
  BackgroundVariant,
  BaseEdge,
  EdgeLabelRenderer,
  getSmoothStepPath,
  type Node,
  type Edge,
  type EdgeProps,
  type Connection,
} from '@xyflow/react'
import Dagre from '@dagrejs/dagre'
import {
  ArrowLeft, Loader2, AlertCircle, RefreshCw,
  X, Check, Search,
} from 'lucide-react'
import { useSheet, useUpdateSheet, type SheetDetail } from '../api/sheets'
import { useSheetSlots } from '../api/ws'
import { usePoints, type PointSummary } from '../api/network'
import { nodeTypes } from '../components/nodes'
import type { SheetNodeData } from '../components/nodes/SheetNode'
import { NodeDeleteCtx } from '../components/nodes/SheetNode'
import { nodeHeight, NODE_W } from '../components/nodes/nodeConfig'

// ---- Deletable edge ----

const EdgeDeleteCtx = createContext<(id: string) => void>(() => {})

function DeletableEdge({ id, selected, style, sourceX, sourceY, sourcePosition, targetX, targetY, targetPosition }: EdgeProps) {
  const onDelete = useContext(EdgeDeleteCtx)
  const [edgePath, labelX, labelY] = getSmoothStepPath({ sourceX, sourceY, sourcePosition, targetX, targetY, targetPosition })
  return (
    <>
      <BaseEdge path={edgePath} style={style} />
      {selected && (
        <EdgeLabelRenderer>
          <button
            className="nodrag nopan absolute flex items-center justify-center w-5 h-5 rounded-full bg-white border border-red-300 text-red-400 text-[11px] hover:bg-red-50 shadow-sm"
            style={{ transform: `translate(-50%,-50%) translate(${labelX}px,${labelY}px)`, pointerEvents: 'all' }}
            onClick={() => onDelete(id)}
          >×</button>
        </EdgeLabelRenderer>
      )}
    </>
  )
}

const edgeTypes = { deletable: DeletableEdge }

// ---- Layout ----

function applyDagreLayout<T extends Node>(nodes: T[], edges: Edge[]): T[] {
  const g = new Dagre.graphlib.Graph()
  g.setDefaultEdgeLabel(() => ({}))
  g.setGraph({ rankdir: 'LR', nodesep: 60, ranksep: 90, marginx: 40, marginy: 40 })

  nodes.forEach(n => {
    const h = nodeHeight(n.type ?? '')
    g.setNode(n.id, { width: NODE_W, height: h })
  })
  edges.forEach(e => g.setEdge(e.source, e.target))

  Dagre.layout(g)

  return nodes.map(n => {
    const { x, y, height } = g.node(n.id)
    return { ...n, position: { x: x - NODE_W / 2, y: y - height / 2 } }
  })
}

// ---- Converters ----

function toRFNodes(sheet: SheetDetail): Node<SheetNodeData>[] {
  return (sheet.nodes ?? []).map(n => ({
    id: n.id,
    type: n.type,
    position: { x: n.x ?? 0, y: n.y ?? 0 },
    data: {
      nodeType: n.type,
      config: n.config,
      slotValues: sheet.slot_values?.[n.id] ?? {},
    },
  }))
}

function hasPositions(sheet: SheetDetail): boolean {
  return (sheet.nodes ?? []).some(n => (n.x ?? 0) !== 0 || (n.y ?? 0) !== 0)
}

function toRFEdges(sheet: SheetDetail): Edge[] {
  return (sheet.links ?? []).map(l => ({
    id: `${l.from_node}:${l.from_slot}->${l.to_node}:${l.to_slot}`,
    source: l.from_node,
    sourceHandle: l.from_slot,
    target: l.to_node,
    targetHandle: l.to_slot,
    type: 'deletable',
    style: { stroke: '#94a3b8', strokeWidth: 1.5 },
  }))
}

function makeEdge(c: Connection): Edge {
  return {
    id: `${c.source}:${c.sourceHandle}->${c.target}:${c.targetHandle}`,
    source: c.source ?? '',
    sourceHandle: c.sourceHandle ?? null,
    target: c.target ?? '',
    targetHandle: c.targetHandle ?? null,
    type: 'deletable',
    style: { stroke: '#94a3b8', strokeWidth: 1.5 },
  }
}

// ---- Node Palette ----

const PALETTE_GROUPS = [
  {
    label: 'Generators',
    color: 'text-orange-500',
    nodes: ['sine_wave', 'bool_toggle'],
  },
  {
    label: 'Math',
    color: 'text-sky-600',
    nodes: ['add', 'subtract', 'multiply', 'divide', 'clamp', 'abs', 'negate'],
  },
  {
    label: 'Logic',
    color: 'text-violet-600',
    nodes: ['and', 'or', 'not', 'compare', 'switch'],
  },
  {
    label: 'I/O',
    color: 'text-emerald-600',
    nodes: ['point_read', 'point_write'],
  },
]

interface PaletteProps {
  onAdd: (type: string) => void
}

function NodePalette({ onAdd }: PaletteProps) {
  return (
    <aside className="w-44 flex-shrink-0 border-r border-gray-200 bg-white flex flex-col overflow-y-auto">
      <div className="px-3 py-2.5 border-b border-gray-100">
        <p className="text-[10px] font-semibold text-gray-400 uppercase tracking-wider">Nodes</p>
      </div>
      {PALETTE_GROUPS.map(g => (
        <div key={g.label} className="border-b border-gray-100">
          <p className={`px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider ${g.color}`}>
            {g.label}
          </p>
          {g.nodes.map(type => (
            <button
              key={type}
              onClick={() => onAdd(type)}
              className="w-full text-left px-3 py-1.5 text-xs text-gray-700 hover:bg-gray-50 font-mono transition-colors"
            >
              {type}
            </button>
          ))}
        </div>
      ))}
    </aside>
  )
}

// ---- Point Picker (for point_read / point_write config) ----

interface PointPickerProps {
  selected: PointSummary | null
  onSelect: (pt: PointSummary) => void
}

function PointPicker({ selected, onSelect }: PointPickerProps) {
  const { data: points, isLoading } = usePoints()
  const [query, setQuery] = useState('')

  const filtered = (points ?? []).filter(pt => {
    const q = query.toLowerCase()
    return !q || pt.name.toLowerCase().includes(q) || pt.path.toLowerCase().includes(q)
  })

  return (
    <div className="flex flex-col gap-2">
      <div className="relative">
        <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400 pointer-events-none" />
        <input
          autoFocus
          className="w-full border border-gray-200 rounded-md pl-7 pr-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          placeholder="Search points by name…"
          value={query}
          onChange={e => setQuery(e.target.value)}
        />
      </div>
      <div className="border border-gray-200 rounded-md overflow-hidden max-h-52 overflow-y-auto">
        {isLoading && (
          <div className="flex items-center gap-2 text-gray-400 text-xs px-3 py-4 justify-center">
            <Loader2 size={12} className="animate-spin" /> Loading points…
          </div>
        )}
        {!isLoading && filtered.length === 0 && (
          <p className="text-xs text-gray-400 text-center py-4">
            {points?.length === 0 ? 'No points configured yet' : 'No matches'}
          </p>
        )}
        {filtered.map(pt => (
          <button
            key={pt.path}
            type="button"
            onClick={() => onSelect(pt)}
            className={`w-full text-left px-3 py-2 text-xs border-b border-gray-50 last:border-0 transition-colors flex items-center justify-between gap-2 ${
              selected?.path === pt.path
                ? 'bg-blue-50 text-blue-700'
                : 'hover:bg-gray-50 text-gray-700'
            }`}
          >
            <div className="min-w-0">
              <p className="font-medium truncate">{pt.name || pt.path}</p>
              <p className="text-[10px] text-gray-400 font-mono truncate">{pt.id}</p>
            </div>
            <span className="text-[10px] text-gray-400 uppercase flex-shrink-0">{pt.value_type}</span>
          </button>
        ))}
      </div>
    </div>
  )
}

// ---- Configure Node Modal ----

interface ConfigModalProps {
  type: string
  initialConfig?: Record<string, unknown>
  onConfirm: (config: Record<string, unknown>) => void
  onCancel: () => void
}

function ConfigModal({ type, initialConfig, onConfirm, onCancel }: ConfigModalProps) {
  const isIO = type === 'point_read' || type === 'point_write'
  const isSine = type === 'sine_wave'
  const isToggle = type === 'bool_toggle'
  const needsModal = isIO || isSine || isToggle

  // I/O state
  const [selectedPoint, setSelectedPoint] = useState<PointSummary | null>(null)

  // Generator state
  const [periodMs, setPeriodMs] = useState(String((initialConfig?.period_ms as number) ?? (type === 'bool_toggle' ? 2000 : 10000)))
  const [amplitude, setAmplitude] = useState(String((initialConfig?.amplitude as number) ?? 1))
  const [offset, setOffset] = useState(String((initialConfig?.offset as number) ?? 0))

  useEffect(() => {
    if (!needsModal) onConfirm({})
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  if (!needsModal) return null

  function submit() {
    if (isIO) {
      if (!selectedPoint) return
      onConfirm({ path: selectedPoint.path, label: selectedPoint.name || selectedPoint.path })
    } else if (isSine) {
      onConfirm({
        period_ms: parseFloat(periodMs) || 10000,
        amplitude: parseFloat(amplitude) || 1,
        offset: parseFloat(offset) || 0,
      })
    } else if (isToggle) {
      onConfirm({ period_ms: parseFloat(periodMs) || 2000 })
    }
  }

  const canSubmit = isIO ? !!selectedPoint : true

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[440px]">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">{initialConfig ? 'Edit' : 'Configure'} {type}</p>
          <button onClick={onCancel} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>
        <div className="px-5 py-4 space-y-3">
          {isIO && (
            <PointPicker selected={selectedPoint} onSelect={setSelectedPoint} />
          )}
          {(isSine || isToggle) && (
            <label className="block">
              <span className="text-xs text-gray-500">Period (ms)</span>
              <input
                autoFocus
                type="number" min="100"
                className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                value={periodMs}
                onChange={e => setPeriodMs(e.target.value)}
                onKeyDown={e => { if (e.key === 'Enter') submit() }}
              />
            </label>
          )}
          {isSine && (
            <div className="grid grid-cols-2 gap-3">
              <label className="block">
                <span className="text-xs text-gray-500">Amplitude</span>
                <input
                  type="number"
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                  value={amplitude}
                  onChange={e => setAmplitude(e.target.value)}
                />
              </label>
              <label className="block">
                <span className="text-xs text-gray-500">Offset</span>
                <input
                  type="number"
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                  value={offset}
                  onChange={e => setOffset(e.target.value)}
                />
              </label>
            </div>
          )}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button
            onClick={onCancel}
            className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors"
          >
            Cancel
          </button>
          <button
            disabled={!canSubmit}
            onClick={submit}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            <Check size={13} /> {initialConfig ? 'Update' : 'Add'}
          </button>
        </div>
      </div>
    </div>
  )
}

// ---- Edit Config Modal (pre-populates from existing config) ----

interface EditConfigModalProps {
  nodeId: string
  type: string
  config: Record<string, unknown>
  onConfirm: (config: Record<string, unknown>) => void
  onCancel: () => void
}

function EditConfigModal({ type, config, onConfirm, onCancel }: EditConfigModalProps) {
  const isIO = type === 'point_read' || type === 'point_write'
  const isSine = type === 'sine_wave'
  const isToggle = type === 'bool_toggle'

  const { data: points } = usePoints()
  const [selectedPoint, setSelectedPoint] = useState<PointSummary | null>(() => {
    if (!isIO || !config.path) return null
    return points?.find(p => p.path === config.path) ?? {
      id: String(config.path ?? ''),
      path: String(config.path ?? ''),
      name: String(config.label ?? config.path ?? ''),
      device_path: '',
      value_type: '',
      direction: '',
      scan_rate_ms: 0,
      value: null,
      status: 0,
      timestamp: '',
    } satisfies PointSummary
  })
  const [query, setQuery] = useState('')

  const [periodMs, setPeriodMs] = useState(String((config.period_ms as number) ?? (type === 'bool_toggle' ? 2000 : 10000)))
  const [amplitude, setAmplitude] = useState(String((config.amplitude as number) ?? 1))
  const [offset, setOffset] = useState(String((config.offset as number) ?? 0))

  const filtered = (points ?? []).filter(pt => {
    const q = query.toLowerCase()
    return !q || pt.name.toLowerCase().includes(q) || pt.path.toLowerCase().includes(q)
  })

  function submit() {
    if (isIO) {
      if (!selectedPoint) return
      onConfirm({ path: selectedPoint.path, label: selectedPoint.name || selectedPoint.path })
    } else if (isSine) {
      onConfirm({ period_ms: parseFloat(periodMs) || 10000, amplitude: parseFloat(amplitude) || 1, offset: parseFloat(offset) || 0 })
    } else if (isToggle) {
      onConfirm({ period_ms: parseFloat(periodMs) || 2000 })
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[440px]">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Edit {type}</p>
          <button onClick={onCancel} className="text-gray-400 hover:text-gray-700"><X size={16} /></button>
        </div>
        <div className="px-5 py-4 space-y-3">
          {isIO && (
            <div className="flex flex-col gap-2">
              <div className="relative">
                <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400 pointer-events-none" />
                <input
                  autoFocus
                  className="w-full border border-gray-200 rounded-md pl-7 pr-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                  placeholder="Search points by name…"
                  value={query}
                  onChange={e => setQuery(e.target.value)}
                />
              </div>
              <div className="border border-gray-200 rounded-md overflow-hidden max-h-52 overflow-y-auto">
                {filtered.length === 0 && (
                  <p className="text-xs text-gray-400 text-center py-4">No matches</p>
                )}
                {filtered.map(pt => (
                  <button
                    key={pt.path}
                    type="button"
                    onClick={() => setSelectedPoint(pt)}
                    className={`w-full text-left px-3 py-2 text-xs border-b border-gray-50 last:border-0 transition-colors flex items-center justify-between gap-2 ${
                      selectedPoint?.path === pt.path
                        ? 'bg-blue-50 text-blue-700'
                        : 'hover:bg-gray-50 text-gray-700'
                    }`}
                  >
                    <div className="min-w-0">
                      <p className="font-medium truncate">{pt.name || pt.path}</p>
                      <p className="text-[10px] text-gray-400 font-mono truncate">{pt.id}</p>
                    </div>
                    <span className="text-[10px] text-gray-400 uppercase flex-shrink-0">{pt.value_type}</span>
                  </button>
                ))}
              </div>
              {selectedPoint && (
                <p className="text-xs text-blue-600 font-medium">Selected: {selectedPoint.name || selectedPoint.path}</p>
              )}
            </div>
          )}
          {(isSine || isToggle) && (
            <label className="block">
              <span className="text-xs text-gray-500">Period (ms)</span>
              <input autoFocus type="number" min="100"
                className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                value={periodMs} onChange={e => setPeriodMs(e.target.value)}
                onKeyDown={e => { if (e.key === 'Enter') submit() }}
              />
            </label>
          )}
          {isSine && (
            <div className="grid grid-cols-2 gap-3">
              <label className="block">
                <span className="text-xs text-gray-500">Amplitude</span>
                <input type="number" className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                  value={amplitude} onChange={e => setAmplitude(e.target.value)} />
              </label>
              <label className="block">
                <span className="text-xs text-gray-500">Offset</span>
                <input type="number" className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-orange-300"
                  value={offset} onChange={e => setOffset(e.target.value)} />
              </label>
            </div>
          )}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button onClick={onCancel} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">Cancel</button>
          <button
            disabled={isIO && !selectedPoint}
            onClick={submit}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            <Check size={13} /> Update
          </button>
        </div>
      </div>
    </div>
  )
}

// ---- Component ----

let nodeCounter = Date.now()
function nextId() { return `n${++nodeCounter}` }

type SaveStatus = 'idle' | 'saving' | 'saved' | 'error'

export default function SheetEditor() {
  const { id = '' } = useParams<{ id: string }>()
  const { data, isLoading, error, dataUpdatedAt } = useSheet(id, false)
  const liveSlots = useSheetSlots(id)
  const { mutate: saveSheet, isPending: isSaving } = useUpdateSheet()

  const [nodes, setNodes, onNodesChange] = useNodesState<Node<SheetNodeData>>([])
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([])
  const initialized = useRef(false)

  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')

  // pendingAdd: type waiting for config modal before being placed
  const [pendingAdd, setPendingAdd] = useState<string | null>(null)
  // pendingEdit: node being re-configured
  const [pendingEdit, setPendingEdit] = useState<{ id: string; type: string; config: Record<string, unknown> } | null>(null)

  // ---- Auto-save ----
  // Use the "latest ref" pattern so the debounced callback always calls
  // the most recent version of save() without stale closure issues.
  const saveRef = useRef<() => void>(() => {})
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const nodesRef = useRef(nodes)
  const edgesRef = useRef(edges)

  useEffect(() => { nodesRef.current = nodes }, [nodes])
  useEffect(() => { edgesRef.current = edges }, [edges])

  saveRef.current = useCallback(() => {
    if (!data) return
    const payload = {
      id,
      name: data.name,
      nodes: nodesRef.current.map(n => ({
        id: n.id,
        type: n.type ?? '',
        config: (n.data as SheetNodeData).config ?? null,
        x: n.position.x,
        y: n.position.y,
      })),
      links: edgesRef.current
        .filter(e => e.sourceHandle && e.targetHandle)
        .map(e => ({
          from_node: e.source,
          from_slot: e.sourceHandle!,
          to_node: e.target,
          to_slot: e.targetHandle!,
        })),
    }
    setSaveStatus('saving')
    saveSheet(payload, {
      onSuccess: () => {
        setSaveStatus('saved')
        setTimeout(() => setSaveStatus('idle'), 1500)
      },
      onError: () => setSaveStatus('error'),
    })
  }, [data, id, saveSheet])

  function triggerAutoSave() {
    if (timerRef.current) clearTimeout(timerRef.current)
    timerRef.current = setTimeout(() => saveRef.current(), 600)
  }

  const handleEdgeDelete = useCallback((id: string) => {
    setEdges(eds => eds.filter(e => e.id !== id))
    triggerAutoSave()
  }, [setEdges]) // eslint-disable-line react-hooks/exhaustive-deps

  const handleNodeDelete = useCallback((nodeId: string) => {
    setNodes(prev => prev.filter(n => n.id !== nodeId))
    setEdges(prev => prev.filter(e => e.source !== nodeId && e.target !== nodeId))
    triggerAutoSave()
  }, [setNodes, setEdges]) // eslint-disable-line react-hooks/exhaustive-deps

  const onNodeDoubleClick = useCallback((_: React.MouseEvent, node: Node) => {
    const type = (node.data as SheetNodeData).nodeType
    if (['point_read', 'point_write', 'sine_wave', 'bool_toggle'].includes(type)) {
      setPendingEdit({ id: node.id, type, config: ((node.data as SheetNodeData).config ?? {}) as Record<string, unknown> })
    }
  }, [])

  function applyEdit(config: Record<string, unknown>) {
    if (!pendingEdit) return
    setNodes(prev => prev.map(n =>
      n.id === pendingEdit.id ? { ...n, data: { ...n.data, config } } : n
    ))
    triggerAutoSave()
    setPendingEdit(null)
  }

  // Initial load: restore saved positions or apply dagre if none exist.
  useEffect(() => {
    if (!data || initialized.current) return
    initialized.current = true
    const rfNodes = toRFNodes(data)
    const rfEdges = toRFEdges(data)
    setNodes(hasPositions(data) ? rfNodes : applyDagreLayout(rfNodes, rfEdges))
    setEdges(rfEdges)
  }, [dataUpdatedAt]) // eslint-disable-line react-hooks/exhaustive-deps

  // Live slot values: update node display whenever WS pushes a new wave snapshot.
  useEffect(() => {
    if (!initialized.current || Object.keys(liveSlots).length === 0) return
    setNodes(prev =>
      prev.map(n => ({
        ...n,
        data: { ...n.data, slotValues: liveSlots[n.id] ?? n.data.slotValues ?? {} },
      }))
    )
  }, [liveSlots]) // eslint-disable-line react-hooks/exhaustive-deps

  const resetLayout = useCallback(() => {
    if (!data) return
    const rfNodes = toRFNodes(data).map(n => ({
      ...n,
      data: { ...n.data, slotValues: liveSlots[n.id] ?? n.data.slotValues ?? {} },
    }))
    const rfEdges = toRFEdges(data)
    const laid = applyDagreLayout(rfNodes, rfEdges)
    setNodes(laid)
    setEdges(rfEdges)
    triggerAutoSave()
  }, [data, liveSlots, setNodes, setEdges]) // eslint-disable-line react-hooks/exhaustive-deps

  const onConnect = useCallback(
    (c: Connection) => {
      setEdges(eds => addEdge(makeEdge(c), eds))
      triggerAutoSave()
    },
    [setEdges], // eslint-disable-line react-hooks/exhaustive-deps
  )

  function handleNodesChange(changes: Parameters<typeof onNodesChange>[0]) {
    onNodesChange(changes)
    const structural = changes.some(c => c.type === 'remove' || c.type === 'add')
    if (structural) triggerAutoSave()
  }

  function handleEdgesChange(changes: Parameters<typeof onEdgesChange>[0]) {
    onEdgesChange(changes)
    const structural = changes.some(c => c.type === 'remove' || c.type === 'add')
    if (structural) triggerAutoSave()
  }

  // Save after drag completes (position changes are not structural so not caught above)
  const onNodeDragStop = useCallback(() => {
    triggerAutoSave()
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  function addNode(type: string) {
    const needsConfig = type === 'point_read' || type === 'point_write'
      || type === 'sine_wave' || type === 'bool_toggle'
    if (needsConfig) {
      setPendingAdd(type)
    } else {
      placeNode(type, {})
    }
  }

  function placeNode(type: string, config: Record<string, unknown>) {
    const nid = nextId()
    const newNode: Node<SheetNodeData> = {
      id: nid,
      type,
      position: { x: 100 + Math.random() * 200, y: 100 + Math.random() * 200 },
      data: { nodeType: type, config, slotValues: {} },
    }
    setNodes(prev => [...prev, newNode])
    triggerAutoSave()
    setPendingAdd(null)
  }

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 gap-2 text-sm">
        <Loader2 size={14} className="animate-spin" />
        Loading sheet…
      </div>
    )
  }

  if (error) {
    return (
      <div className="flex items-center justify-center h-full">
        <div className="text-center text-red-500">
          <AlertCircle size={32} className="mx-auto mb-2" />
          <p className="text-sm">{error.message}</p>
        </div>
      </div>
    )
  }

  return (
    <div className="flex flex-col h-full">
      {/* Toolbar */}
      <div className="flex items-center gap-3 px-4 py-2.5 bg-white border-b border-gray-200 flex-shrink-0">
        <Link
          to="/sheets"
          className="flex items-center gap-1.5 text-gray-400 hover:text-gray-700 text-sm transition-colors"
        >
          <ArrowLeft size={14} />
          Sheets
        </Link>
        <span className="text-gray-300">/</span>
        <span className="text-sm font-medium text-gray-800">{data?.name ?? id}</span>

        <div className="ml-auto flex items-center gap-2">
          {saveStatus === 'saving' && (
            <span className="text-xs text-gray-400 flex items-center gap-1">
              <Loader2 size={11} className="animate-spin" /> Saving…
            </span>
          )}
          {saveStatus === 'saved' && (
            <span className="text-xs text-emerald-600 flex items-center gap-1">
              <Check size={11} /> Saved
            </span>
          )}
          {saveStatus === 'error' && (
            <span className="text-xs text-red-500 flex items-center gap-1">
              <AlertCircle size={11} /> Save failed
            </span>
          )}
          {saveStatus === 'idle' && (
            <span className="text-xs text-gray-400">
              {Object.keys(liveSlots).length > 0 ? 'Live · WS' : 'Connecting…'}
            </span>
          )}
          {!isSaving && (
            <button
              onClick={resetLayout}
              className="flex items-center gap-1.5 text-xs text-gray-500 hover:text-gray-800 px-2 py-1 rounded hover:bg-gray-100 transition-colors"
              title="Re-run auto-layout"
            >
              <RefreshCw size={12} />
              Re-layout
            </button>
          )}
        </div>
      </div>

      {/* Body */}
      <div className="flex flex-1 overflow-hidden">
        <NodePalette onAdd={addNode} />

        {/* Canvas */}
        <div className="flex-1">
          <NodeDeleteCtx.Provider value={handleNodeDelete}>
          <EdgeDeleteCtx.Provider value={handleEdgeDelete}>
          <ReactFlow
            nodes={nodes}
            edges={edges}
            onNodesChange={handleNodesChange}
            onEdgesChange={handleEdgesChange}
            onConnect={onConnect}
            onNodeDragStop={onNodeDragStop}
            nodeTypes={nodeTypes}
            edgeTypes={edgeTypes}
            onNodeDoubleClick={onNodeDoubleClick}
            fitView
            fitViewOptions={{ padding: 0.3, maxZoom: 0.8 }}
            defaultViewport={{ x: 0, y: 0, zoom: 0.75 }}
            minZoom={0.2}
            maxZoom={2}
            deleteKeyCode="Delete"
            proOptions={{ hideAttribution: true }}
          >
            <Background variant={BackgroundVariant.Dots} gap={20} size={1} color="#e5e7eb" />
            <Controls showInteractive={false} />
            <MiniMap
              nodeColor={n => {
                const type = (n.data as SheetNodeData).nodeType
                if (['add','subtract','multiply','divide','clamp','abs','negate'].includes(type)) return '#0ea5e9'
                if (['and','or','not','compare','switch'].includes(type)) return '#7c3aed'
                if (['point_read','point_write'].includes(type)) return '#059669'
                if (['sine_wave','bool_toggle'].includes(type)) return '#f97316'
                return '#6b7280'
              }}
              maskColor="rgba(243,244,246,0.7)"
            />
          </ReactFlow>
          </EdgeDeleteCtx.Provider>
          </NodeDeleteCtx.Provider>
        </div>
      </div>

      {pendingAdd && (
        <ConfigModal
          type={pendingAdd}
          onConfirm={config => placeNode(pendingAdd, config)}
          onCancel={() => setPendingAdd(null)}
        />
      )}
      {pendingEdit && (
        <EditConfigModal
          nodeId={pendingEdit.id}
          type={pendingEdit.type}
          config={pendingEdit.config}
          onConfirm={applyEdit}
          onCancel={() => setPendingEdit(null)}
        />
      )}
    </div>
  )
}
