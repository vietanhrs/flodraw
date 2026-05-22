import type {
  IncomingTeamInvite,
  Team,
  TeamInvite,
  TeamMember,
  TeamRole,
} from "@src/types/api";

import { apiClient, runMutation } from "./api";

export const teamService = {
  async listMembers(teamId: string) {
    const { data } = await apiClient.get<{ members: TeamMember[] }>(
      `/teams/${teamId}/members`
    );
    return data.members;
  },

  async listInvites(teamId: string) {
    const { data } = await apiClient.get<{ invites: TeamInvite[] }>(
      `/teams/${teamId}/invites`
    );
    return data.invites;
  },

  async listIncomingInvites() {
    const { data } = await apiClient.get<{ invites: IncomingTeamInvite[] }>(
      "/invites/incoming"
    );
    return data.invites;
  },

  async inviteMember(payload: {
    teamId: string;
    email: string;
    role: Exclude<TeamRole, "owner">;
  }) {
    return runMutation(async () => {
      await apiClient.post(`/teams/${payload.teamId}/members`, {
        email: payload.email,
        role: payload.role,
      });
    });
  },

  async updateMemberRole(payload: {
    teamId: string;
    userId: string;
    role: Exclude<TeamRole, "owner">;
  }) {
    return runMutation(async () => {
      const { data } = await apiClient.patch<TeamMember>(
        `/teams/${payload.teamId}/members/${payload.userId}`,
        { role: payload.role }
      );
      return data;
    });
  },

  async removeMember(teamId: string, userId: string) {
    return runMutation(async () => {
      await apiClient.delete(`/teams/${teamId}/members/${userId}`);
    });
  },

  async cancelInvite(teamId: string, inviteId: string) {
    return runMutation(async () => {
      await apiClient.delete(`/teams/${teamId}/invites/${inviteId}`);
    });
  },

  async resendInvite(teamId: string, inviteId: string) {
    return runMutation(async () => {
      const { data } = await apiClient.post<TeamInvite>(
        `/teams/${teamId}/invites/${inviteId}/resend`
      );
      return data;
    });
  },

  async acceptInvite(token: string) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Team>("/invites/accept", {
        token,
      });
      return data;
    });
  },

  async acceptIncomingInvite(inviteId: string) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Team>(
        `/invites/${inviteId}/accept`
      );
      return data;
    });
  },
};
