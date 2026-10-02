import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { useLogin } from '../../api/auth'
import LocalAdmin from './LocalAdmin'
import Login from './Login'
import OTPCode from './OTPCode'

// login → localAdmin → otp.
//
// The on-site account is collected before the provisioning code rather than
// after, because the runtime only writes it once the license lands. Asking
// afterwards would mean either an unauthenticated "create the first owner"
// endpoint left open on the building LAN, or a step the integrator can walk
// away from — and a supervisor with no local account has no way in during an
// outage.
type WizardStep = 'login' | 'localAdmin' | 'otp'

export default function ActivationRouter() {
  const [step, setStep] = useState<WizardStep>('login')
  const [creds, setCreds] = useState<{ email: string; password: string } | null>(null)
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const runtimeLogin = useLogin()

  async function handleActivated() {
    await queryClient.refetchQueries({ queryKey: ['health'] })
    if (creds) {
      await runtimeLogin.mutateAsync(creds)
    }
    navigate('/', { replace: true })
  }

  if (step === 'login') {
    return (
      <Login
        onSuccess={(email, password) => {
          setCreds({ email, password })
          setStep('localAdmin')
        }}
      />
    )
  }

  if (step === 'localAdmin') {
    return (
      <LocalAdmin
        onSuccess={() => setStep('otp')}
        onBack={() => setStep('login')}
      />
    )
  }

  return <OTPCode onSuccess={handleActivated} onBack={() => setStep('localAdmin')} />
}
