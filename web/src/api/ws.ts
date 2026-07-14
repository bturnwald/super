import { useEffect, useRef, useState } from 'react'

export type SlotValues = Record<string, Record<string, unknown>>

export interface PointEvent {
  path: string
  value: unknown
  status: number
  ts: string
}

// useSheetSlots opens a WebSocket, subscribes to the given sheet, and returns
// live slot values pushed by the engine after every executor wave.
export function useSheetSlots(sheetId: string): SlotValues {
  const [slots, setSlots] = useState<SlotValues>({})
  const wsRef = useRef<WebSocket | null>(null)

  useEffect(() => {
    if (!sheetId) return

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${protocol}//${window.location.host}/ws`)
    wsRef.current = ws

    ws.onopen = () => {
      ws.send(JSON.stringify({ action: 'subscribe_sheet', path: sheetId }))
    }

    ws.onmessage = (ev: MessageEvent) => {
      try {
        const msg = JSON.parse(ev.data as string)
        if (msg.type === 'sheet_slots' && msg.sheet_id === sheetId) {
          setSlots(msg.slots as SlotValues)
        }
      } catch {
        // ignore malformed messages
      }
    }

    return () => {
      wsRef.current = null
      if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) {
        ws.close()
      }
    }
  }, [sheetId])

  return slots
}

// useAllPointEvents opens a WebSocket, subscribes to every point's value
// changes, and returns the most recent `limit` events (newest first) for a
// live activity feed. Pass paused=true to stop accumulating without closing
// the socket.
export function useAllPointEvents(limit = 200, paused = false): PointEvent[] {
  const [events, setEvents] = useState<PointEvent[]>([])
  const wsRef = useRef<WebSocket | null>(null)
  const pausedRef = useRef(paused)
  pausedRef.current = paused

  useEffect(() => {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${protocol}//${window.location.host}/ws`)
    wsRef.current = ws

    ws.onopen = () => {
      ws.send(JSON.stringify({ action: 'subscribe_all' }))
    }

    ws.onmessage = (ev: MessageEvent) => {
      if (pausedRef.current) return
      try {
        const msg = JSON.parse(ev.data as string)
        if (msg.type === 'value') {
          const next: PointEvent = { path: msg.path, value: msg.value, status: msg.status, ts: msg.ts }
          setEvents(prev => [next, ...prev].slice(0, limit))
        }
      } catch {
        // ignore malformed messages
      }
    }

    return () => {
      wsRef.current = null
      if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) {
        ws.close()
      }
    }
  }, [limit])

  return events
}
