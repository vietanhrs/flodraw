import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { SWRConfig, useSWRConfig } from 'swr'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { sessionKey, useLogout } from './useSession'
import { authService } from '../services/auth'
import { useSessionStore } from '../state/sessionStore'

vi.mock('../services/auth', () => ({
  authService: vi.fn(),
}))

const mockedAuthService = vi.mocked(authService)

const wrapper = ({ children }: { children: ReactNode }) => (
  <SWRConfig value={{ provider: () => new Map() }}>{children}</SWRConfig>
)

describe('useLogout', () => {
  beforeEach(() => {
    useSessionStore.getState().clearSession()
    mockedAuthService.mockReturnValue({
      logout: vi.fn(async () => undefined),
    } as never)
  })

  it('clears both the session store and cached session response', async () => {
    const { result } = renderHook(
      () => {
        const logout = useLogout()
        const { cache, mutate } = useSWRConfig()
        return { cache, logout, mutate }
      },
      { wrapper },
    )

    useSessionStore.getState().setSession(
      {
        id: 'user-1',
        email: 'admin@flodraw.local',
        displayName: 'Admin Local',
        isEmailVerified: true,
        isAdmin: true,
      },
      [],
    )
    await act(async () => {
      await result.current.mutate(
        sessionKey,
        {
          user: useSessionStore.getState().user,
          teams: [],
          isAdmin: true,
        },
        { revalidate: false },
      )
    })

    expect(result.current.cache.get(sessionKey)).toBeDefined()

    await act(async () => {
      await result.current.logout()
    })

    expect(useSessionStore.getState().user).toBeNull()
    expect(result.current.cache.get(sessionKey)?.data).toBeUndefined()
  })
})
