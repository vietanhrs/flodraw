import { useEffect, useMemo } from "react";

import type { Team } from "@src/types/api";
import { useWorkspaceStore } from "@src/state/workspaceStore";

export const useActiveTeam = (teams: Team[]) => {
  const activeTeamId = useWorkspaceStore((state) => state.activeTeamId);
  const setActiveTeamId = useWorkspaceStore((state) => state.setActiveTeamId);

  const activeTeam = useMemo(() => {
    if (!teams.length) return null;
    return teams.find((team) => team.id === activeTeamId) ?? teams[0];
  }, [activeTeamId, teams]);

  useEffect(() => {
    if (!teams.length) {
      setActiveTeamId(null);
      return;
    }
    if (!activeTeamId || !teams.some((team) => team.id === activeTeamId)) {
      setActiveTeamId(teams[0].id);
    }
  }, [activeTeamId, setActiveTeamId, teams]);

  return {
    activeTeam,
    activeTeamId: activeTeam?.id ?? null,
    setActiveTeamId,
  };
};
