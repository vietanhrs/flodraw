import { beforeEach, describe, expect, it, vi } from 'vitest'

import { authService } from './auth'

const authResponse = {
  user: {
    id: 'user-1',
    email: 'admin@flodraw.local',
    displayName: 'Admin Local',
    avatarUrl: null,
    isEmailVerified: true,
    emailVerifiedAt: '2026-05-20T16:41:47.090491+07:00',
  },
  teams: [],
}

const createClient = () => {
  const calls: Array<{ method: string; url: string; body?: unknown }> = []
  return {
    calls,
    client: {
      get: vi.fn(async (url: string) => {
        calls.push({ method: 'get', url })
        if (url === '/me') return { data: { ...authResponse, isAdmin: true } }
        if (url === '/auth/csrf') return { data: { token: 'csrf-token' } }
        return { data: authResponse }
      }),
      post: vi.fn(async (url: string, body?: unknown) => {
        calls.push({ method: 'post', url, body })
        return { data: authResponse }
      }),
    },
  }
}

describe('authService', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('refreshes the session after login so admin capability is available', async () => {
    const { client, calls } = createClient()
    const result = await authService(client as never).login({
      email: 'admin@flodraw.local',
      password: 'password123',
    })

    expect(result.isAdmin).toBe(true)
    expect(calls).toEqual([
      {
        method: 'post',
        url: '/auth/login',
        body: {
          email: 'admin@flodraw.local',
          password: 'password123',
        },
      },
      { method: 'get', url: '/me' },
    ])
  })
})
