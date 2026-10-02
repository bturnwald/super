import { Key, LogOut, Server, User, Zap } from 'lucide-react'
import { NavLink, Outlet } from 'react-router-dom'
import { useLogout } from '../api/auth'
import { useAuth } from '../context/AuthContext'

function NavItem({
  to,
  icon: Icon,
  label,
  linkClass,
}: {
  to: string
  icon: React.ElementType
  label: string
  linkClass: (p: { isActive: boolean }) => string
}) {
  return (
    <NavLink to={to} className={linkClass}>
      <Icon size={14} strokeWidth={1.75} />
      {label}
    </NavLink>
  )
}

export default function Layout() {
  const { logout, accountType } = useAuth()
  const logoutMutation = useLogout(logout)

  const NAV = [
    { to: '/instances', icon: Server, label: 'Instances' },
    ...(accountType === 'integrator' ? [{ to: '/otp', icon: Key, label: 'Provisioning' }] : []),
    { to: '/account', icon: User, label: 'Account' },
  ]

  const linkClass = ({ isActive }: { isActive: boolean }) =>
    [
      'flex items-center gap-2.5 rounded-[5px] px-2.5 py-[6px] text-[13px] transition-colors',
      isActive
        ? 'bg-st-surface-2 text-st-text'
        : 'text-st-text-muted hover:bg-st-surface hover:text-st-text',
    ].join(' ')

  return (
    <div className="flex h-screen overflow-hidden bg-st-bg font-display text-st-text">
      {/* Sidebar */}
      <aside className="flex w-[220px] flex-shrink-0 flex-col border-r border-st-line bg-st-sunken">
        {/* Workspace header */}
        <div className="flex h-[52px] items-center gap-2 border-b border-st-line px-3.5">
          <span className="flex h-[22px] w-[22px] items-center justify-center rounded-[5px] border border-st-teal/40 bg-st-teal-wash">
            <Zap size={12} className="text-st-teal-bright" strokeWidth={2} />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-[13px] font-semibold leading-none tracking-tight">Stratum</p>
            <p className="mt-[3px] truncate font-mono text-[10px] uppercase leading-none tracking-[0.14em] text-st-text-faint">
              Console
            </p>
          </div>
        </div>

        {/* Navigation */}
        <nav className="flex-1 px-2 py-4">
          <div className="space-y-[2px]">
            <p className="mb-1.5 px-2.5 font-mono text-[10px] uppercase tracking-[0.16em] text-st-text-faint">
              Fleet
            </p>
            {NAV.map(item => (
              <NavItem key={item.to} {...item} linkClass={linkClass} />
            ))}
          </div>
        </nav>

        {/* Footer */}
        <div className="border-t border-st-line px-2 py-3">
          <button
            onClick={() => logoutMutation.mutate()}
            className="flex w-full items-center gap-2.5 rounded-[5px] px-2.5 py-[6px] text-[13px] text-st-text-muted transition-colors hover:bg-st-surface hover:text-st-text"
          >
            <LogOut size={14} strokeWidth={1.75} />
            Sign out
          </button>
        </div>
      </aside>

      {/* Content */}
      <main className="flex-1 overflow-auto">
        <Outlet />
      </main>
    </div>
  )
}
