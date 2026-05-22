import { describe, expect, it } from "vitest";

import type { Team } from "@src/types/api";
import { teamSelectLabel } from "@src/utils/teamLabels";

const teams: Team[] = [
  { id: "team-1", name: "Personal", ownerUserId: "user-1", role: "owner" },
  { id: "team-2", name: "Personal", ownerUserId: "user-2", role: "editor" },
  { id: "team-3", name: "Marketing", ownerUserId: "user-3", role: "viewer" },
];

describe("teamSelectLabel", () => {
  it("adds role labels only when team names are duplicated", () => {
    expect(teamSelectLabel(teams[0], teams)).toBe("Personal (owner)");
    expect(teamSelectLabel(teams[1], teams)).toBe("Personal (editor)");
    expect(teamSelectLabel(teams[2], teams)).toBe("Marketing");
  });
});
