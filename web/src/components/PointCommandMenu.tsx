import { useState } from 'react'
import { Loader2 } from 'lucide-react'
import { usePriorityArray, useOverridePoint, useReleasePoint } from '../api/network'

export interface PointCommandMenuProps {
  pointPath: string
  valueType: string
  onClose: () => void
}

type Command = 'set' | 'override' | 'emergency'

const PRIORITY: Record<Command, number> = { emergency: 1, override: 8, set: 16 }
const LABEL: Record<Command, string> = { emergency: 'Emergency Override', override: 'Override', set: 'Set' }

function fmtVal(v: unknown): string {
  if (v === null || v === undefined) return '—'
  if (typeof v === 'number') return Number.isInteger(v) ? String(v) : v.toFixed(2)
  if (typeof v === 'boolean') return v ? 'true' : 'false'
  return String(v)
}

function parseValue(raw: string, valueType: string): unknown {
  if (valueType === 'float') return parseFloat(raw) || 0
  if (valueType === 'bool') return raw.toLowerCase() === 'true'
  return raw
}

// Niagara-style point command menu: instead of exposing the raw 16-slot
// priority array, offer three fixed-priority commands (Set=16, Override=8,
// Emergency=1) plus release actions for whichever of those are currently active.
export function PointCommandMenu({ pointPath, valueType, onClose }: PointCommandMenuProps) {
  const { data } = usePriorityArray(pointPath, true)
  const { mutate: override, isPending: overriding } = useOverridePoint()
  const { mutate: release, isPending: releasing } = useReleasePoint()
  const [pending, setPending] = useState<Command | null>(null)
  const [value, setValue] = useState('')

  const overrideActive = data?.slots.find(s => s.priority === 8)?.active ?? false
  const emergencyActive = data?.slots.find(s => s.priority === 1)?.active ?? false
  const current = data?.slots.find(s => s.active)
  const currentLabel = current
    ? current.priority === 1 ? 'Emergency' : current.priority === 8 ? 'Override' : current.priority === 16 ? 'Auto' : `P${current.priority}`
    : null

  function submit(cmd: Command) {
    override({ path: pointPath, value: parseValue(value, valueType), priority: PRIORITY[cmd] }, { onSuccess: onClose })
  }

  if (pending) {
    return (
      <div className="bg-white rounded-lg border border-gray-200 shadow-lg overflow-hidden text-xs w-56">
        <div className="px-3 py-2 border-b border-gray-100 bg-gray-50/80">
          <span className="text-[10px] font-semibold text-gray-600 uppercase tracking-wider">{LABEL[pending]}</span>
        </div>
        <form className="p-3 flex flex-col gap-2" onSubmit={e => { e.preventDefault(); submit(pending) }}>
          {valueType === 'bool' ? (
            <select
              autoFocus
              className="w-full border border-gray-200 rounded px-2 py-1.5 text-xs bg-white focus:outline-none focus:ring-1 focus:ring-blue-300"
              value={value}
              onChange={e => setValue(e.target.value)}
            >
              <option value="">Select…</option>
              <option value="true">true</option>
              <option value="false">false</option>
            </select>
          ) : (
            <input
              autoFocus
              className="w-full border border-gray-200 rounded px-2 py-1.5 text-xs font-mono focus:outline-none focus:ring-1 focus:ring-blue-300"
              placeholder="0.0"
              value={value}
              onChange={e => setValue(e.target.value)}
            />
          )}
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => setPending(null)} className="text-gray-500 hover:text-gray-800 px-2 py-1">Cancel</button>
            <button type="submit" disabled={overriding} className="flex items-center gap-1 bg-blue-600 text-white px-3 py-1 rounded hover:bg-blue-700 disabled:opacity-50">
              {overriding && <Loader2 size={10} className="animate-spin" />} Confirm
            </button>
          </div>
        </form>
      </div>
    )
  }

  return (
    <div className="bg-white rounded-lg border border-gray-200 shadow-lg overflow-hidden text-xs w-52">
      {current && (
        <div className="px-3 py-1.5 border-b border-gray-100 bg-gray-50/80 text-[10px] text-gray-500">
          Current: <span className="font-mono font-semibold text-gray-700">{fmtVal(current.value)}</span> · {currentLabel}
        </div>
      )}
      <div className="py-1">
        <button onClick={() => { setValue(''); setPending('set') }} className="w-full text-left px-3 py-1.5 hover:bg-gray-50 text-gray-700">Set…</button>
        <button onClick={() => { setValue(''); setPending('override') }} className="w-full text-left px-3 py-1.5 hover:bg-gray-50 text-gray-700">Override…</button>
        <button onClick={() => { setValue(''); setPending('emergency') }} className="w-full text-left px-3 py-1.5 hover:bg-gray-50 text-red-600">Emergency Override…</button>
        {(overrideActive || emergencyActive) && <div className="border-t border-gray-100 my-1" />}
        {overrideActive && (
          <button
            onClick={() => release({ path: pointPath, priority: 8 }, { onSuccess: onClose })}
            disabled={releasing}
            className="w-full text-left px-3 py-1.5 hover:bg-gray-50 text-gray-500 disabled:opacity-50"
          >
            Release Override
          </button>
        )}
        {emergencyActive && (
          <button
            onClick={() => release({ path: pointPath, priority: 1 }, { onSuccess: onClose })}
            disabled={releasing}
            className="w-full text-left px-3 py-1.5 hover:bg-gray-50 text-gray-500 disabled:opacity-50"
          >
            Release Emergency
          </button>
        )}
      </div>
    </div>
  )
}
