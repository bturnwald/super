import { Navigate, Outlet, Route, Routes } from 'react-router-dom'
import Layout from './components/Layout'
import { useAuth } from './context/AuthContext'
import Account from './pages/Account'
import ForgotPassword from './pages/ForgotPassword'
import InstanceDetail from './pages/InstanceDetail'
import Instances from './pages/Instances'
import Landing from './pages/Landing'
import Login from './pages/Login'
import Provisioning from './pages/Provisioning'
import Register from './pages/Register'
import ResetPassword from './pages/ResetPassword'
import VerifyEmail from './pages/VerifyEmail'

function ProtectedRoute() {
  const { isAuthenticated } = useAuth()
  if (!isAuthenticated) return <Navigate to="/login" replace />
  return <Outlet />
}

function RequireIntegrator() {
  const { isAuthenticated, accountType } = useAuth()
  if (!isAuthenticated) return <Navigate to="/login" replace />
  if (accountType !== 'integrator') return <Navigate to="/instances" replace />
  return <Outlet />
}

export default function App() {
  return (
    <Routes>
      {/* Public */}
      <Route path="/" element={<Landing />} />
      <Route path="/login" element={<Login />} />
      <Route path="/register" element={<Register />} />
      <Route path="/verify-email" element={<VerifyEmail />} />
      <Route path="/forgot-password" element={<ForgotPassword />} />
      <Route path="/reset-password" element={<ResetPassword />} />

      {/* App shell — protected */}
      <Route element={<ProtectedRoute />}>
        <Route element={<Layout />}>
          <Route path="/instances" element={<Instances />} />
          <Route path="/instances/:id" element={<InstanceDetail />} />
          <Route path="/account" element={<Account />} />
        </Route>
      </Route>

      {/* Integrator-only routes */}
      <Route element={<RequireIntegrator />}>
        <Route element={<Layout />}>
          <Route path="/otp" element={<Provisioning />} />
        </Route>
      </Route>
    </Routes>
  )
}
