import type { AxiosInstance } from 'axios'

import type { AuthResponse, LoginPayload, SignupPayload } from '../types'
import {
  apiClient,
  clearStoredCsrfToken,
  getStoredCsrfToken,
  setStoredCsrfToken,
} from './http'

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

  return {
    async me() {
      const { data } = await client.get<AuthResponse>('/me')
      return data
    },
    csrf,
    ensureCsrf,
    async login(payload: LoginPayload) {
      const { data } = await client.post<AuthResponse>('/auth/login', payload)
      return data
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
