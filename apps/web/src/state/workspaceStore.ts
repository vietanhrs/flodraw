import { create } from "zustand";

interface WorkspaceState {
  activeTeamId: string | null;
  setActiveTeamId: (teamId: string | null) => void;
}

export const useWorkspaceStore = create<WorkspaceState>((set) => ({
  activeTeamId: null,
  setActiveTeamId: (activeTeamId) => set({ activeTeamId }),
}));
