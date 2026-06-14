import React, { useState } from 'react'
import { Radio, ChevronRight, Loader2 } from 'lucide-react'
import { useUpdateProject, useAddNetwork } from '../api/network'
import { useQueryClient } from '@tanstack/react-query'

type SeedChoice = 'bacnet-ip' | 'virtual' | 'none'

const SEED_OPTIONS: { id: SeedChoice; label: string; desc: string }[] = [
  { id: 'bacnet-ip', label: 'BACnet/IP',     desc: 'For field controllers, I/O modules, and BAS equipment' },
  { id: 'virtual',  label: 'Virtual Points', desc: 'In-memory points for testing and logic — no hardware needed' },
  { id: 'none',     label: 'Skip for now',   desc: 'Add networks manually from the Network page' },
]

export default function Setup() {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [seed, setSeed] = useState<SeedChoice>('bacnet-ip')
  const [port, setPort] = useState('47808')
  const [submitted, setSubmitted] = useState(false)

  const { mutateAsync: updateProject, error: nameError } = useUpdateProject()
  const { mutateAsync: addNetwork } = useAddNetwork()

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    setSubmitted(true)
    try {
      await updateProject(name.trim())
      if (seed === 'bacnet-ip') {
        await addNetwork({
          name: 'Main BACnet/IP',
          protocol: 'bacnet-ip',
          props: { port: parseInt(port, 10) || 47808 },
        })
      } else if (seed === 'virtual') {
        await addNetwork({
          name: 'Virtual Points',
          protocol: 'virtual',
          props: {},
        })
      }
      // Refetch project so SetupGate transitions to the main app.
      await qc.refetchQueries({ queryKey: ['project'] })
    } catch {
      setSubmitted(false)
    }
  }

  if (submitted) {
    return (
      <div className="fixed inset-0 bg-gray-950 flex items-center justify-center">
        <Loader2 size={24} className="animate-spin text-emerald-400" />
      </div>
    )
  }

  return (
    <div className="fixed inset-0 bg-gray-950 flex items-center justify-center px-4">
      <div className="w-full max-w-md">
        {/* Brand */}
        <div className="flex items-center gap-3 mb-10">
          <div className="w-10 h-10 bg-emerald-500 rounded-xl flex items-center justify-center shadow-lg shadow-emerald-900">
            <Radio size={20} className="text-white" />
          </div>
          <div>
            <p className="text-white font-semibold text-base">BAS Supervisor</p>
            <p className="text-gray-500 text-xs">Open-source building automation</p>
          </div>
        </div>

        <h1 className="text-2xl font-bold text-white mb-1">Set up your project</h1>
        <p className="text-gray-400 text-sm mb-8">
          Give your project a name and optionally add your first network to get started.
        </p>

        <form onSubmit={submit} className="space-y-6">
          {/* Project name */}
          <div>
            <label className="block text-xs font-medium text-gray-300 mb-2">
              Project Name
            </label>
            <input
              autoFocus
              required
              className="w-full bg-gray-800 border border-gray-700 rounded-lg px-4 py-3 text-white placeholder-gray-500 text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500 focus:border-transparent transition-shadow"
              placeholder="Main Street HVAC System"
              value={name}
              onChange={e => setName(e.target.value)}
            />
          </div>

          {/* Seed network */}
          <div>
            <label className="block text-xs font-medium text-gray-300 mb-2">
              First Network <span className="text-gray-600 font-normal">(optional)</span>
            </label>
            <div className="space-y-2">
              {SEED_OPTIONS.map(opt => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setSeed(opt.id)}
                  className={`w-full flex items-center gap-3 px-4 py-3 rounded-lg border text-left transition-colors ${
                    seed === opt.id
                      ? 'bg-emerald-950/60 border-emerald-600 text-white'
                      : 'bg-gray-800/60 border-gray-700 text-gray-300 hover:border-gray-600'
                  }`}
                >
                  <div className={`w-4 h-4 rounded-full border-2 flex-shrink-0 flex items-center justify-center transition-colors ${
                    seed === opt.id ? 'border-emerald-500' : 'border-gray-600'
                  }`}>
                    {seed === opt.id && (
                      <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 block" />
                    )}
                  </div>
                  <div>
                    <p className="text-sm font-medium">{opt.label}</p>
                    <p className="text-xs text-gray-500 mt-0.5">{opt.desc}</p>
                  </div>
                </button>
              ))}
            </div>

            {seed === 'bacnet-ip' && (
              <div className="mt-3 pl-1">
                <label className="block text-xs text-gray-400 mb-1.5">UDP Port</label>
                <input
                  type="number"
                  className="w-36 bg-gray-800 border border-gray-700 rounded-lg px-3 py-2 text-white text-sm font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500"
                  value={port}
                  onChange={e => setPort(e.target.value)}
                />
              </div>
            )}
          </div>

          {nameError && (
            <p className="text-sm text-red-400">{(nameError as Error).message}</p>
          )}

          <button
            type="submit"
            disabled={!name.trim()}
            className="w-full flex items-center justify-center gap-2 bg-emerald-600 hover:bg-emerald-500 disabled:opacity-40 disabled:cursor-not-allowed text-white font-medium py-3 rounded-lg transition-colors"
          >
            Get Started <ChevronRight size={16} />
          </button>
        </form>
      </div>
    </div>
  )
}
