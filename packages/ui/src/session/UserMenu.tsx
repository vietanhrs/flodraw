import { useEffect, useRef, useState } from "react";

export interface SessionUser {
  id: string;
  email: string;
  displayName: string;
  avatarUrl?: string | null;
  isAdmin?: boolean;
}

interface UserMenuProps {
  user: SessionUser;
  onLogout: () => void;
  menuItems?: Array<{ label: string; onSelect: () => void }>;
}

const initialsFor = (name: string) =>
  name
    .split(" ")
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0])
    .join("")
    .toUpperCase() || "FD";

export const UserMenu = ({ user, onLogout, menuItems = [] }: UserMenuProps) => {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;

    const closeOnOutside = (event: MouseEvent) => {
      if (!ref.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    };

    document.addEventListener("mousedown", closeOnOutside);
    return () => document.removeEventListener("mousedown", closeOnOutside);
  }, [open]);

  return (
    <div className="fd-user-menu" ref={ref}>
      <button
        type="button"
        className="fd-user-menu__trigger"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Open user menu"
        onClick={() => setOpen((next) => !next)}
      >
        {user.avatarUrl ? (
          <img
            className="fd-user-menu__avatar"
            src={user.avatarUrl}
            alt=""
            width="40"
            height="40"
          />
        ) : (
          <span className="fd-user-menu__initials">
            {initialsFor(user.displayName)}
          </span>
        )}
      </button>

      {open ? (
        <div className="fd-user-menu__panel" role="menu">
          <div className="fd-user-menu__identity">
            <div className="fd-user-menu__name">{user.displayName}</div>
            <div className="fd-user-menu__email">{user.email}</div>
          </div>
          {menuItems.map((item) => (
            <button
              key={item.label}
              type="button"
              className="fd-menu-button"
              role="menuitem"
              onClick={() => {
                item.onSelect();
                setOpen(false);
              }}
            >
              {item.label}
            </button>
          ))}
          <button
            type="button"
            className="fd-menu-button"
            role="menuitem"
            onClick={onLogout}
          >
            Log out
          </button>
        </div>
      ) : null}
    </div>
  );
};

export const HeaderShell = ({
  brand,
  user,
  onLogout,
  children,
}: {
  brand: React.ReactNode;
  user: SessionUser;
  onLogout: () => void;
  children?: React.ReactNode;
}) => (
  <header className="fd-shell__header">
    {brand}
    <div>{children}</div>
    <UserMenu user={user} onLogout={onLogout} />
  </header>
);

export const NotAuthorizedScreen = ({
  adminRequired,
}: {
  adminRequired?: boolean;
}) => (
  <section className="fd-state">
    <div className="fd-state__inner">
      <h1 className="fd-state__title">
        {adminRequired ? "Admin access required" : "Not authorized"}
      </h1>
      <p className="fd-state__body">
        {adminRequired
          ? "Use an admin account to continue."
          : "You do not have permission to access this page."}
      </p>
    </div>
  </section>
);
