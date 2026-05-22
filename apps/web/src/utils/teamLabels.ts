import type { Team } from "@src/types/api";

export const teamSelectLabel = (team: Team, teams: Team[]) => {
  const hasDuplicateName = teams.some(
    (otherTeam) => otherTeam.id !== team.id && otherTeam.name === team.name
  );
  return hasDuplicateName ? `${team.name} (${team.role})` : team.name;
};
