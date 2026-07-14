// Status bits — keep in sync with internal/model/value.go's StatusFlag.
export const STATUS_FAULT = 1 << 1
export const STATUS_OVERRIDE = 1 << 3

export function statusColor(status: number): { color: string; label: string } {
  if (status & STATUS_FAULT) return { color: 'bg-red-400', label: 'Fault' }
  if (status & STATUS_OVERRIDE) return { color: 'bg-purple-400', label: 'Overridden' }
  return { color: 'bg-emerald-400', label: 'OK' }
}

export function StatusDot({ status, className = '' }: { status: number; className?: string }) {
  const { color, label } = statusColor(status)
  return <span className={`inline-block w-2 h-2 rounded-full flex-shrink-0 ${color} ${className}`} title={label} />
}
