import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { GitBranch, Loader2, AlertCircle, Plus, FolderPlus, X, Check } from 'lucide-react'
import {
  useSheets, useAddSheet, useDeleteSheet,
  useSheetFolders, useAddSheetFolder, useUpdateSheetFolder, useDeleteSheetFolder, useMoveSheet,
  type SheetSummary, type SheetFolder,
} from '../api/sheets'
import { SheetTree } from '../components/SheetTree'

function NewSheetModal({ folderId, onClose }: { folderId: string; onClose: () => void }) {
  const [name, setName] = useState('')
  const navigate = useNavigate()
  const { mutate, isPending, error } = useAddSheet()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) return
    const id = `sheet-${Date.now()}`
    mutate({ id, name: trimmed, folder_id: folderId || undefined }, {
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

function NewFolderModal({ parentId, onClose }: { parentId: string; onClose: () => void }) {
  const [name, setName] = useState('')
  const { mutate, isPending, error } = useAddSheetFolder()

  function submit(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = name.trim()
    if (!trimmed) return
    mutate({ name: trimmed, parent_id: parentId || undefined }, { onSuccess: onClose })
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <form onSubmit={submit} className="bg-white rounded-xl shadow-2xl w-[360px] flex flex-col">
        <div className="flex items-center justify-between px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">New Folder</p>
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
              placeholder="HVAC"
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
  const { data: folders } = useSheetFolders()
  const { mutate: deleteSheet } = useDeleteSheet()
  const { mutate: deleteFolder } = useDeleteSheetFolder()
  const { mutate: updateFolder } = useUpdateSheetFolder()
  const { mutate: moveSheet } = useMoveSheet()

  const [newSheetFolder, setNewSheetFolder] = useState<string | null>(null)
  const [newFolderParent, setNewFolderParent] = useState<string | null>(null)

  const isEmpty = (sheets?.length ?? 0) === 0 && (folders?.length ?? 0) === 0

  return (
    <div className="p-8 max-w-3xl">
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-xl font-semibold text-gray-900">Wire Sheets</h1>
          <p className="text-sm text-gray-500 mt-0.5">Dataflow programs running on the engine</p>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={() => setNewFolderParent('')}
            className="flex items-center gap-1.5 text-sm border border-gray-200 text-gray-600 px-3 py-2 rounded-md hover:bg-gray-50 transition-colors"
          >
            <FolderPlus size={14} /> New Folder
          </button>
          <button
            onClick={() => setNewSheetFolder('')}
            className="flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-2 rounded-md hover:bg-blue-700 transition-colors"
          >
            <Plus size={14} /> New Sheet
          </button>
        </div>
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

      {isEmpty && !isLoading && (
        <div className="border-2 border-dashed border-gray-200 rounded-lg p-12 text-center">
          <GitBranch size={32} className="mx-auto text-gray-300 mb-3" />
          <p className="text-gray-500 text-sm">No wire sheets yet</p>
          <p className="text-gray-400 text-xs mt-1 mb-4">Create one to start building dataflow logic</p>
          <button
            onClick={() => setNewSheetFolder('')}
            className="inline-flex items-center gap-1.5 text-sm bg-blue-600 text-white px-4 py-2 rounded-md hover:bg-blue-700 transition-colors"
          >
            <Plus size={14} /> New Sheet
          </button>
        </div>
      )}

      {!isEmpty && (
        <div className="bg-white rounded-lg border border-gray-200 p-2">
          <SheetTree
            folders={folders ?? []}
            sheets={sheets ?? []}
            onNewSheet={folderId => setNewSheetFolder(folderId)}
            onNewFolder={parentId => setNewFolderParent(parentId)}
            onDeleteSheet={(sheet: SheetSummary) => {
              if (confirm(`Delete "${sheet.name}"?`)) deleteSheet(sheet.id)
            }}
            onDeleteFolder={(folder: SheetFolder, sheetCount: number) => {
              const suffix = sheetCount > 0 ? ` and ${sheetCount} sheet${sheetCount === 1 ? '' : 's'} inside it` : ''
              if (confirm(`Delete folder "${folder.name}"${suffix}?`)) deleteFolder(folder.id)
            }}
            onRenameFolder={(folder: SheetFolder, name: string) =>
              updateFolder({ id: folder.id, name, parent_id: folder.parent_id })
            }
            onMoveSheet={(sheet: SheetSummary, folderId: string) =>
              moveSheet({ id: sheet.id, folder_id: folderId })
            }
            onMoveFolder={(folder: SheetFolder, parentId: string) =>
              updateFolder({ id: folder.id, name: folder.name, parent_id: parentId })
            }
          />
        </div>
      )}

      {newSheetFolder !== null && (
        <NewSheetModal folderId={newSheetFolder} onClose={() => setNewSheetFolder(null)} />
      )}
      {newFolderParent !== null && (
        <NewFolderModal parentId={newFolderParent} onClose={() => setNewFolderParent(null)} />
      )}
    </div>
  )
}
