import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { teamService } from '@src/services/teams'
import type { TeamInvite, TeamMember } from '@src/types/api'

import { mockApiClient, primeCsrf } from '../testApiClient'

const member: TeamMember = {
  user: {
    id: 'user-1',
    email: 'editor@flodraw.local',
    displayName: 'Editor',
    isEmailVerified: true,
  },
  role: 'editor',
  createdAt: '2026-05-21T00:00:00Z',
  updatedAt: '2026-05-21T00:00:00Z',
}

const invite: TeamInvite = {
  id: 'invite-1',
  teamId: 'team-1',
  email: 'viewer@flodraw.local',
  role: 'viewer',
  status: 'pending',
  expiresAt: '2026-05-28T00:00:00Z',
  acceptedAt: null,
  declinedAt: null,
  cancelledAt: null,
  lastSentAt: '2026-05-21T00:00:00Z',
  createdAt: '2026-05-21T00:00:00Z',
  updatedAt: '2026-05-21T00:00:00Z',
}

describe('teamService', () => {
  beforeEach(() => {
    sessionStorage.clear()
    primeCsrf()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('reads team members and pending invites', async () => {
    const { calls } = mockApiClient({
      'GET /teams/team-1/members': { members: [member] },
      'GET /teams/team-1/invites': { invites: [invite] },
    })

    await expect(teamService.listMembers('team-1')).resolves.toEqual([member])
    await expect(teamService.listInvites('team-1')).resolves.toEqual([invite])

    expect(calls).toMatchObject([
      { method: 'get', url: '/teams/team-1/members' },
      { method: 'get', url: '/teams/team-1/invites' },
    ])
  })

  it('writes collaborator management mutations to team endpoints', async () => {
    const { calls } = mockApiClient({
      'PATCH /teams/team-1/members/user-1': { ...member, role: 'viewer' },
      'POST /teams/team-1/invites/invite-1/resend': invite,
    })

    await teamService.inviteMember({
      teamId: 'team-1',
      email: 'viewer@flodraw.local',
      role: 'viewer',
    })
    await expect(
      teamService.updateMemberRole({
        teamId: 'team-1',
        userId: 'user-1',
        role: 'viewer',
      }),
    ).resolves.toMatchObject({ role: 'viewer' })
    await teamService.removeMember('team-1', 'user-1')
    await teamService.cancelInvite('team-1', 'invite-1')
    await expect(
      teamService.resendInvite('team-1', 'invite-1'),
    ).resolves.toEqual(invite)

    expect(calls.map(({ method, url, body }) => ({ method, url, body }))).toEqual(
      [
        {
          method: 'post',
          url: '/teams/team-1/members',
          body: { email: 'viewer@flodraw.local', role: 'viewer' },
        },
        {
          method: 'patch',
          url: '/teams/team-1/members/user-1',
          body: { role: 'viewer' },
        },
        {
          method: 'delete',
          url: '/teams/team-1/members/user-1',
          body: undefined,
        },
        {
          method: 'delete',
          url: '/teams/team-1/invites/invite-1',
          body: undefined,
        },
        {
          method: 'post',
          url: '/teams/team-1/invites/invite-1/resend',
          body: undefined,
        },
      ],
    )
  })
})
