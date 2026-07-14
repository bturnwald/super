import { Routes, Route, Navigate, Outlet } from 'react-router-dom'
import { useProject } from './api/network'
import Layout from './components/Layout'
import NetworkPage from './pages/Network'
import SheetList from './pages/SheetList'
import SheetEditor from './pages/SheetEditor'
import Placeholder from './pages/Placeholder'
import Setup from './pages/Setup'
import Settings from './pages/Settings'
import Admin from './pages/Admin'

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
      <Route element={<SetupGate />}>
        <Route path="/" element={<Layout />}>
          <Route index element={<Navigate to="/network" replace />} />
          <Route path="network" element={<NetworkPage />} />
          <Route path="sheets" element={<SheetList />} />
          <Route path="sheets/:id" element={<SheetEditor />} />
          <Route path="graphics" element={<Placeholder title="Graphics" />} />
          <Route path="admin" element={<Admin />} />
          <Route path="settings" element={<Settings />} />
        </Route>
      </Route>
    </Routes>
  )
}
