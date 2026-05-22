import useSWR, { useSWRConfig } from "swr";

import { teamService } from "@src/services/teams";
import type { TeamRole } from "@src/types/api";

export const teamKeys = {
  members: (teamId?: string | null) =>
    teamId ? ["web.team.members", teamId] : null,
  invites: (teamId?: string | null) =>
    teamId ? ["web.team.invites", teamId] : null,
  incomingInvites: (enabled = true) =>
    enabled ? ["web.team.incomingInvites"] : null,
};

const isTeamKey = (key: unknown) =>
  Array.isArray(key) &&
  (key[0] === "web.team.members" ||
    key[0] === "web.team.invites" ||
    key[0] === "web.team.incomingInvites");

const sessionKey = "session.me";

export const useTeamMembers = (teamId?: string | null) =>
  useSWR(teamKeys.members(teamId), () => teamService.listMembers(teamId!));

export const useTeamInvites = (teamId?: string | null) =>
  useSWR(teamKeys.invites(teamId), () => teamService.listInvites(teamId!));

export const useIncomingTeamInvites = (enabled = true) =>
  useSWR(teamKeys.incomingInvites(enabled), () =>
    teamService.listIncomingInvites()
  );

export const useTeamMutations = () => {
  const { mutate } = useSWRConfig();
  const invalidate = async () => {
    await mutate(isTeamKey, undefined, { revalidate: true });
  };

  return {
    async inviteMember(payload: {
      teamId: string;
      email: string;
      role: Exclude<TeamRole, "owner">;
    }) {
      await teamService.inviteMember(payload);
      await invalidate();
    },

    async updateMemberRole(payload: {
      teamId: string;
      userId: string;
      role: Exclude<TeamRole, "owner">;
    }) {
      const member = await teamService.updateMemberRole(payload);
      await invalidate();
      return member;
    },

    async removeMember(teamId: string, userId: string) {
      await teamService.removeMember(teamId, userId);
      await invalidate();
    },

    async cancelInvite(teamId: string, inviteId: string) {
      await teamService.cancelInvite(teamId, inviteId);
      await invalidate();
    },

    async resendInvite(teamId: string, inviteId: string) {
      const invite = await teamService.resendInvite(teamId, inviteId);
      await invalidate();
      return invite;
    },

    async acceptInvite(token: string) {
      const team = await teamService.acceptInvite(token);
      await invalidate();
      await mutate(sessionKey, undefined, { revalidate: true });
      return team;
    },

    async acceptIncomingInvite(inviteId: string) {
      const team = await teamService.acceptIncomingInvite(inviteId);
      await invalidate();
      await mutate(sessionKey, undefined, { revalidate: true });
      return team;
    },
  };
};
