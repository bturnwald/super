import React, { useState } from 'react'
import { Check, Loader2, AlertTriangle, X, Download } from 'lucide-react'
import {
  useProject, useUpdateProject, useResetProject, useNetworks, useDevices,
  useAutoRestart, useSetAutoRestart,
} from '../api/network'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'

export default function Settings() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { data: project } = useProject()
  const { data: networks } = useNetworks()
  const { data: devices } = useDevices()
  const { data: autoRestart } = useAutoRestart()

  const { mutate: updateProject, isPending: savePending, isSuccess: saveSuccess } = useUpdateProject()
  const { mutate: resetProject, isPending: resetPending } = useResetProject()
  const { mutate: setAutoRestart, isPending: autoRestartPending } = useSetAutoRestart()

  const [name, setName] = useState('')
  const [initialised, setInitialised] = useState(false)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [confirmText, setConfirmText] = useState('')

  // Populate form once project loads.
  if (project && !initialised) {
    setName(project.name)
    setInitialised(true)
  }

  // Reset when project.name changes externally.
  const [lastProjectName, setLastProjectName] = useState('')
  if (project?.name && project.name !== lastProjectName) {
    setLastProjectName(project.name)
    setName(project.name)
  }

  function handleSave(e: React.FormEvent) {
    e.preventDefault()
    if (name.trim()) updateProject(name.trim())
  }

  function handleReset() {
    if (confirmText !== 'RESET') return
    resetProject(undefined, {
      onSuccess: () => {
        setConfirmOpen(false)
        setConfirmText('')
        navigate('/network')
      },
    })
  }

  function handleExport() {
    if (!networks || !devices) return
    const payload = {
      name: project?.name ?? '',
      networks: networks.map(n => ({
        id: n.id,
        path: n.path,
        name: n.name,
        desc: n.desc ?? '',
        protocol: n.protocol,
        props: n.props,
        devices: devices
          .filter(d => d.network_path === n.path)
          .map(d => ({ id: d.id, path: d.path, name: d.name, desc: d.desc ?? '', props: d.props, points: [] })),
      })),
    }
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${(project?.name ?? 'project').replace(/\s+/g, '-').toLowerCase()}.json`
    a.click()
    URL.revokeObjectURL(url)
    void qc
  }

  return (
    <div className="bg-gray-50 min-h-full">
      <div className="max-w-2xl mx-auto px-6 py-8 space-y-8">
        <div>
          <h1 className="text-xl font-bold text-gray-900">Settings</h1>
          <p className="text-sm text-gray-500 mt-1">Project configuration and maintenance.</p>
        </div>

        {/* Project section */}
        <section>
          <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Project</h2>
          <div className="bg-white rounded-lg border border-gray-200 overflow-hidden">
            <form onSubmit={handleSave} className="px-5 py-4 space-y-3">
              <label className="block">
                <span className="text-xs text-gray-500">Project Name</span>
                <input
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
                  value={name}
                  onChange={e => setName(e.target.value)}
                  required
                  placeholder="My BAS System"
                />
              </label>
              <div className="flex items-center gap-3">
                <button
                  type="submit"
                  disabled={savePending || !name.trim()}
                  className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
                >
                  {savePending ? <Loader2 size={13} className="animate-spin" /> : <Check size={13} />}
                  Save
                </button>
                {saveSuccess && (
                  <span className="text-xs text-emerald-600 flex items-center gap-1">
                    <Check size={12} /> Saved
                  </span>
                )}
              </div>
            </form>

            {project && (
              <div className="px-5 py-3 bg-gray-50 border-t border-gray-100 grid grid-cols-3 gap-4 text-center">
                <div>
                  <p className="text-lg font-semibold text-gray-900">{project.network_count}</p>
                  <p className="text-xs text-gray-500">Networks</p>
                </div>
                <div>
                  <p className="text-lg font-semibold text-gray-900">{project.device_count}</p>
                  <p className="text-xs text-gray-500">Devices</p>
                </div>
                <div>
                  <p className="text-lg font-semibold text-gray-900">{project.point_count}</p>
                  <p className="text-xs text-gray-500">Points</p>
                </div>
              </div>
            )}
          </div>
        </section>

        {/* Backup section */}
        <section>
          <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Backup</h2>
          <div className="bg-white rounded-lg border border-gray-200">
            <div className="px-5 py-4 flex items-center justify-between">
              <div>
                <p className="text-sm font-medium text-gray-900">Export project JSON</p>
                <p className="text-xs text-gray-500 mt-0.5">
                  Download a snapshot of all networks, devices, and point definitions.
                </p>
              </div>
              <button
                onClick={handleExport}
                className="flex-shrink-0 ml-4 flex items-center gap-1.5 text-sm text-gray-700 border border-gray-200 px-4 py-1.5 rounded-md hover:bg-gray-50 transition-colors"
              >
                <Download size={13} />
                Export
              </button>
            </div>
          </div>
        </section>

        {/* Reliability section */}
        <section>
          <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Reliability</h2>
          <div className="bg-white rounded-lg border border-gray-200">
            <div className="px-5 py-4 flex items-center justify-between">
              <div>
                <p className="text-sm font-medium text-gray-900">Restart automatically after a crash</p>
                <p className="text-xs text-gray-500 mt-0.5">
                  Lets Windows restart the supervisor service if it crashes unexpectedly,
                  so it keeps running unattended. Recommended for production deployments.
                </p>
              </div>
              <button
                type="button"
                role="switch"
                aria-checked={autoRestart?.enabled ?? true}
                disabled={autoRestartPending}
                onClick={() => setAutoRestart(!(autoRestart?.enabled ?? true))}
                className={`relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors disabled:opacity-50 ${(autoRestart?.enabled ?? true) ? 'bg-blue-600' : 'bg-gray-200'}`}
              >
                <span className={`pointer-events-none inline-block h-4 w-4 rounded-full bg-white shadow ring-0 transition-transform ${(autoRestart?.enabled ?? true) ? 'translate-x-4' : 'translate-x-0'}`} />
              </button>
            </div>
          </div>
        </section>

        {/* Danger zone */}
        <section>
          <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Danger Zone</h2>
          <div className="bg-white rounded-lg border border-red-200">
            <div className="px-5 py-4 flex items-center justify-between">
              <div>
                <p className="text-sm font-medium text-gray-900">Reset to blank project</p>
                <p className="text-xs text-gray-500 mt-0.5">
                  Permanently deletes all networks, devices, points, wire sheets, and history.
                  The project name is kept. This cannot be undone.
                </p>
              </div>
              <button
                onClick={() => setConfirmOpen(true)}
                className="flex-shrink-0 ml-4 flex items-center gap-1.5 text-sm text-red-600 bg-red-50 border border-red-200 px-4 py-1.5 rounded-md hover:bg-red-100 transition-colors"
              >
                <AlertTriangle size={13} />
                Reset
              </button>
            </div>
          </div>
        </section>
      </div>

      {/* Reset confirmation modal */}
      {confirmOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
          <div className="bg-white rounded-xl shadow-2xl w-[420px]">
            <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
              <div className="flex items-center gap-2 text-red-600">
                <AlertTriangle size={15} />
                <p className="font-semibold text-sm">Reset to blank project?</p>
              </div>
              <button
                onClick={() => { setConfirmOpen(false); setConfirmText('') }}
                className="text-gray-400 hover:text-gray-700"
              >
                <X size={16} />
              </button>
            </div>

            <div className="px-5 py-4 space-y-3">
              <p className="text-sm text-gray-600">
                This will permanently delete all networks, devices, points, wire sheets,
                and history.{' '}
                <strong className="text-gray-900">This cannot be undone.</strong>
              </p>
              <label className="block">
                <span className="text-xs text-gray-500">
                  Type <strong className="font-mono">RESET</strong> to confirm
                </span>
                <input
                  autoFocus
                  className="mt-1 w-full border border-red-200 rounded-md px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-red-300"
                  value={confirmText}
                  onChange={e => setConfirmText(e.target.value.toUpperCase())}
                  placeholder="RESET"
                />
              </label>
            </div>

            <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
              <button
                onClick={() => { setConfirmOpen(false); setConfirmText('') }}
                className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={handleReset}
                disabled={confirmText !== 'RESET' || resetPending}
                className="flex items-center gap-1.5 text-sm bg-red-600 text-white px-4 py-1.5 rounded-md hover:bg-red-700 disabled:opacity-50 transition-colors"
              >
                {resetPending ? <Loader2 size={13} className="animate-spin" /> : <AlertTriangle size={13} />}
                Reset Project
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
