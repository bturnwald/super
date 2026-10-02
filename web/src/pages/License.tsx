import { Copy } from 'lucide-react'
import { useLicense } from '../api/license'

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-xs font-medium text-gray-500 uppercase tracking-wider mb-1">{label}</p>
      <p className="text-sm text-gray-900 font-mono break-all">{value}</p>
    </div>
  )
}

export default function LicensePage() {
  const { data, isLoading, isError } = useLicense()

  function copyInstanceId() {
    if (data?.instance_id) navigator.clipboard.writeText(data.instance_id)
  }

  return (
    <div className="p-6 max-w-xl">
      <div className="mb-6">
        <h1 className="text-xl font-semibold text-gray-900">License</h1>
        <p className="text-sm text-gray-500 mt-1">Runtime license and instance identity information.</p>
      </div>

      {isLoading && (
        <div className="space-y-4">
          {[1, 2, 3, 4].map(i => (
            <div key={i} className="h-10 bg-gray-100 rounded animate-pulse" />
          ))}
        </div>
      )}

      {isError && (
        <div className="rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-700">
          Failed to load license information.
        </div>
      )}

      {data && (
        <div className="rounded-xl border border-gray-200 bg-white divide-y divide-gray-100">
          <div className="p-4">
            <p className="text-xs font-medium text-gray-500 uppercase tracking-wider mb-1">Instance ID</p>
            <div className="flex items-center gap-2">
              <p className="text-sm text-gray-900 font-mono break-all flex-1">{data.instance_id}</p>
              <button
                onClick={copyInstanceId}
                className="flex-shrink-0 p-1.5 rounded-md text-gray-400 hover:text-gray-700 hover:bg-gray-100 transition-colors"
                title="Copy instance ID"
              >
                <Copy size={14} />
              </button>
            </div>
          </div>

          <div className="p-4 space-y-4">
            <Field label="Integrator ID" value={data.integrator_id} />
            <Field
              label="Provisioned"
              value={new Date(data.provisioned_at).toLocaleString()}
            />
            <Field label="Platform version" value={data.platform_version || '—'} />
          </div>
        </div>
      )}
    </div>
  )
}
