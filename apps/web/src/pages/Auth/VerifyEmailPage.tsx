import { useEffect, useState } from "react";

import {
  authService,
  errorMessageForCode,
  toApiError,
  useSessionStore,
} from "@flodraw/contracts";
import { Button } from "@flodesk/grain";
import { AuthNotice, AuthShell, LoadingState } from "@flodraw/ui";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useSWRConfig } from "swr";

import { safeReturnTo } from "@src/utils/returnTo";

import { authPath } from "./authLinks";

export const VerifyEmailPage = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { mutate } = useSWRConfig();
  const setSession = useSessionStore((state) => state.setSession);
  const existingUser = useSessionStore((state) => state.user);
  const hasSession = Boolean(existingUser);
  const token = searchParams.get("token") ?? "";
  const [status, setStatus] = useState<"loading" | "success" | "error">(
    token ? "loading" : "error"
  );
  const [error, setError] = useState(() =>
    token ? "" : errorMessageForCode("verification_token_invalid")
  );
  const returnToPath = safeReturnTo(searchParams.get("returnTo"));

  useEffect(() => {
    if (!token) return;

    let cancelled = false;
    const confirm = async () => {
      try {
        await authService().confirmVerification(token);
        try {
          const result = await authService().me();
          setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams);
          await mutate("session.me", result, { revalidate: false });
        } catch {
          // The verification route is public, so a user may open the link
          // without the session cookie in this browser.
        }
        if (!cancelled) setStatus("success");
      } catch (err) {
        if (cancelled) return;
        setError(errorMessageForCode(toApiError(err).code));
        setStatus("error");
      }
    };

    void confirm();
    return () => {
      cancelled = true;
    };
  }, [mutate, setSession, token]);

  if (status === "loading") {
    return <LoadingState title="Verifying email" />;
  }

  return (
    <AuthShell
      title={status === "success" ? "Email verified" : "Verification failed"}
      subtitle={
        status === "success"
          ? "Your account is ready."
          : "Request a new verification email and try again."
      }
    >
      <AuthNotice tone={status === "success" ? "neutral" : "error"}>
        {status === "success" ? "Your email address has been verified." : error}
      </AuthNotice>
      {hasSession ? (
        <Button
          variant="accent"
          size="l"
          onClick={() => navigate(returnToPath, { replace: true })}
        >
          Continue to workspace
        </Button>
      ) : (
        <Link to={authPath("/login", searchParams)}>Sign in</Link>
      )}
    </AuthShell>
  );
};
