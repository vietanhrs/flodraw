import type { AxiosInstance } from 'axios'

import type { AuthResponse, LoginPayload, SignupPayload } from '../types'
import {
  apiClient,
  clearStoredCsrfToken,
  getStoredCsrfToken,
  setStoredCsrfToken,
} from './http'

export interface GoogleStartOptions {
  returnTo?: string
  inviteToken?: string | null
}

export const googleStartUrl = ({
  returnTo,
  inviteToken,
}: GoogleStartOptions = {}) => {
  const params = new URLSearchParams()
  if (returnTo) params.set('returnTo', returnTo)
  if (inviteToken) params.set('inviteToken', inviteToken)
  const query = params.toString()
  return `/v1/auth/google/start${query ? `?${query}` : ''}`
}

export const startGoogleSignIn = (options: GoogleStartOptions = {}) => {
  window.location.assign(googleStartUrl(options))
}

export const authService = (client: AxiosInstance = apiClient) => {
  const csrf = async () => {
    const { data } = await client.get<{ token: string }>('/auth/csrf')
    setStoredCsrfToken(data.token)
    return data
  }

  const ensureCsrf = async () => {
    const token = getStoredCsrfToken()
    if (token) return { token }
    return csrf()
  }

  const me = async () => {
    const { data } = await client.get<AuthResponse>('/me')
    return data
  }

  return {
    me,
    csrf,
    ensureCsrf,
    async login(payload: LoginPayload) {
      await client.post<AuthResponse>('/auth/login', payload)
      return me()
    },
    async signup(payload: SignupPayload) {
      const { data } = await client.post<AuthResponse>('/auth/signup', payload)
      return data
    },
    async logout() {
      await ensureCsrf()
      await client.post('/auth/logout')
      clearStoredCsrfToken()
    },
    async resendVerification(email: string) {
      await ensureCsrf()
      await client.post('/auth/email/verification', { email })
    },
    async confirmVerification(token: string) {
      await client.post('/auth/email/verification/confirm', { token })
    },
  }
}
