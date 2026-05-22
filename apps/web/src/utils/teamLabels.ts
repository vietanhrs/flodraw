import type { Team } from "@src/types/api";

export const teamSelectLabel = (team: Team) => {
  return team.ownerDisplayName?.trim() || team.name;
};
