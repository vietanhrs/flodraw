import type { ReactNode } from "react";

import { FlodeskLogo } from "./FlodeskLogo";

interface AuthShellProps {
  title: string;
  subtitle?: string;
  children: ReactNode;
  footer?: ReactNode;
  brandCopy?: string;
  logoTo?: string;
}

export const AuthShell = ({
  title,
  subtitle,
  children,
  footer,
  brandCopy = "Design emails and pages people love to get.",
  logoTo = "/",
}: AuthShellProps) => (
  <main className="fd-auth">
    <aside className="fd-auth__brand" aria-label="Flodesk">
      <FlodeskLogo to={logoTo} />
      <p className="fd-auth__brand-copy">{brandCopy}</p>
    </aside>

    <section className="fd-auth__form" aria-label={title}>
      <div className="fd-auth__panel">
        <div className="fd-auth__logo">
          <FlodeskLogo to={logoTo} />
        </div>
        <h1 className="fd-auth__title">{title}</h1>
        {subtitle ? <p className="fd-auth__subtitle">{subtitle}</p> : null}
        <div className="fd-auth__body">{children}</div>
        {footer ? <div className="fd-auth__footer">{footer}</div> : null}
      </div>
    </section>
  </main>
);

interface AuthNoticeProps {
  children: ReactNode;
  tone?: "neutral" | "error";
}

export const AuthNotice = ({ children, tone = "neutral" }: AuthNoticeProps) => (
  <div
    className={
      "fd-auth__notice" + (tone === "error" ? " fd-auth__notice--error" : "")
    }
    role={tone === "error" ? "alert" : "status"}
  >
    {children}
  </div>
);
