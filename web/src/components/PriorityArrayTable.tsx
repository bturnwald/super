import React, { useState } from 'react'
import { Loader2, AlertCircle } from 'lucide-react'
import { usePriorityArray, useOverridePoint, useReleasePoint } from '../api/network'

function fmtVal(v: unknown): string {
  if (v === null || v === undefined) return '—'
  if (typeof v === 'number') return Number.isInteger(v) ? String(v) : v.toFixed(3)
  if (typeof v === 'boolean') return v ? 'true' : 'false'
  return String(v)
}

const PRIORITY_LABELS: Record<number, string> = {
  1: 'Manual-Life Safety', 2: 'Auto-Life Safety', 3: 'Available', 4: 'Available',
  5: 'Critical Equip Ctrl', 6: 'Min On/Off', 7: 'Available', 8: 'Manual Operator',
  9: 'Available', 10: 'Available', 11: 'Available', 12: 'Available',
  13: 'Available', 14: 'Available', 15: 'Available', 16: 'Scheduling',
}

export interface PriorityArrayTableProps {
  pointPath: string
  valueType: string
}

// Full 16-slot BACnet priority array — the "advanced" view reachable from a
// point's properties page. Lets you write or release at any individual
// priority, not just the Set/Override/Emergency shortcuts in the command menu.
export function PriorityArrayTable({ pointPath, valueType }: PriorityArrayTableProps) {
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
    override({ path: pointPath, value: parsed, priority: overridePriority }, { onSuccess: () => setOverrideValue('') })
  }

  function handleRelease(priority: number) {
    setReleasingPriority(priority)
    release({ path: pointPath, priority }, { onSettled: () => setReleasingPriority(null) })
  }

  return (
    <div className="border border-gray-200 rounded-md overflow-hidden">
      {isLoading && (
        <div className="flex items-center justify-center gap-1.5 py-4 text-gray-400 text-xs">
          <Loader2 size={11} className="animate-spin" /> Reading…
        </div>
      )}
      {error && (
        <div className="flex items-center gap-1.5 text-red-500 px-3 py-2 text-xs">
          <AlertCircle size={11} /> {error.message}
        </div>
      )}
      {data && (
        <>
          <div className="max-h-44 overflow-y-auto divide-y divide-gray-50">
            {data.slots.map(slot => (
              <div key={slot.priority} className={`flex items-center gap-2 px-3 py-1 ${slot.active ? 'bg-amber-50' : ''}`}>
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
                    {releasingPriority === slot.priority ? <Loader2 size={9} className="animate-spin" /> : 'Release'}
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

          <form onSubmit={handleOverride} className="flex items-center gap-2 px-3 py-2 border-t border-gray-100 bg-gray-50/50">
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
              Write
            </button>
          </form>
        </>
      )}
    </div>
  )
}
