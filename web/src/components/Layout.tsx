import { NavLink, Outlet } from 'react-router-dom'
import { Activity, GitBranch, Image, Radio, Settings } from 'lucide-react'
import { useProject } from '../api/network'

const NAV = [
  { to: '/network', icon: Activity, label: 'Network' },
  { to: '/sheets',  icon: GitBranch, label: 'Wire Sheets' },
  { to: '/graphics',icon: Image,     label: 'Graphics' },
]

export default function Layout() {
  const { data: project } = useProject()

  return (
    <div className="flex h-screen bg-gray-50 overflow-hidden">
      {/* Sidebar */}
      <aside className="w-56 flex-shrink-0 bg-gray-900 flex flex-col">
        {/* Brand / project name */}
        <div className="flex items-center gap-2.5 px-4 py-4 border-b border-gray-700">
          <Radio size={17} className="text-emerald-400 flex-shrink-0" />
          <div className="min-w-0">
            <p className="text-white font-semibold text-sm tracking-wide truncate">
              {project?.name ?? 'BAS Supervisor'}
            </p>
            <p className="text-gray-600 text-[10px]">Building Automation</p>
          </div>
        </div>

        {/* Primary nav */}
        <nav className="flex-1 px-2 py-3 space-y-0.5">
          {NAV.map(({ to, icon: Icon, label }) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                `flex items-center gap-2.5 px-3 py-2 rounded-md text-sm transition-colors ${
                  isActive
                    ? 'bg-gray-700 text-white'
                    : 'text-gray-400 hover:text-white hover:bg-gray-800'
                }`
              }
            >
              <Icon size={15} />
              {label}
            </NavLink>
          ))}
        </nav>

        {/* Bottom: Settings + version */}
        <div className="px-2 pt-2 pb-3 border-t border-gray-700 space-y-0.5">
          <NavLink
            to="/settings"
            className={({ isActive }) =>
              `flex items-center gap-2.5 px-3 py-2 rounded-md text-sm transition-colors ${
                isActive
                  ? 'bg-gray-700 text-white'
                  : 'text-gray-400 hover:text-white hover:bg-gray-800'
              }`
            }
          >
            <Settings size={15} />
            Settings
          </NavLink>
          <p className="px-3 text-[10px] text-gray-600">v0.1.0</p>
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  )
}
