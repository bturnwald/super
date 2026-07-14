import { useEffect, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { Activity, GitBranch, Image, Radio, Settings, Terminal, ChevronLeft, ChevronRight } from 'lucide-react'
import { useProject } from '../api/network'

const NAV = [
  { to: '/network', icon: Activity, label: 'Network' },
  { to: '/sheets',  icon: GitBranch, label: 'Wire Sheets' },
  { to: '/graphics',icon: Image,     label: 'Graphics' },
  { to: '/admin',   icon: Terminal,  label: 'Admin' },
]

const COLLAPSE_KEY = 'bas:nav-collapsed'

export default function Layout() {
  const { data: project } = useProject()
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSE_KEY) === '1')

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
          {NAV.map(({ to, icon: Icon, label }) => (
            <NavLink key={to} to={to} className={linkClass} title={collapsed ? label : undefined}>
              <Icon size={15} />
              {!collapsed && label}
            </NavLink>
          ))}
        </nav>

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
          {!collapsed && <p className="px-3 pt-1 text-[10px] text-gray-600">v0.1.0</p>}
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  )
}
