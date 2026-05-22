import { describe, expect, it } from "vitest";

import type { Team } from "@src/types/api";
import { teamSelectLabel } from "@src/utils/teamLabels";

const teams: Team[] = [
  {
    id: "team-1",
    name: "Personal",
    ownerUserId: "user-1",
    ownerDisplayName: "Alice",
    role: "owner",
  },
  {
    id: "team-2",
    name: "Personal",
    ownerUserId: "user-2",
    ownerDisplayName: "Bob",
    role: "editor",
  },
  {
    id: "team-3",
    name: "Marketing",
    ownerUserId: "user-3",
    ownerDisplayName: "Carol",
    role: "viewer",
  },
];

describe("teamSelectLabel", () => {
  it("uses owner display names for team selector labels", () => {
    expect(teamSelectLabel(teams[0])).toBe("Alice");
    expect(teamSelectLabel(teams[1])).toBe("Bob");
    expect(teamSelectLabel(teams[2])).toBe("Carol");
  });

  it("falls back to team name when owner display name is blank", () => {
    expect(teamSelectLabel({ ...teams[0], ownerDisplayName: " " })).toBe("Personal");
  });
});
