import axios, {
  AxiosError,
  type AxiosInstance,
  type InternalAxiosRequestConfig,
} from 'axios'

import type { ApiErrorBody } from '../types'

export interface ApiClientOptions {
  baseURL?: string
  getCsrfToken?: () => string | null | undefined
}

// CSRF_INVALID_CODE matches the stable error code the backend emits
// from the requireCSRF middleware (csrf_invalid, status 403). Exported
// for tests; runtime code shouldn't branch on it directly.
export const CSRF_INVALID_CODE = 'csrf_invalid'

// CSRF_REFRESH_PATH is the GET endpoint that re-issues a fresh CSRF
// token. The interceptor below calls it on 403/csrf_invalid; bypass
// the same retry on requests to this path so a failing refresh
// doesn't loop.
const CSRF_REFRESH_PATH = '/auth/csrf'

// csrfRetriedConfig marks a request as already retried so the
// interceptor doesn't loop. Stored as a property on the request
// config; axios passes the same config through to the retry.
type csrfRetriedConfig = InternalAxiosRequestConfig & {
  _csrfRetried?: boolean
}

export const CSRF_STORAGE_KEY = 'flodraw.csrfToken'

export const getStoredCsrfToken = () => {
  if (typeof sessionStorage === 'undefined') return null
  return sessionStorage.getItem(CSRF_STORAGE_KEY)
}

export const setStoredCsrfToken = (token: string) => {
  if (typeof sessionStorage === 'undefined') return
  sessionStorage.setItem(CSRF_STORAGE_KEY, token)
}

export const clearStoredCsrfToken = () => {
  if (typeof sessionStorage === 'undefined') return
  sessionStorage.removeItem(CSRF_STORAGE_KEY)
}

export const createApiClient = ({
  baseURL = '/v1',
  getCsrfToken,
}: ApiClientOptions = {}): AxiosInstance => {
  const client = axios.create({
    baseURL,
    withCredentials: true,
    headers: {
      Accept: 'application/json',
    },
  })

  client.interceptors.request.use((config) => {
    const token = getCsrfToken?.()
    if (token) {
      config.headers.set('X-CSRF-Token', token)
    }
    return config
  })

  // Auto-refresh CSRF on 403/csrf_invalid and retry the original
  // request once. The backend CSRF token has a 24h TTL but the
  // session lives up to 30 days; without this interceptor every
  // mutation after the 24h mark would 403 until the user reloaded
  // and the SWR-style boot path called ensureCsrf again.
  client.interceptors.response.use(undefined, async (error: unknown) => {
    if (!(error instanceof AxiosError)) {
      return Promise.reject(error)
    }
    if (!shouldRetryForCsrf(error)) {
      return Promise.reject(error)
    }
    const config = error.config as csrfRetriedConfig | undefined
    if (!config) {
      return Promise.reject(error)
    }
    config._csrfRetried = true
    try {
      const { data } = await client.get<{ token: string }>(CSRF_REFRESH_PATH)
      setStoredCsrfToken(data.token)
    } catch {
      // Refresh failed (session gone, network down, server down).
      // Surface the original 403 so the caller sees the actual
      // failure, not the refresh error.
      return Promise.reject(error)
    }
    // The request interceptor will pull the freshly stored token
    // when axios re-issues the call.
    return client(config)
  })

  return client
}

// shouldRetryForCsrf reports whether this 403 is the
// "stale CSRF token" path that we want to auto-recover from. We must
// not retry:
//   - non-403 errors (no CSRF problem)
//   - 403s without the csrf_invalid code (e.g. requireAdmin /
//     requireSession failures — those need user action, not a
//     token refresh)
//   - the CSRF refresh GET itself (avoid a refresh→403→refresh loop
//     if /auth/csrf is the thing failing)
//   - a request that has already been retried once
const shouldRetryForCsrf = (error: AxiosError): boolean => {
  if (error.response?.status !== 403) return false
  const body = error.response.data as Partial<ApiErrorBody> | undefined
  if (body?.code !== CSRF_INVALID_CODE) return false
  const config = error.config as csrfRetriedConfig | undefined
  if (!config || config._csrfRetried) return false
  // url is just the path portion; baseURL is applied separately.
  if (config.url === CSRF_REFRESH_PATH) return false
  return true
}

export const apiClient = createApiClient({
  getCsrfToken: getStoredCsrfToken,
})

export class ApiError extends Error {
  code: string
  status?: number
  details?: Record<string, unknown>

  constructor(body: ApiErrorBody, status?: number) {
    super(body.message)
    this.name = 'ApiError'
    this.code = body.code
    this.status = status
    this.details = body.details
  }
}

export const toApiError = (error: unknown): ApiError => {
  if (error instanceof ApiError) return error

  if (error instanceof AxiosError) {
    const body = error.response?.data as Partial<ApiErrorBody> | undefined
    return new ApiError(
      {
        code: body?.code ?? 'network_error',
        message: body?.message ?? error.message,
        details: body?.details,
      },
      error.response?.status,
    )
  }

  return new ApiError({
    code: 'unknown_error',
    message: error instanceof Error ? error.message : 'Unknown error',
  })
}

export const errorMessageForCode = (code: string): string => {
  const messages: Record<string, string> = {
    unauthorized: 'Please sign in again.',
    forbidden: 'You do not have permission to perform this action.',
    invalid_input: 'Check your details and try again.',
    invalid_credentials: 'Email or password is incorrect.',
    email_in_use: 'An account with this email already exists.',
    email_not_verified: 'Verify your email before continuing.',
    invite_token_expired: 'This invite link has expired.',
    invite_not_pending: 'This invite can no longer be accepted.',
    invite_email_mismatch: 'This invite belongs to a different email address.',
    oauth_denied: 'Google sign-in was cancelled.',
    oauth_not_configured: 'Google sign-in is not configured yet.',
    oauth_state_invalid: 'Google sign-in expired. Please try again.',
    verification_token_invalid: 'This verification link is invalid.',
    verification_token_expired: 'This verification link has expired.',
    verification_token_consumed: 'This verification link was already used.',
    page_has_crdt_state:
      'This page is being edited in realtime. Continue through the collaboration editor.',
  }

  return messages[code] ?? 'Something went wrong. Please try again.'
}
