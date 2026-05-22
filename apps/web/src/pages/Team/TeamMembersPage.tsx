import { useState } from "react";

import { Button, Select, Text, Toast } from "@flodesk/grain";
import { EmptyState, ErrorState, LoadingState } from "@flodraw/ui";
import { useSession } from "@flodraw/contracts";

import {
  useTeamInvites,
  useTeamMembers,
  useTeamMutations,
} from "@src/hooks/useTeamMembers";
import { useActiveTeam } from "@src/hooks/useWorkspace";
import { toApiError } from "@src/services/api";
import type { TeamRole } from "@src/types/api";

const roleOptions = [
  { value: "editor", content: "Editor" },
  { value: "viewer", content: "Viewer" },
];

export const TeamMembersPage = () => {
  const { teams, user } = useSession();
  const { activeTeam } = useActiveTeam(teams);
  const canManage = activeTeam?.role === "owner";
  const membersQuery = useTeamMembers(activeTeam?.id);
  const invitesQuery = useTeamInvites(canManage ? activeTeam?.id : null);
  const mutations = useTeamMutations();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Exclude<TeamRole, "owner">>("editor");
  const [isSubmitting, setSubmitting] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [feedbackVariant, setFeedbackVariant] = useState<"success" | "danger">(
    "success"
  );

  if (!activeTeam) {
    return <EmptyState title="No team selected" body="Select a team first." />;
  }

  if (membersQuery.error || (canManage && invitesQuery.error)) {
    return (
      <ErrorState
        title="Could not load team members"
        body="Refresh after the backend is reachable."
      />
    );
  }

  const invite = async () => {
    if (!email.trim()) return;
    setSubmitting(true);
    setFeedback("");
    try {
      await mutations.inviteMember({
        teamId: activeTeam.id,
        email: email.trim(),
        role,
      });
      setEmail("");
      setFeedbackVariant("success");
      setFeedback("Invitation sent.");
    } catch (err) {
      setFeedbackVariant("danger");
      setFeedback(toApiError(err).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <main className="team-root">
      <section className="team-hero">
        <Text tag="h1" size="xxl" weight="medium" color="shade13">
          Team member
        </Text>
        <Text tag="p" size="m" color="content2">
          Invite collaborators and manage access for {activeTeam.name}.
        </Text>
      </section>

      {canManage ? (
        <section className="team-panel" aria-label="Add collaborator">
          <Text tag="h2" size="l" weight="medium" color="shade13">
            Add collaborator
          </Text>
          <div className="team-invite-row">
            <input
              className="fd-input"
              type="email"
              placeholder="name@example.com"
              value={email}
              onChange={(event) => setEmail(event.currentTarget.value)}
            />
            <Select
              aria-label="Role"
              options={roleOptions}
              value={role}
              onChange={(option) =>
                setRole(option.value as Exclude<TeamRole, "owner">)
              }
            />
            <Button
              variant="accent"
              size="m"
              isDisabled={isSubmitting}
              hasSpinner={isSubmitting}
              onClick={() => {
                void invite();
              }}
            >
              Invite
            </Button>
          </div>
        </section>
      ) : null}

      <section className="team-panel" aria-label="Current members">
        <Text tag="h2" size="l" weight="medium" color="shade13">
          Members
        </Text>
        {membersQuery.isLoading ? (
          <LoadingState title="Loading members" />
        ) : (
          <div className="team-table">
            {(membersQuery.data ?? []).map((member) => (
              <div key={member.user.id} className="team-row">
                <div>
                  <Text tag="p" size="m" weight="medium" color="shade13">
                    {member.user.displayName}
                  </Text>
                  <Text tag="p" size="s" color="content2">
                    {member.user.email}
                  </Text>
                </div>
                <div className="team-row__actions">
                  <span className="team-role">{member.role}</span>
                  {canManage &&
                  member.role !== "owner" &&
                  member.user.id !== user?.id ? (
                    <Button
                      size="m"
                      variant="neutral"
                      onClick={() => {
                        void mutations.removeMember(
                          activeTeam.id,
                          member.user.id
                        );
                      }}
                    >
                      Remove
                    </Button>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {canManage ? (
        <section className="team-panel" aria-label="Pending invites">
          <Text tag="h2" size="l" weight="medium" color="shade13">
            Pending invites
          </Text>
          {(invitesQuery.data ?? []).length === 0 ? (
            <Text tag="p" size="m" color="content2">
              No pending invites.
            </Text>
          ) : (
            <div className="team-table">
              {(invitesQuery.data ?? []).map((inviteItem) => (
                <div key={inviteItem.id} className="team-row">
                  <div>
                    <Text tag="p" size="m" weight="medium" color="shade13">
                      {inviteItem.email}
                    </Text>
                    <Text tag="p" size="s" color="content2">
                      {inviteItem.role} · expires{" "}
                      {new Intl.DateTimeFormat(undefined, {
                        month: "short",
                        day: "numeric",
                      }).format(new Date(inviteItem.expiresAt))}
                    </Text>
                  </div>
                  <div className="team-row__actions">
                    <Button
                      size="m"
                      variant="neutral"
                      onClick={() => {
                        void mutations.resendInvite(
                          activeTeam.id,
                          inviteItem.id
                        );
                      }}
                    >
                      Resend
                    </Button>
                    <Button
                      size="m"
                      variant="neutral"
                      onClick={() => {
                        void mutations.cancelInvite(
                          activeTeam.id,
                          inviteItem.id
                        );
                      }}
                    >
                      Cancel
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      ) : null}

      <Toast
        isOpen={feedback.length > 0}
        variant={feedbackVariant}
        dismissTimeout={5000}
        onDismiss={() => setFeedback("")}
      >
        <span role="status">{feedback}</span>
      </Toast>
    </main>
  );
};
