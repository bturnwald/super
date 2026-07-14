import { createContext, useContext } from 'react'
import { Handle, Position } from '@xyflow/react'
import type { NodeProps } from '@xyflow/react'
import {
  getSlots, getCategory, hasConfigRow,
  HEADER_H, CONFIG_H, SLOT_H, PAD_V, NODE_W,
  handleTop,
} from './nodeConfig'
import { StatusDot } from '../../lib/pointStatus'

export const NodeDeleteCtx = createContext<(id: string) => void>(() => {})

export interface SheetNodeData extends Record<string, unknown> {
  nodeType: string
  config?: Record<string, unknown>
  slotValues: Record<string, unknown>
  status?: number
}

function fmtVal(v: unknown): string {
  if (v === null || v === undefined) return '—'
  if (typeof v === 'number') return Number.isInteger(v) ? String(v) : v.toFixed(2)
  if (typeof v === 'boolean') return v ? 'True' : 'False'
  return String(v)
}

export default function SheetNode(props: NodeProps) {
  const { nodeType, config, slotValues, status } = props.data as SheetNodeData
  const selected = props.selected
  const onDelete = useContext(NodeDeleteCtx)
  const { inputs, outputs } = getSlots(nodeType)
  const cat = getCategory(nodeType)
  const hasConfig = hasConfigRow(nodeType)
  const isPointNode = nodeType === 'point'
  // Show display name if set (label), otherwise fall back to the raw path/key
  const configLabel = hasConfig
    ? isPointNode
      ? String(config?.name ?? '')
      : String(config?.label ?? config?.path ?? '')
    : ''

  const rows = Math.max(inputs.length, outputs.length, 1)
  const bodyH = PAD_V * 2 + rows * SLOT_H

  return (
    <div
      style={{ width: NODE_W }}
      className={`relative rounded-lg shadow-md border ${
        selected ? 'border-blue-400 ring-2 ring-blue-300' : 'border-gray-200'
      } bg-white text-[11px] font-mono`}
    >
      {/* Visual content — overflow-hidden here so rounded corners clip correctly
          but handles (rendered below) are NOT inside this div and won't be clipped */}
      <div className="rounded-lg overflow-hidden">
        {/* Header */}
        <div
          style={{ height: HEADER_H }}
          className={`flex items-center justify-between px-2.5 ${cat.headerBg} ${cat.headerText}`}
        >
          <span className="font-semibold tracking-wide flex items-center gap-1.5">
            {nodeType}
            {isPointNode && status !== undefined && <StatusDot status={status} />}
          </span>
          <span className="text-[10px] opacity-70 uppercase tracking-widest">{cat.label}</span>
        </div>

        {/* Config row (I/O nodes only) */}
        {hasConfig && (
          <div
            style={{ height: CONFIG_H }}
            className="flex items-center px-2.5 bg-gray-50 border-b border-gray-100 text-gray-500 truncate"
            title={String(isPointNode ? config?.name ?? '' : config?.path ?? '')}
          >
            {configLabel}
          </div>
        )}

        {/* Slot rows */}
        <div style={{ height: bodyH }} className="relative">
          {Array.from({ length: rows }).map((_, i) => {
            const inputSlot = inputs[i]
            const outputSlot = outputs[i]
            return (
              <div
                key={i}
                style={{ height: SLOT_H, top: PAD_V + i * SLOT_H }}
                className="absolute inset-x-0 flex items-center"
              >
                <div className="flex items-center gap-1 pl-3 w-1/2">
                  {inputSlot && (
                    <>
                      <span className="text-gray-400">{inputSlot}</span>
                      <span className="text-blue-500 ml-auto pr-1">
                        {fmtVal(slotValues[inputSlot])}
                      </span>
                    </>
                  )}
                </div>
                <div className="flex items-center gap-1 pr-3 w-1/2 justify-end">
                  {outputSlot && (
                    <>
                      <span className="text-green-600 pl-1">
                        {fmtVal(slotValues[outputSlot])}
                      </span>
                      <span className="text-gray-400">{outputSlot}</span>
                    </>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      </div>

      {/* Input handles — outside overflow-hidden, positioned relative to outer div */}
      {inputs.map((slot, i) => (
        <Handle
          key={slot}
          type="target"
          position={Position.Left}
          id={slot}
          style={{
            top: handleTop(i, nodeType),
            left: -5,
            width: 10,
            height: 10,
            background: '#60a5fa',
            border: '2px solid #fff',
          }}
        />
      ))}

      {/* Output handles */}
      {outputs.map((slot, i) => (
        <Handle
          key={slot}
          type="source"
          position={Position.Right}
          id={slot}
          style={{
            top: handleTop(i, nodeType),
            right: -5,
            width: 10,
            height: 10,
            background: '#4ade80',
            border: '2px solid #fff',
          }}
        />
      ))}

      {/* Delete button — visible when selected */}
      {selected && (
        <button
          className="nodrag nopan absolute flex items-center justify-center w-4 h-4 rounded-full bg-white border border-red-300 text-red-400 text-[11px] hover:bg-red-50 shadow-sm"
          style={{ top: -8, right: -8 }}
          onMouseDown={e => { e.stopPropagation(); onDelete(props.id) }}
        >×</button>
      )}
    </div>
  )
}
