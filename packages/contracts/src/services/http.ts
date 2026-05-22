import axios, { AxiosError, type AxiosInstance } from 'axios'

import type { ApiErrorBody } from '../types'

export interface ApiClientOptions {
  baseURL?: string
  getCsrfToken?: () => string | null | undefined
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

  return client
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
    invalid_credentials: 'Email or password is incorrect.',
    email_in_use: 'An account with this email already exists.',
    email_not_verified: 'Verify your email before continuing.',
    invite_token_expired: 'This invite link has expired.',
    invite_not_pending: 'This invite can no longer be accepted.',
    invite_email_mismatch: 'This invite belongs to a different email address.',
    oauth_denied: 'Google sign-in was cancelled.',
    oauth_not_configured: 'Google sign-in is not configured yet.',
    oauth_state_invalid: 'Google sign-in expired. Please try again.',
    page_has_crdt_state:
      'This page is being edited in realtime. Continue through the collaboration editor.',
  }

  return messages[code] ?? 'Something went wrong. Please try again.'
}
