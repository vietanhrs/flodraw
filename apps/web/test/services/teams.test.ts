import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { teamService } from "@src/services/teams";
import type {
  IncomingTeamInvite,
  Team,
  TeamInvite,
  TeamMember,
} from "@src/types/api";

import { mockApiClient, primeCsrf } from "../testApiClient";

const member: TeamMember = {
  user: {
    id: "user-1",
    email: "editor@flodraw.local",
    displayName: "Editor",
    isEmailVerified: true,
  },
  role: "editor",
  createdAt: "2026-05-21T00:00:00Z",
  updatedAt: "2026-05-21T00:00:00Z",
};

const invite: TeamInvite = {
  id: "invite-1",
  teamId: "team-1",
  email: "viewer@flodraw.local",
  role: "viewer",
  status: "pending",
  expiresAt: "2026-05-28T00:00:00Z",
  acceptedAt: null,
  declinedAt: null,
  cancelledAt: null,
  lastSentAt: "2026-05-21T00:00:00Z",
  createdAt: "2026-05-21T00:00:00Z",
  updatedAt: "2026-05-21T00:00:00Z",
};

const team: Team = {
  id: "team-2",
  name: "Design team",
  ownerUserId: "owner-1",
  role: "editor",
};

const incomingInvite: IncomingTeamInvite = {
  invite,
  team,
};

describe("teamService", () => {
  beforeEach(() => {
    sessionStorage.clear();
    primeCsrf();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("reads team members and pending invites", async () => {
    const { calls } = mockApiClient({
      "GET /teams/team-1/members": { members: [member] },
      "GET /teams/team-1/invites": { invites: [invite] },
      "GET /invites/incoming": { invites: [incomingInvite] },
    });

    await expect(teamService.listMembers("team-1")).resolves.toEqual([member]);
    await expect(teamService.listInvites("team-1")).resolves.toEqual([invite]);
    await expect(teamService.listIncomingInvites()).resolves.toEqual([
      incomingInvite,
    ]);

    expect(calls).toMatchObject([
      { method: "get", url: "/teams/team-1/members" },
      { method: "get", url: "/teams/team-1/invites" },
      { method: "get", url: "/invites/incoming" },
    ]);
  });

  it("writes collaborator management mutations to team endpoints", async () => {
    const { calls } = mockApiClient({
      "PATCH /teams/team-1/members/user-1": { ...member, role: "viewer" },
      "POST /teams/team-1/invites/invite-1/resend": invite,
      "POST /invites/accept": team,
      "POST /invites/invite-1/accept": team,
    });

    await teamService.inviteMember({
      teamId: "team-1",
      email: "viewer@flodraw.local",
      role: "viewer",
    });
    await expect(
      teamService.updateMemberRole({
        teamId: "team-1",
        userId: "user-1",
        role: "viewer",
      })
    ).resolves.toMatchObject({ role: "viewer" });
    await teamService.removeMember("team-1", "user-1");
    await teamService.cancelInvite("team-1", "invite-1");
    await expect(
      teamService.resendInvite("team-1", "invite-1")
    ).resolves.toEqual(invite);
    await expect(teamService.acceptInvite("invite-token")).resolves.toEqual(
      team
    );
    await expect(teamService.acceptIncomingInvite("invite-1")).resolves.toEqual(
      team
    );

    expect(
      calls.map(({ method, url, body }) => ({ method, url, body }))
    ).toEqual([
      {
        method: "post",
        url: "/teams/team-1/members",
        body: { email: "viewer@flodraw.local", role: "viewer" },
      },
      {
        method: "patch",
        url: "/teams/team-1/members/user-1",
        body: { role: "viewer" },
      },
      {
        method: "delete",
        url: "/teams/team-1/members/user-1",
        body: undefined,
      },
      {
        method: "delete",
        url: "/teams/team-1/invites/invite-1",
        body: undefined,
      },
      {
        method: "post",
        url: "/teams/team-1/invites/invite-1/resend",
        body: undefined,
      },
      {
        method: "post",
        url: "/invites/accept",
        body: { token: "invite-token" },
      },
      {
        method: "post",
        url: "/invites/invite-1/accept",
        body: undefined,
      },
    ]);
  });
});
