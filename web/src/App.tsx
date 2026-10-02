import { Navigate, Outlet, Route, Routes } from 'react-router-dom'
import { useMe } from './api/auth'
import { useHealth } from './api/license'
import { useProject } from './api/network'
import Layout from './components/Layout'
import ActivationRouter from './pages/activation/ActivationRouter'
import Admin from './pages/Admin'
import LicensePage from './pages/License'
import NetworkPage from './pages/Network'
import Placeholder from './pages/Placeholder'
import RuntimeLogin from './pages/RuntimeLogin'
import Settings from './pages/Settings'
import Setup from './pages/Setup'
import SheetEditor from './pages/SheetEditor'
import SheetList from './pages/SheetList'
import Users from './pages/Users'

// LicenseGate redirects to /activate when the runtime is in provisioning mode.
// It polls /api/v1/health every 5 seconds so the app auto-redirects to the
// main UI once the service restarts in licensed mode after activation.
function LicenseGate() {
  const { data: health, isLoading } = useHealth()
  if (isLoading) return null
  if (health?.mode === 'provisioning') return <Navigate to="/activate" replace />
  return <Outlet />
}

// AuthGate shows the login page if no valid session JWT is present.
// useMe() hits /api/v1/auth/me — a 401 means missing/expired token.
function AuthGate() {
  const { data: me, isLoading, isError } = useMe()
  if (isLoading) return null
  if (isError || !me) return <RuntimeLogin />
  return <Outlet />
}

// SetupGate blocks the app until the project has a name.
// An empty name means first-run; the setup wizard collects it.
function SetupGate() {
  const { data: project, isLoading } = useProject()
  if (isLoading) return null
  if (!project?.name) return <Setup />
  return <Outlet />
}

export default function App() {
  return (
    <Routes>
      {/* Activation wizard — served by the provisioning-mode backend */}
      <Route path="/activate/*" element={<ActivationRouter />} />

      {/* All other routes: license check → auth check → first-run setup */}
      <Route element={<LicenseGate />}>
        <Route element={<AuthGate />}>
          <Route element={<SetupGate />}>
            <Route path="/" element={<Layout />}>
              <Route index element={<Navigate to="/network" replace />} />
              <Route path="network" element={<NetworkPage />} />
              <Route path="sheets" element={<SheetList />} />
              <Route path="sheets/:id" element={<SheetEditor />} />
              <Route path="graphics" element={<Placeholder title="Graphics" />} />
              <Route path="admin" element={<Admin />} />
              <Route path="users" element={<Users />} />
              <Route path="settings" element={<Settings />} />
              <Route path="license" element={<LicensePage />} />
            </Route>
          </Route>
        </Route>
      </Route>
    </Routes>
  )
}
