import { useState } from 'react'
import { Link } from 'react-router-dom'
import {
  ChevronRight, ChevronDown, Folder, FolderOpen, FolderPlus,
  GitBranch, Plus, Pencil, Trash2, FolderInput, Check, X,
} from 'lucide-react'
import type { SheetSummary, SheetFolder } from '../api/sheets'

const EXPANDED_KEY = 'bas:sheet-tree-collapsed'

function loadCollapsed(): Set<string> {
  try {
    const raw = localStorage.getItem(EXPANDED_KEY)
    return raw ? new Set(JSON.parse(raw)) : new Set()
  } catch {
    return new Set()
  }
}

function saveCollapsed(s: Set<string>) {
  localStorage.setItem(EXPANDED_KEY, JSON.stringify([...s]))
}

// ---- Tree assembly ----

interface FolderNode {
  folder: SheetFolder
  children: FolderNode[]
  sheets: SheetSummary[]
}

function sortByName<T extends { name: string }>(arr: T[]): T[] {
  return [...arr].sort((a, b) => a.name.localeCompare(b.name))
}

function buildTree(folders: SheetFolder[], sheets: SheetSummary[]) {
  const byParent = new Map<string, SheetFolder[]>()
  for (const f of folders) {
    const key = f.parent_id ?? ''
    if (!byParent.has(key)) byParent.set(key, [])
    byParent.get(key)!.push(f)
  }
  const sheetsByFolder = new Map<string, SheetSummary[]>()
  for (const s of sheets) {
    const key = s.folder_id ?? ''
    if (!sheetsByFolder.has(key)) sheetsByFolder.set(key, [])
    sheetsByFolder.get(key)!.push(s)
  }

  function build(parentId: string): FolderNode[] {
    return sortByName(byParent.get(parentId) ?? []).map(folder => ({
      folder,
      children: build(folder.id),
      sheets: sortByName(sheetsByFolder.get(folder.id) ?? []),
    }))
  }

  return { folders: build(''), sheets: sortByName(sheetsByFolder.get('') ?? []) }
}

// Flat, depth-indented list of every folder plus a synthetic root entry —
// used by the "Move to…" picker.
function flattenForPicker(folders: SheetFolder[]): { id: string; name: string; depth: number }[] {
  const byParent = new Map<string, SheetFolder[]>()
  for (const f of folders) {
    const key = f.parent_id ?? ''
    if (!byParent.has(key)) byParent.set(key, [])
    byParent.get(key)!.push(f)
  }
  const out: { id: string; name: string; depth: number }[] = [{ id: '', name: 'Root', depth: 0 }]
  function walk(parentId: string, depth: number) {
    for (const f of sortByName(byParent.get(parentId) ?? [])) {
      out.push({ id: f.id, name: f.name, depth })
      walk(f.id, depth + 1)
    }
  }
  walk('', 1)
  return out
}

// Count every sheet nested anywhere under a folder (for the delete confirm).
function countSheets(node: FolderNode): number {
  return node.sheets.length + node.children.reduce((sum, c) => sum + countSheets(c), 0)
}

// ---- Component ----

export interface SheetTreeProps {
  folders: SheetFolder[]
  sheets: SheetSummary[]
  onNewSheet: (folderId: string) => void
  onNewFolder: (parentId: string) => void
  onDeleteSheet: (sheet: SheetSummary) => void
  onDeleteFolder: (folder: SheetFolder, sheetCount: number) => void
  onRenameFolder: (folder: SheetFolder, name: string) => void
  onMoveSheet: (sheet: SheetSummary, folderId: string) => void
  onMoveFolder: (folder: SheetFolder, parentId: string) => void
}

type MoveTarget =
  | { kind: 'sheet'; item: SheetSummary }
  | { kind: 'folder'; item: SheetFolder }

export function SheetTree(props: SheetTreeProps) {
  const { folders, sheets, onNewSheet, onNewFolder, onDeleteSheet, onDeleteFolder, onRenameFolder, onMoveSheet, onMoveFolder } = props
  const [collapsed, setCollapsed] = useState<Set<string>>(loadCollapsed)
  const [renamingID, setRenamingID] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [moveTarget, setMoveTarget] = useState<MoveTarget | null>(null)

  const tree = buildTree(folders, sheets)

  function toggle(id: string) {
    setCollapsed(prev => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      saveCollapsed(next)
      return next
    })
  }

  function startRename(folder: SheetFolder) {
    setRenamingID(folder.id)
    setRenameValue(folder.name)
  }

  function commitRename(folder: SheetFolder) {
    const trimmed = renameValue.trim()
    if (trimmed && trimmed !== folder.name) onRenameFolder(folder, trimmed)
    setRenamingID(null)
  }

  function renderFolder(node: FolderNode, depth: number): React.ReactNode {
    const isCollapsed = collapsed.has(node.folder.id)
    const isRenaming = renamingID === node.folder.id
    const isEmpty = node.children.length === 0 && node.sheets.length === 0

    return (
      <div key={node.folder.id}>
        <div
          className="group relative flex items-center gap-1.5 py-1.5 rounded-md hover:bg-gray-50 pr-2"
          style={{ paddingLeft: depth * 16 + 4 }}
        >
          <button
            onClick={() => toggle(node.folder.id)}
            className="p-0.5 text-gray-400 hover:text-gray-600 flex-shrink-0"
            disabled={isEmpty}
          >
            {isEmpty ? (
              <span className="inline-block w-3.5" />
            ) : isCollapsed ? (
              <ChevronRight size={14} />
            ) : (
              <ChevronDown size={14} />
            )}
          </button>
          {isCollapsed ? (
            <Folder size={15} className="text-blue-400 flex-shrink-0" />
          ) : (
            <FolderOpen size={15} className="text-blue-400 flex-shrink-0" />
          )}

          {isRenaming ? (
            <form
              className="flex-1 flex items-center gap-1"
              onSubmit={e => { e.preventDefault(); commitRename(node.folder) }}
            >
              <input
                autoFocus
                value={renameValue}
                onChange={e => setRenameValue(e.target.value)}
                onKeyDown={e => { if (e.key === 'Escape') setRenamingID(null) }}
                onBlur={() => commitRename(node.folder)}
                className="flex-1 text-sm border border-blue-300 rounded px-1.5 py-0.5 focus:outline-none focus:ring-1 focus:ring-blue-300"
              />
              <button type="submit" className="text-emerald-500 hover:text-emerald-600 p-0.5">
                <Check size={13} />
              </button>
              <button type="button" onClick={() => setRenamingID(null)} className="text-gray-400 hover:text-gray-600 p-0.5">
                <X size={13} />
              </button>
            </form>
          ) : (
            <span className="flex-1 text-sm font-medium text-gray-700 truncate">{node.folder.name}</span>
          )}

          {!isRenaming && (
            <div className="hidden group-hover:flex items-center gap-0.5 flex-shrink-0">
              <button onClick={() => onNewSheet(node.folder.id)} title="New Sheet" className="p-1 text-gray-400 hover:text-blue-500">
                <Plus size={13} />
              </button>
              <button onClick={() => onNewFolder(node.folder.id)} title="New Subfolder" className="p-1 text-gray-400 hover:text-blue-500">
                <FolderPlus size={13} />
              </button>
              <button onClick={() => startRename(node.folder)} title="Rename" className="p-1 text-gray-400 hover:text-gray-700">
                <Pencil size={13} />
              </button>
              <button onClick={() => setMoveTarget({ kind: 'folder', item: node.folder })} title="Move to…" className="p-1 text-gray-400 hover:text-gray-700">
                <FolderInput size={13} />
              </button>
              <button
                onClick={() => onDeleteFolder(node.folder, countSheets(node))}
                title="Delete"
                className="p-1 text-red-400 hover:text-red-600"
              >
                <Trash2 size={13} />
              </button>
            </div>
          )}
        </div>

        {!isCollapsed && (
          <div>
            {node.children.map(child => renderFolder(child, depth + 1))}
            {node.sheets.map(s => renderSheet(s, depth + 1))}
          </div>
        )}
      </div>
    )
  }

  function renderSheet(sheet: SheetSummary, depth: number): React.ReactNode {
    return (
      <div
        key={sheet.id}
        className="group relative flex items-center gap-1.5 py-1.5 rounded-md hover:bg-gray-50 pr-2"
        style={{ paddingLeft: depth * 16 + 4 + 18 }}
      >
        <GitBranch size={14} className="text-gray-400 flex-shrink-0" />
        <Link to={`/sheets/${sheet.id}`} className="flex-1 text-sm text-gray-700 hover:text-blue-600 truncate">
          {sheet.name}
        </Link>
        <div className="hidden group-hover:flex items-center gap-0.5 flex-shrink-0">
          <button onClick={() => setMoveTarget({ kind: 'sheet', item: sheet })} title="Move to…" className="p-1 text-gray-400 hover:text-gray-700">
            <FolderInput size={13} />
          </button>
          <button onClick={() => onDeleteSheet(sheet)} title="Delete" className="p-1 text-red-400 hover:text-red-600">
            <Trash2 size={13} />
          </button>
        </div>
      </div>
    )
  }

  return (
    <div>
      {tree.folders.map(node => renderFolder(node, 0))}
      {tree.sheets.map(s => renderSheet(s, 0))}

      {moveTarget && (
        <MoveToModal
          target={moveTarget}
          folders={folders}
          onClose={() => setMoveTarget(null)}
          onMove={folderId => {
            if (moveTarget.kind === 'sheet') onMoveSheet(moveTarget.item, folderId)
            else onMoveFolder(moveTarget.item, folderId)
            setMoveTarget(null)
          }}
        />
      )}
    </div>
  )
}

function MoveToModal({ target, folders, onClose, onMove }: {
  target: MoveTarget
  folders: SheetFolder[]
  onClose: () => void
  onMove: (folderId: string) => void
}) {
  const options = flattenForPicker(folders).filter(opt => {
    // A folder can't be moved into itself.
    if (target.kind === 'folder' && opt.id === target.item.id) return false
    return true
  })
  const name = target.kind === 'sheet' ? target.item.name : target.item.name

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40">
      <div className="bg-white rounded-xl shadow-2xl w-[320px] flex flex-col max-h-[70vh]">
        <div className="px-5 py-4 border-b border-gray-100">
          <p className="font-semibold text-gray-900 text-sm">Move "{name}"</p>
          <p className="text-xs text-gray-400 mt-0.5">Choose a destination folder</p>
        </div>
        <div className="overflow-y-auto py-2">
          {options.map(opt => (
            <button
              key={opt.id || 'root'}
              onClick={() => onMove(opt.id)}
              className="w-full flex items-center gap-1.5 text-sm text-gray-700 hover:bg-blue-50 px-3 py-1.5 text-left"
              style={{ paddingLeft: opt.depth * 16 + 12 }}
            >
              <Folder size={13} className="text-blue-400 flex-shrink-0" />
              {opt.name}
            </button>
          ))}
        </div>
        <div className="flex justify-end gap-2 px-5 py-3 border-t border-gray-100">
          <button onClick={onClose} className="text-sm px-3 py-1.5 text-gray-600 hover:text-gray-900 rounded-md hover:bg-gray-100 transition-colors">
            Cancel
          </button>
        </div>
      </div>
    </div>
  )
}
