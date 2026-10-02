import { createContext, ReactNode, useCallback, useContext, useState } from 'react'
import { type AccountType } from '../api/auth'
import { getSessionToken, setSessionToken } from '../api/client'

interface AuthContextValue {
  accountType: AccountType | null
  isAuthenticated: boolean
  login: (accountType: AccountType) => void
  logout: () => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

function decodeToken(token: string): { account_type?: string } | null {
  try {
    return JSON.parse(atob(token.split('.')[1]))
  } catch {
    return null
  }
}

function initAccountType(): AccountType | null {
  const tok = getSessionToken()
  if (!tok) return null
  const payload = decodeToken(tok)
  const t = payload?.account_type
  return t === 'integrator' || t === 'user' ? t : null
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [accountType, setAccountType] = useState<AccountType | null>(initAccountType)

  const login = useCallback((type: AccountType) => {
    setAccountType(type)
  }, [])

  const logout = useCallback(() => {
    setSessionToken(null)
    setAccountType(null)
  }, [])

  return (
    <AuthContext.Provider
      value={{
        accountType,
        isAuthenticated: accountType !== null && getSessionToken() !== null,
        login,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
