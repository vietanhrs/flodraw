import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { useActiveTeam } from "@src/hooks/useWorkspace";
import { useWorkspaceStore } from "@src/state/workspaceStore";
import type { Team } from "@src/types/api";

const teams: Team[] = [
  { id: "team-1", name: "Main", ownerUserId: "user-1", role: "owner" },
  { id: "team-2", name: "Side", ownerUserId: "user-2", role: "editor" },
];

describe("useActiveTeam", () => {
  beforeEach(() => {
    useWorkspaceStore.getState().setActiveTeamId(null);
  });

  it("defaults to the first available team and stores the selected team id", async () => {
    const { result } = renderHook(() => useActiveTeam(teams));

    expect(result.current.activeTeamId).toBe("team-1");
    await waitFor(() => {
      expect(useWorkspaceStore.getState().activeTeamId).toBe("team-1");
    });
  });

  it("preserves valid selections and falls back when a selected team disappears", async () => {
    const { result, rerender } = renderHook(
      ({ nextTeams }) => useActiveTeam(nextTeams),
      { initialProps: { nextTeams: teams } }
    );

    act(() => {
      result.current.setActiveTeamId("team-2");
    });
    rerender({ nextTeams: teams });
    expect(result.current.activeTeamId).toBe("team-2");

    rerender({ nextTeams: [teams[0]] });
    expect(result.current.activeTeamId).toBe("team-1");
    await waitFor(() => {
      expect(useWorkspaceStore.getState().activeTeamId).toBe("team-1");
    });
  });

  it("clears the active team when the user has no teams", async () => {
    useWorkspaceStore.getState().setActiveTeamId("team-1");

    const { result } = renderHook(() => useActiveTeam([]));

    expect(result.current.activeTeamId).toBeNull();
    await waitFor(() => {
      expect(useWorkspaceStore.getState().activeTeamId).toBeNull();
    });
  });
});
