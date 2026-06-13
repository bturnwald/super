import { useEffect, useRef, useState } from 'react'

export type SlotValues = Record<string, Record<string, unknown>>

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
