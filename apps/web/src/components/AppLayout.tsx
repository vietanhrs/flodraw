import { Select } from "@flodesk/grain";
import { FlodeskLogo, UserMenu } from "@flodraw/ui";
import { useLogout, useSession } from "@flodraw/contracts";
import type { ReactNode } from "react";
import { NavLink, useMatch, useNavigate } from "react-router-dom";

import { useActiveTeam } from "@src/hooks/useWorkspace";
import { teamSelectLabel } from "@src/utils/teamLabels";

interface AppLayoutProps {
  children: ReactNode;
}

export const AppLayout = ({ children }: AppLayoutProps) => {
  const navigate = useNavigate();
  const logout = useLogout();
  const { user, teams } = useSession();
  const { activeTeam, activeTeamId, setActiveTeamId } = useActiveTeam(teams);
  const canEdit = activeTeam ? activeTeam.role !== "viewer" : false;
  const isEditorRoute = Boolean(useMatch("/pages/:pageId/editor"));
  const teamOptions = teams.map((team) => ({
    value: team.id,
    content: teamSelectLabel(team),
  }));

  if (!user) return null;

  return (
    <div className="app-shell">
      {isEditorRoute ? null : (
        <header className="app-header">
          <div className="app-header__left">
            <FlodeskLogo to="/pages" />
            <nav className="app-nav" aria-label="Primary navigation">
              <NavLink to="/pages">Pages</NavLink>
              {canEdit ? <NavLink to="/templates">Templates</NavLink> : null}
            </nav>
          </div>
          <div className="app-header__right">
            {teams.length > 1 ? (
              <div className="app-team-select">
                <Select
                  aria-label="Select team"
                  options={teamOptions}
                  value={activeTeamId ?? ""}
                  onChange={(option) => setActiveTeamId(String(option.value))}
                  menuWidth="240px"
                />
              </div>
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
      )}
      {children}
    </div>
  );
};
