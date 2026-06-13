import { Routes, Route, Navigate } from 'react-router-dom'
import Layout from './components/Layout'
import NetworkPage from './pages/Network'
import SheetList from './pages/SheetList'
import SheetEditor from './pages/SheetEditor'
import Placeholder from './pages/Placeholder'

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<Layout />}>
        <Route index element={<Navigate to="/network" replace />} />
        <Route path="network" element={<NetworkPage />} />
        <Route path="sheets" element={<SheetList />} />
        <Route path="sheets/:id" element={<SheetEditor />} />
        <Route path="graphics" element={<Placeholder title="Graphics" />} />
      </Route>
    </Routes>
  )
}
