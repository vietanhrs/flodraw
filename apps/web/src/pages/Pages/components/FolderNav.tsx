import { Button, IconPlus, Text } from "@flodesk/grain";
import { NavLink } from "react-router-dom";

import type { Folder } from "@src/types/api";

interface FolderNavProps {
  folders: Folder[];
  activeFolderId?: string | null;
  onCreateFolder: () => void;
}

export const FolderNav = ({
  folders,
  activeFolderId,
  onCreateFolder,
}: FolderNavProps) => (
  <aside className="pages-sidebar" aria-label="Folders">
    <div className="pages-sidebar__heading">
      <Text tag="h2" size="l" weight="medium" color="shade13">
        Pages
      </Text>
      <Button
        size="m"
        variant="neutral"
        icon={<IconPlus width={14} height={14} />}
        onClick={onCreateFolder}
      >
        Folder
      </Button>
    </div>
    <nav className="pages-folder-nav">
      <NavLink
        to="/pages"
        end
        className={!activeFolderId ? "active" : undefined}
      >
        All pages
      </NavLink>
      <NavLink to="/pages?published=true">Published</NavLink>
      {folders.map((folder) => (
        <NavLink
          key={folder.id}
          to={`/pages?folder=${folder.id}`}
          className={activeFolderId === folder.id ? "active" : undefined}
        >
          {folder.name}
        </NavLink>
      ))}
    </nav>
  </aside>
);
