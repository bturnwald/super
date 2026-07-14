import { useMemo, useState } from 'react'
import { AlertTriangle, Pause, Play, Trash2 } from 'lucide-react'
import { useDiagLogs, useDiagStatus } from '../api/network'
import { useAllPointEvents } from '../api/ws'
import { StatusDot } from '../lib/pointStatus'

function formatUptime(seconds: number): string {
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = Math.floor(seconds % 60)
  if (d > 0) return `${d}d ${h}h ${m}m`
  if (h > 0) return `${h}h ${m}m`
  if (m > 0) return `${m}m ${s}s`
  return `${s}s`
}

function formatClock(ts: string): string {
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return ts
  return d.toLocaleTimeString()
}

export default function Admin() {
  const { data: status } = useDiagStatus()
  const { data: logs } = useDiagLogs(500)
  const [filter, setFilter] = useState('')
  const [feedPaused, setFeedPaused] = useState(false)
  const [clearedBefore, setClearedBefore] = useState(0)
  const events = useAllPointEvents(200, feedPaused)
  const visibleEvents = useMemo(
    () => events.filter(ev => new Date(ev.ts).getTime() > clearedBefore),
    [events, clearedBefore],
  )

  const filteredLogs = useMemo(() => {
    if (!logs) return []
    if (!filter.trim()) return logs
    const needle = filter.toLowerCase()
    return logs.filter(l => l.line.toLowerCase().includes(needle))
  }, [logs, filter])

  const recoveredPanics = status?.recovered_panics ?? 0

  return (
    <div className="bg-gray-50 min-h-full">
      <div className="max-w-6xl mx-auto px-6 py-8 space-y-6">
        <div>
          <h1 className="text-xl font-bold text-gray-900">Admin</h1>
          <p className="text-sm text-gray-500 mt-1">
            Engine status, recent log output, and live point activity.
          </p>
        </div>

        {/* Status strip */}
        <div className="grid grid-cols-3 gap-4">
          <div className="bg-white rounded-lg border border-gray-200 px-5 py-4">
            <p className="text-xs text-gray-500">Uptime</p>
            <p className="text-lg font-semibold text-gray-900 mt-0.5">
              {status ? formatUptime(status.uptime_seconds) : '—'}
            </p>
          </div>
          <div className="bg-white rounded-lg border border-gray-200 px-5 py-4">
            <p className="text-xs text-gray-500">Goroutines</p>
            <p className="text-lg font-semibold text-gray-900 mt-0.5">
              {status?.goroutines ?? '—'}
            </p>
          </div>
          <div className={`rounded-lg border px-5 py-4 ${recoveredPanics > 0 ? 'bg-amber-50 border-amber-200' : 'bg-white border-gray-200'}`}>
            <p className="text-xs text-gray-500 flex items-center gap-1">
              {recoveredPanics > 0 && <AlertTriangle size={12} className="text-amber-500" />}
              Recovered Panics
            </p>
            <p className={`text-lg font-semibold mt-0.5 ${recoveredPanics > 0 ? 'text-amber-700' : 'text-gray-900'}`}>
              {recoveredPanics}
            </p>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-6">
          {/* System log */}
          <section>
            <div className="flex items-center justify-between mb-3">
              <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider">System Log</h2>
              <input
                value={filter}
                onChange={e => setFilter(e.target.value)}
                placeholder="Filter..."
                className="text-xs border border-gray-200 rounded-md px-2 py-1 w-40 focus:outline-none focus:ring-2 focus:ring-blue-300"
              />
            </div>
            <div className="bg-gray-900 rounded-lg border border-gray-200 h-[480px] overflow-y-auto px-3 py-2 font-mono text-[11px] leading-5">
              {filteredLogs.length === 0 && (
                <p className="text-gray-500 px-2 py-1">No log lines yet.</p>
              )}
              {filteredLogs.map(entry => (
                <div key={entry.seq} className="text-gray-300 whitespace-pre-wrap break-all">
                  <span className="text-gray-600">{formatClock(entry.time)} </span>
                  {entry.line}
                </div>
              ))}
            </div>
          </section>

          {/* Activity feed */}
          <section>
            <div className="flex items-center justify-between mb-3">
              <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider">Activity Feed</h2>
              <div className="flex items-center gap-1.5">
                <button
                  onClick={() => setFeedPaused(p => !p)}
                  title={feedPaused ? 'Resume' : 'Pause'}
                  className="flex items-center gap-1 text-xs text-gray-600 border border-gray-200 px-2 py-1 rounded-md hover:bg-gray-50"
                >
                  {feedPaused ? <Play size={11} /> : <Pause size={11} />}
                  {feedPaused ? 'Resume' : 'Pause'}
                </button>
                <button
                  onClick={() => setClearedBefore(Date.now())}
                  title="Clear"
                  className="flex items-center gap-1 text-xs text-gray-600 border border-gray-200 px-2 py-1 rounded-md hover:bg-gray-50"
                >
                  <Trash2 size={11} />
                  Clear
                </button>
              </div>
            </div>
            <div className="bg-white rounded-lg border border-gray-200 h-[480px] overflow-y-auto">
              {visibleEvents.length === 0 && (
                <p className="text-sm text-gray-400 px-4 py-3">No point activity yet.</p>
              )}
              {visibleEvents.map((ev, i) => (
                <div
                  key={`${ev.path}-${ev.ts}-${i}`}
                  className="px-4 py-2 border-b border-gray-100 flex items-center gap-2 text-xs"
                >
                  <StatusDot status={ev.status} />
                  <span className="text-gray-400 flex-shrink-0">{formatClock(ev.ts)}</span>
                  <span className="text-gray-700 truncate flex-1">{ev.path}</span>
                  <span className="text-gray-900 font-medium flex-shrink-0">{String(ev.value)}</span>
                </div>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
