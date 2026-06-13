import { NavLink, Outlet } from 'react-router-dom'
import { Activity, GitBranch, Image, Radio } from 'lucide-react'

const NAV = [
  { to: '/network', icon: Activity, label: 'Network' },
  { to: '/sheets', icon: GitBranch, label: 'Wire Sheets' },
  { to: '/graphics', icon: Image, label: 'Graphics' },
]

export default function Layout() {
  return (
    <div className="flex h-screen bg-gray-50 overflow-hidden">
      {/* Sidebar */}
      <aside className="w-56 flex-shrink-0 bg-gray-900 flex flex-col">
        {/* Brand */}
        <div className="flex items-center gap-2 px-4 py-4 border-b border-gray-700">
          <Radio size={18} className="text-emerald-400" />
          <span className="text-white font-semibold text-sm tracking-wide">BAS Supervisor</span>
        </div>

        {/* Nav links */}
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

        {/* Footer */}
        <div className="px-4 py-3 border-t border-gray-700 text-[10px] text-gray-500">
          v0.1.0
        </div>
      </aside>

      {/* Main content */}
      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  )
}
