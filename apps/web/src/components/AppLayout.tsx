import { FlodeskLogo, UserMenu } from "@flodraw/ui";
import { useLogout, useSession } from "@flodraw/contracts";
import type { ReactNode } from "react";
import { NavLink, useNavigate } from "react-router-dom";

import { useActiveTeam } from "@src/hooks/useWorkspace";

interface AppLayoutProps {
  children: ReactNode;
}

export const AppLayout = ({ children }: AppLayoutProps) => {
  const navigate = useNavigate();
  const logout = useLogout();
  const { user, teams } = useSession();
  const { activeTeam, activeTeamId, setActiveTeamId } = useActiveTeam(teams);
  const canEdit = activeTeam ? activeTeam.role !== "viewer" : false;

  if (!user) return null;

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="app-header__left">
          <FlodeskLogo to="/pages" />
          <nav className="app-nav" aria-label="Primary navigation">
            <NavLink to="/pages">Pages</NavLink>
            {canEdit ? <NavLink to="/templates">Templates</NavLink> : null}
            <a href="/pages" aria-disabled="true">
              Workflows
            </a>
            <a href="/pages" aria-disabled="true">
              Checkouts
            </a>
            <a href="/pages" aria-disabled="true">
              Audience
            </a>
            <a href="/pages" aria-disabled="true">
              Analytics
            </a>
          </nav>
        </div>
        <div className="app-header__right">
          {teams.length > 1 ? (
            <select
              className="app-team-select"
              aria-label="Select team"
              value={activeTeamId ?? ""}
              onChange={(event) => setActiveTeamId(event.currentTarget.value)}
            >
              {teams.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </select>
          ) : null}
          <UserMenu
            user={user}
            onLogout={() => {
              void logout().then(() => navigate("/login", { replace: true }));
            }}
            menuItems={[
              {
                label: "Team member",
                onSelect: () => navigate("/account/team"),
              },
            ]}
          />
        </div>
      </header>
      {children}
    </div>
  );
};
