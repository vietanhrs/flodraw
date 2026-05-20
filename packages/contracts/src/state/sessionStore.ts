import { create } from 'zustand'

import type { Team, User } from '../types'

interface SessionState {
  user: User | null
  teams: Team[]
  setSession: (user: User | null, teams?: Team[]) => void
  clearSession: () => void
}

export const useSessionStore = create<SessionState>((set) => ({
  user: null,
  teams: [],
  setSession: (user, teams = []) => set({ user, teams }),
  clearSession: () => set({ user: null, teams: [] }),
}))
