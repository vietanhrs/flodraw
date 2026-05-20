import useSWR, { useSWRConfig } from 'swr'

import { authService } from '../services/auth'
import { toApiError } from '../services/http'
import { useSessionStore } from '../state/sessionStore'

export const sessionKey = 'session.me'

export const useSession = () => {
  const setSession = useSessionStore((state) => state.setSession)
  const clearSession = useSessionStore((state) => state.clearSession)
  const storeUser = useSessionStore((state) => state.user)
  const storeTeams = useSessionStore((state) => state.teams)

  const swr = useSWR(sessionKey, async () => {
    const service = authService()

    try {
      const result = await service.me()
      await service.ensureCsrf()
      setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams)
      return result
    } catch (error) {
      clearSession()
      throw toApiError(error)
    }
  })

  return {
    ...swr,
    user: swr.data?.user ?? storeUser,
    teams: swr.data?.teams ?? storeTeams,
    isAdmin: swr.data?.isAdmin ?? storeUser?.isAdmin ?? false,
  }
}

export const useLogout = () => {
  const clearSession = useSessionStore((state) => state.clearSession)
  const { mutate } = useSWRConfig()

  return async () => {
    await authService().logout()
    clearSession()
    await mutate(sessionKey, undefined, { revalidate: false })
  }
}
