import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { GitBranch, ChevronRight, Loader2, AlertCircle, Plus, Trash2, X, Check } from 'lucide-react'
import { useSheets, useAddSheet, useDeleteSheet } from '../api/sheets'

function NewSheetModal({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState('')
  const navigate = useNavigate()
  const { mutate, isPending, error } = useAddSheet()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) return
    const id = `sheet-${Date.now()}`
    mutate({ id, name: trimmed }, {
      onSuccess: () => {
        onClose()
        navigate(`/sheets/${id}`)
      },
    })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[360px] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">New Wire Sheet</p>
          <button type="button" onClick={onClose} className="text-gray-400 hover:text-gray-700">
            <X size={16} />
          </button>
        </div>
        <div className="px-5 py-4 space-y-3">
          <label className="block">
            <span className="text-xs text-gray-500">Name</span>
            <input
              autoFocus
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={name}
              onChange={e => setName(e.target.value)}
              required
              placeholder="AHU-1 Control Logic"
            />
          </label>
          {error && (
            <p className="text-xs text-red-500 flex items-center gap-1">
              <AlertCircle size={12} /> {error.message}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button type="button" onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
            Cancel
          </button>
          <button type="submit" disabled={isPending} className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors">
            {isPending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
            Create
          </button>
        </div>
      </form>
    </div>
  )
}

export default function SheetList() {
  const { data: sheets, isLoading, error } = useSheets()
  const { mutate: deleteSheet } = useDeleteSheet()
  const [showNew, setShowNew] = useState(false)

  return (
    <div className="p-8 max-w-3xl">
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-xl font-semibold text-gray-900">Wire Sheets</h1>
          <p className="text-sm text-gray-500 mt-0.5">Dataflow programs running on the engine</p>
        </div>
        <button
          onClick={() => setShowNew(true)}
          className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-2 rounded-md hover:bg-blue-700 transition-colors"
        >
          <Plus size={14} /> New Sheet
        </button>
      </div>

      {isLoading && (
        <div className="flex items-center gap-2 text-gray-400 text-sm">
          <Loader2 size={14} className="animate-spin" /> Loading…
        </div>
      )}

      {error && (
        <div className="flex items-center gap-2 text-red-500 text-sm">
          <AlertCircle size={14} /> {error.message}
        </div>
      )}

      {sheets && sheets.length === 0 && (
        <div className="border-2 border-dashed border-gray-200 rounded-lg p-12 text-center">
          <GitBranch size={32} className="mx-auto text-gray-300 mb-3" />
          <p className="text-gray-500 text-sm">No wire sheets yet</p>
          <p className="text-gray-400 text-xs mt-1 mb-4">Create one to start building dataflow logic</p>
          <button
            onClick={() => setShowNew(true)}
            className="inline-flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-2 rounded-md hover:bg-blue-700 transition-colors"
          >
            <Plus size={14} /> New Sheet
          </button>
        </div>
      )}

      {sheets && sheets.length > 0 && (
        <ul className="space-y-2">
          {sheets.map(s => (
            <li key={s.id} className="group relative">
              <Link
                to={`/sheets/${s.id}`}
                className="flex items-center gap-3 p-4 bg-white rounded-lg border border-gray-200 hover:border-blue-300 hover:shadow-sm transition-all"
              >
                <div className="p-2 bg-gray-100 rounded-md group-hover:bg-blue-50 transition-colors">
                  <GitBranch size={16} className="text-gray-500 group-hover:text-blue-500" />
                </div>
                <div className="flex-1 min-w-0">
                  <p className="text-sm font-medium text-gray-900 truncate">{s.name}</p>
                  <p className="text-xs text-gray-400 font-mono">{s.id}</p>
                </div>
                <ChevronRight size={16} className="text-gray-300 group-hover:text-gray-400 flex-shrink-0" />
              </Link>
              <button
                onClick={e => {
                  e.preventDefault()
                  if (confirm(`Delete "${s.name}"?`)) deleteSheet(s.id)
                }}
                className="absolute right-12 top-1/2 -translate-y-1/2 opacity-0 group-hover:opacity-100 text-red-400 hover:text-red-600 transition-opacity p-1"
              >
                <Trash2 size={14} />
              </button>
            </li>
          ))}
        </ul>
      )}

      {showNew && <NewSheetModal onClose={() => setShowNew(false)} />}
    </div>
  )
}
