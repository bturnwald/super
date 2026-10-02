import { useEffect, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import {
  Activity, GitBranch, Image, Key, Radio, Settings, Terminal, Users as UsersIcon,
  ChevronLeft, ChevronRight, CloudOff, HardDrive,
} from 'lucide-react'
import { useMe } from '../api/auth'
import { useHealth } from '../api/license'
import { useProject } from '../api/network'

const NAV = [
  { to: '/network', icon: Activity, label: 'Network' },
  { to: '/sheets',  icon: GitBranch, label: 'Wire Sheets' },
  { to: '/graphics',icon: Image,     label: 'Graphics' },
  { to: '/admin',   icon: Terminal,  label: 'Admin' },
  { to: '/license', icon: Key,       label: 'License' },
]

// Local accounts are owner-only to administer, so the nav entry is hidden from
// everyone else rather than leading them to a 403.
const OWNER_NAV = [
  { to: '/users', icon: UsersIcon, label: 'Local Accounts' },
]

const COLLAPSE_KEY = 'bas:nav-collapsed'

export default function Layout() {
  const { data: project } = useProject()
  const { data: me } = useMe()
  const { data: health } = useHealth()
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSE_KEY) === '1')

  const nav = me?.role === 'owner' ? [...NAV, ...OWNER_NAV] : NAV
  const localSession = me?.source === 'local'
  const cloudDown = health?.cloud?.reachable === false

  useEffect(() => {
    localStorage.setItem(COLLAPSE_KEY, collapsed ? '1' : '0')
  }, [collapsed])

  const linkClass = ({ isActive }: { isActive: boolean }) =>
    `flex items-center gap-2.5 rounded-md text-sm transition-colors ${
      collapsed ? 'justify-center px-0 py-2.5' : 'px-3 py-2'
    } ${
      isActive
        ? 'bg-gray-700 text-white'
        : 'text-gray-400 hover:text-white hover:bg-gray-800'
    }`

  return (
    <div className="flex h-screen bg-gray-50 overflow-hidden">
      {/* Sidebar */}
      <aside className={`flex-shrink-0 bg-gray-900 flex flex-col transition-[width] duration-150 ${collapsed ? 'w-14' : 'w-56'}`}>
        {/* Brand / project name */}
        <div className={`flex items-center gap-2.5 px-4 py-4 border-b border-gray-700 ${collapsed ? 'justify-center px-0' : ''}`}>
          <Radio size={17} className="text-emerald-400 flex-shrink-0" />
          {!collapsed && (
            <div className="min-w-0">
              <p className="text-white font-semibold text-sm tracking-wide truncate">
                {project?.name ?? 'BAS Supervisor'}
              </p>
              <p className="text-gray-600 text-[10px]">Building Automation</p>
            </div>
          )}
        </div>

        {/* Primary nav */}
        <nav className={`flex-1 py-3 space-y-0.5 ${collapsed ? 'px-1.5' : 'px-2'}`}>
          {nav.map(({ to, icon: Icon, label }) => (
            <NavLink key={to} to={to} className={linkClass} title={collapsed ? label : undefined}>
              <Icon size={15} />
              {!collapsed && label}
            </NavLink>
          ))}
        </nav>

        {/* Which authority let this session in. Worth showing permanently: a
            local session behaves the same as a cloud one until the moment it
            doesn't, and an operator should not have to guess which they are on. */}
        {localSession && (
          <div className={`px-2 pb-2 ${collapsed ? 'px-1.5' : ''}`}>
            <div
              className={`flex items-center gap-2 rounded-md bg-amber-500/10 border border-amber-600/30 text-amber-300 ${
                collapsed ? 'justify-center py-2' : 'px-2.5 py-2'
              }`}
              title={`Signed in as ${me?.email} using an account stored on this supervisor`}
            >
              <HardDrive size={13} className="flex-shrink-0" />
              {!collapsed && (
                <div className="min-w-0">
                  <p className="text-[11px] font-medium leading-tight">Local account</p>
                  <p className="text-[10px] text-amber-400/70 truncate">{me?.email}</p>
                </div>
              )}
            </div>
          </div>
        )}

        {/* Bottom: collapse toggle, Settings, version */}
        <div className={`pt-2 pb-3 border-t border-gray-700 space-y-0.5 ${collapsed ? 'px-1.5' : 'px-2'}`}>
          <button
            onClick={() => setCollapsed(v => !v)}
            className={`w-full flex items-center gap-2.5 rounded-md text-sm text-gray-400 hover:text-white hover:bg-gray-800 transition-colors ${
              collapsed ? 'justify-center px-0 py-2.5' : 'px-3 py-2'
            }`}
            title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
          >
            {collapsed ? <ChevronRight size={15} /> : <ChevronLeft size={15} />}
            {!collapsed && 'Collapse'}
          </button>
          <NavLink to="/settings" className={linkClass} title={collapsed ? 'Settings' : undefined}>
            <Settings size={15} />
            {!collapsed && 'Settings'}
          </NavLink>
          {!collapsed && (
            <p className="px-3 pt-1 text-[10px] text-gray-600" title="Running build">
              {health?.version ?? '—'}
            </p>
          )}
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-auto flex flex-col">
        {cloudDown && (
          <div className="flex items-center gap-2 bg-amber-50 border-b border-amber-200 px-6 py-2 text-xs text-amber-900 flex-shrink-0">
            <CloudOff size={13} className="flex-shrink-0" />
            <span>
              <span className="font-medium">Stratum cloud unreachable.</span>{' '}
              The station is running normally, but cloud sign-in is unavailable and access changes made in
              the console will not reach this supervisor until the connection returns.
            </span>
          </div>
        )}
        <div className="flex-1 min-h-0">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
