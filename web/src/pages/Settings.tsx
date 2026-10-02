import React, { useState } from 'react'
import { Check, Loader2, AlertTriangle, X, Download, ShieldCheck, ShieldAlert, KeyRound } from 'lucide-react'
import {
  useProject, useUpdateProject, useResetProject, useNetworks, useDevices,
  useAutoRestart, useSetAutoRestart, useLicense, useActivate,
} from '../api/network'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { useChangeOwnPassword, useMe } from '../api/auth'
import { MIN_PASSWORD_LENGTH } from '../api/users'

function ActivationSection() {
  const { data: lic, isLoading } = useLicense()
  const activate = useActivate()
  const [otp, setOtp] = useState('')
  const [done, setDone] = useState(false)

  function handleActivate(e: React.FormEvent) {
    e.preventDefault()
    activate.mutate({ otp_code: otp.replace(/\s/g, '').toUpperCase() }, {
      onSuccess: () => { setDone(true); setOtp('') },
    })
  }

  if (isLoading) return null

  return (
    <section>
      <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Activation</h2>
      <div className="bg-white rounded-lg border border-gray-200 overflow-hidden">
        {lic?.licensed ? (
          <div className="px-5 py-4 flex items-start gap-3">
            <ShieldCheck size={16} className="text-emerald-500 mt-0.5 flex-shrink-0" />
            <div>
              <p className="text-sm font-medium text-gray-900">Runtime activated</p>
              <p className="text-xs text-gray-500 mt-0.5">
                Instance <span className="font-mono">{lic.instance_id}</span>
                {lic.integrator_id && <> · Integrator <span className="font-mono">{lic.integrator_id}</span></>}
              </p>
            </div>
          </div>
        ) : (
          <>
            <div className="px-5 py-4 flex items-start gap-3 border-b border-gray-100">
              <ShieldAlert size={16} className="text-amber-500 mt-0.5 flex-shrink-0" />
              <div>
                <p className="text-sm font-medium text-gray-900">Activation required</p>
                <p className="text-xs text-gray-500 mt-0.5">
                  Enter the one-time code generated in the Stratum cloud console. Network creation is
                  locked until this runtime is activated.
                </p>
              </div>
            </div>
            <form onSubmit={handleActivate} className="px-5 py-4 space-y-3">
              <label className="block">
                <span className="text-xs text-gray-500">Activation code</span>
                <input
                  className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm font-mono tracking-widest uppercase focus:outline-none focus:ring-2 focus:ring-blue-300"
                  value={otp}
                  onChange={e => setOtp(e.target.value)}
                  placeholder="XXXX-XXXX"
                  required
                  maxLength={20}
                  autoComplete="off"
                  spellCheck={false}
                />
              </label>
              {activate.isError && (
                <p className="text-xs text-red-600 flex items-center gap-1">
                  <AlertTriangle size={12} />
                  {activate.error instanceof Error ? activate.error.message : 'Activation failed'}
                </p>
              )}
              {done && (
                <p className="text-xs text-emerald-600 flex items-center gap-1">
                  <Check size={12} /> Activated successfully
                </p>
              )}
              <button
                type="submit"
                disabled={activate.isPending || !otp.trim()}
                className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
              >
                {activate.isPending ? <Loader2 size={13} className="animate-spin" /> : <ShieldCheck size={13} />}
                Activate
              </button>
            </form>
          </>
        )}
      </div>
    </section>
  )
}

// Only shown for a session this supervisor issued. A Stratum cloud account's
// password lives in the cloud, and offering to change it here would either lie
// or quietly create a second credential for the same person.
function LocalPasswordSection() {
  const { data: me } = useMe()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const change = useChangeOwnPassword()

  if (me?.source !== 'local') return null

  const mismatch = confirm.length > 0 && next !== confirm
  const ready = current !== '' && next.length >= MIN_PASSWORD_LENGTH && next === confirm

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!ready) return
    // On success the hook clears the session: changing the password bumps the
    // account's token version, which ends every session including this one.
    change.mutate({ current_password: current, new_password: next })
  }

  return (
    <section>
      <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-3">Your password</h2>
      <div className="bg-white rounded-lg border border-gray-200 overflow-hidden">
        <div className="px-5 py-3 border-b border-gray-100 flex items-start gap-2.5">
          <KeyRound size={15} className="text-gray-400 mt-0.5 flex-shrink-0" />
          <p className="text-xs text-gray-500">
            You are signed in with <span className="font-medium text-gray-900">{me.email}</span>, an account
            stored on this supervisor. Changing the password signs you out everywhere, including here.
          </p>
        </div>
        <form onSubmit={handleSubmit} className="px-5 py-4 space-y-3">
          <label className="block">
            <span className="text-xs text-gray-500">Current password</span>
            <input
              type="password" required autoComplete="current-password"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={current} onChange={e => setCurrent(e.target.value)}
            />
          </label>
          <label className="block">
            <span className="text-xs text-gray-500">New password</span>
            <input
              type="password" required autoComplete="new-password"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={next} onChange={e => setNext(e.target.value)}
            />
            <span className="text-[11px] text-gray-400 mt-1 block">
              At least {MIN_PASSWORD_LENGTH} characters.
            </span>
          </label>
          <label className="block">
            <span className="text-xs text-gray-500">Confirm new password</span>
            <input
              type="password" required autoComplete="new-password"
              className="mt-1 w-full border border-gray-200 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
              value={confirm} onChange={e => setConfirm(e.target.value)}
            />
            {mismatch && <span className="text-[11px] text-amber-600 mt-1 block">The two passwords do not match.</span>}
          </label>
          {change.isError && (
            <p className="text-xs text-red-600 flex items-center gap-1">
              <AlertTriangle size={12} />
              {change.error instanceof Error ? change.error.message : 'Could not change the password'}
            </p>
          )}
          <button
            type="submit"
            disabled={change.isPending || !ready}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-1.5 rounded-md hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {change.isPending ? <Loader2 size={13} className="animate-spin" /> : <KeyRound size={13} />}
            Change password
          </button>
        </form>
      </div>
    </section>
  )
}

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

        <ActivationSection />

        <LocalPasswordSection />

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
