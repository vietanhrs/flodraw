import type { AxiosInstance } from 'axios'

import type { AuthResponse, LoginPayload, SignupPayload } from '../types'
import { apiClient } from './http'

export const authService = (client: AxiosInstance = apiClient) => ({
  async me() {
    const { data } = await client.get<AuthResponse>('/me')
    return data
  },
  async csrf() {
    const { data } = await client.get<{ token: string }>('/auth/csrf')
    sessionStorage.setItem('flodraw.csrfToken', data.token)
    return data
  },
  async login(payload: LoginPayload) {
    const { data } = await client.post<AuthResponse>('/auth/login', payload)
    return data
  },
  async signup(payload: SignupPayload) {
    const { data } = await client.post<AuthResponse>('/auth/signup', payload)
    return data
  },
  async logout() {
    await client.post('/auth/logout')
    sessionStorage.removeItem('flodraw.csrfToken')
  },
  async resendVerification(email: string) {
    await client.post('/auth/email-verification/resend', { email })
  },
  async confirmVerification(token: string) {
    const { data } = await client.post<AuthResponse>(
      '/auth/email-verification/confirm',
      { token },
    )
    return data
  },
})
