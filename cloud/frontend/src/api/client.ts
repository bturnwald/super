/// <reference types="vite/client" />
export const CLOUD_BASE = import.meta.env.VITE_API_BASE as string

// Session token is persisted in sessionStorage — survives page refreshes
// within the same tab but clears when the tab is closed.
const SESSION_KEY = 'stratum:cloud-session'
let sessionToken: string | null = sessionStorage.getItem(SESSION_KEY)

export function setSessionToken(tok: string | null) {
  sessionToken = tok
  if (tok) sessionStorage.setItem(SESSION_KEY, tok)
  else sessionStorage.removeItem(SESSION_KEY)
}

export function getSessionToken(): string | null {
  return sessionToken
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

export interface RequestOptions {
  /**
   * Send this request without the session token, and read a 401 as the server
   * rejecting credentials in the body rather than as a lapsed session.
   *
   * Set it on the unauthenticated auth endpoints (login, register, verify,
   * forgot/reset password). Those answer a bad password with 401, and without
   * this flag the interceptor below swallows the server's message and reports
   * "Session expired" to someone who simply mistyped their password.
   */
  anonymous?: boolean
}

export async function cloudRequest<T>(
  path: string,
  init?: RequestInit,
  opts: RequestOptions = {},
): Promise<T> {
  const withSession = !opts.anonymous && sessionToken !== null

  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(withSession ? { Authorization: `Bearer ${sessionToken}` } : {}),
    ...(init?.headers as Record<string, string>),
  }
  const res = await fetch(CLOUD_BASE + path, { ...init, headers })

  // A 401 means "your session is gone" only if we actually sent one. When we
  // didn't, the server is rejecting the credentials in the request body, and
  // its own message ("Invalid email or password") is the useful one — so fall
  // through to the generic branch instead of overwriting it.
  if (res.status === 401 && withSession) {
    setSessionToken(null)
    throw new ApiError(401, 'Session expired — please log in again')
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({})) as Record<string, string>
    throw new ApiError(res.status, body.message ?? body.error ?? `HTTP ${res.status}`)
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

export const cloudApi = {
  get: <T>(path: string, opts?: RequestOptions) => cloudRequest<T>(path, undefined, opts),
  post: <T>(path: string, body: unknown, opts?: RequestOptions) =>
    cloudRequest<T>(path, { method: 'POST', body: JSON.stringify(body) }, opts),
  put: <T>(path: string, body: unknown, opts?: RequestOptions) =>
    cloudRequest<T>(path, { method: 'PUT', body: JSON.stringify(body) }, opts),
  patch: <T>(path: string, body: unknown, opts?: RequestOptions) =>
    cloudRequest<T>(path, { method: 'PATCH', body: JSON.stringify(body) }, opts),
  delete: <T>(path: string, opts?: RequestOptions) =>
    cloudRequest<T>(path, { method: 'DELETE' }, opts),
}
