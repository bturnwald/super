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
  Save, X, Check, AlertTriangle,
} from 'lucide-react'
import { useSheet, useUpdateSheet, type SheetDetail } from '../api/sheets'
import { useSheetSlots } from '../api/ws'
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

// ---- Configure Node Modal (for point_read / point_write) ----

interface ConfigModalProps {
  type: string
  initialConfig?: Record<string, unknown>
  onConfirm: (config: Record<string, unknown>) => void
  onCancel: () => void
}

function ConfigModal({ type, initialConfig, onConfirm, onCancel }: ConfigModalProps) {
  const [path, setPath] = useState((initialConfig?.path as string) ?? '')
  const [periodMs, setPeriodMs] = useState(String((initialConfig?.period_ms as number) ?? (type === 'bool_toggle' ? 2000 : 10000)))
  const [amplitude, setAmplitude] = useState(String((initialConfig?.amplitude as number) ?? 1))
  const [offset, setOffset] = useState(String((initialConfig?.offset as number) ?? 0))

  const isIO = type === 'point_read' || type === 'point_write'
  const isSine = type === 'sine_wave'
  const isToggle = type === 'bool_toggle'
  const needsModal = isIO || isSine || isToggle

  useEffect(() => {
    if (!needsModal) onConfirm({})
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  if (!needsModal) return null

  function submit() {
    if (isIO) {
      if (!path) return
      onConfirm({ path })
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

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[400px]">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">{initialConfig ? 'Edit' : 'Configure'} {type}</p>
          <button onClick={onCancel} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>
        <div className="px-5 py-4 space-y-3">
          {isIO && (
            <label className="block">
              <span className="text-xs text-gray-500">Point Path</span>
              <input
                autoFocus
                className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
                value={path}
                onChange={e => setPath(e.target.value)}
                placeholder="/site/dev1/zone_temp"
                onKeyDown={e => { if (e.key === 'Enter' && path) submit() }}
              />
            </label>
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
            disabled={isIO && !path}
            onClick={submit}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            <Check size={13} /> Add
          </button>
        </div>
      </div>
    </div>
  )
}

// ---- Component ----

let nodeCounter = Date.now()
function nextId() { return `n${++nodeCounter}` }

export default function SheetEditor() {
  const { id = '' } = useParams<{ id: string }>()
  const [isDirty, setIsDirty] = useState(false)
  const { data, isLoading, error, dataUpdatedAt } = useSheet(id, false)
  const liveSlots = useSheetSlots(id)
  const { mutate: saveSheet, isPending: isSaving, error: saveError } = useUpdateSheet()

  const [nodes, setNodes, onNodesChange] = useNodesState<Node<SheetNodeData>>([])
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([])
  const initialized = useRef(false)

  // pendingAdd: type waiting for config modal before being placed
  const [pendingAdd, setPendingAdd] = useState<string | null>(null)
  // pendingEdit: node being re-configured
  const [pendingEdit, setPendingEdit] = useState<{ id: string; type: string; config: Record<string, unknown> } | null>(null)

  const handleEdgeDelete = useCallback((id: string) => {
    setEdges(eds => eds.filter(e => e.id !== id))
    setIsDirty(true)
  }, [setEdges])

  const handleNodeDelete = useCallback((nodeId: string) => {
    setNodes(prev => prev.filter(n => n.id !== nodeId))
    setEdges(prev => prev.filter(e => e.source !== nodeId && e.target !== nodeId))
    setIsDirty(true)
  }, [setNodes, setEdges])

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
    setIsDirty(true)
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
    if (!initialized.current || isDirty || Object.keys(liveSlots).length === 0) return
    setNodes(prev =>
      prev.map(n => ({
        ...n,
        data: { ...n.data, slotValues: liveSlots[n.id] ?? {} },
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
    setNodes(applyDagreLayout(rfNodes, rfEdges))
    setEdges(rfEdges)
    setIsDirty(false)
  }, [data, liveSlots, setNodes, setEdges])

  const onConnect = useCallback(
    (c: Connection) => {
      setEdges(eds => addEdge(makeEdge(c), eds))
      setIsDirty(true)
    },
    [setEdges],
  )

  function handleNodesChange(changes: Parameters<typeof onNodesChange>[0]) {
    onNodesChange(changes)
    const structural = changes.some(c => c.type === 'remove' || c.type === 'add')
    if (structural) setIsDirty(true)
  }

  function handleEdgesChange(changes: Parameters<typeof onEdgesChange>[0]) {
    onEdgesChange(changes)
    const structural = changes.some(c => c.type === 'remove' || c.type === 'add')
    if (structural) setIsDirty(true)
  }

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
    const id = nextId()
    const newNode: Node<SheetNodeData> = {
      id,
      type,
      position: { x: 100 + Math.random() * 200, y: 100 + Math.random() * 200 },
      data: { nodeType: type, config, slotValues: {} },
    }
    setNodes(prev => [...prev, newNode])
    setIsDirty(true)
    setPendingAdd(null)
  }

  function save() {
    if (!data) return
    const payload = {
      id,
      name: data.name,
      nodes: nodes.map(n => ({
        id: n.id,
        type: n.type ?? '',
        config: (n.data as SheetNodeData).config ?? null,
        x: n.position.x,
        y: n.position.y,
      })),
      links: edges
        .filter(e => e.sourceHandle && e.targetHandle)
        .map(e => ({
          from_node: e.source,
          from_slot: e.sourceHandle!,
          to_node: e.target,
          to_slot: e.targetHandle!,
        })),
    }
    saveSheet(payload, {
      onSuccess: () => {
        setIsDirty(false)
      },
    })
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
        {isDirty && (
          <span className="flex items-center gap-1 text-xs text-amber-600 bg-amber-50 px-2 py-0.5 rounded-full">
            <AlertTriangle size={11} /> Unsaved changes
          </span>
        )}

        <div className="ml-auto flex items-center gap-2">
          {!isDirty && (
            <span className="text-xs text-gray-400">
              {Object.keys(liveSlots).length > 0 ? 'Live · WS' : 'Connecting…'}
            </span>
          )}
          {saveError && (
            <span className="text-xs text-red-500 flex items-center gap-1">
              <AlertCircle size={11} /> {saveError.message}
            </span>
          )}
          <button
            onClick={resetLayout}
            className="flex items-center gap-1.5 text-xs text-gray-500 hover:text-gray-800 px-2 py-1 rounded hover:bg-gray-100 transition-colors"
            title="Re-run auto-layout"
          >
            <RefreshCw size={12} />
            Re-layout
          </button>
          <button
            onClick={save}
            disabled={!isDirty || isSaving}
            className="flex items-center gap-1.5 text-xs bg-blue-600 text-white px-3 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            {isSaving ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
            Save
          </button>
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
        <ConfigModal
          type={pendingEdit.type}
          initialConfig={pendingEdit.config}
          onConfirm={applyEdit}
          onCancel={() => setPendingEdit(null)}
        />
      )}
    </div>
  )
}
