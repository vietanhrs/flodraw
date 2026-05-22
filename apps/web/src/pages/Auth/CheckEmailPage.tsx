import { useState } from "react";

import {
  authService,
  errorMessageForCode,
  toApiError,
  useSessionStore,
} from "@flodraw/contracts";
import { Button } from "@flodesk/grain";
import { EmailVerificationScreen } from "@flodraw/ui";
import { Link, useNavigate, useSearchParams } from "react-router-dom";

import { safeReturnTo } from "@src/utils/returnTo";

import { authPath } from "./authLinks";

export const CheckEmailPage = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const user = useSessionStore((state) => state.user);
  const [isResending, setResending] = useState(false);
  const [error, setError] = useState("");
  const returnToPath = safeReturnTo(searchParams.get("returnTo"));
  const email = searchParams.get("email") ?? user?.email;

  const resend = async () => {
    if (!email) return;
    setError("");
    setResending(true);
    try {
      await authService().resendVerification(email);
    } catch (err) {
      setError(errorMessageForCode(toApiError(err).code));
    } finally {
      setResending(false);
    }
  };

  return (
    <EmailVerificationScreen
      email={email}
      onResend={user ? () => void resend() : undefined}
      isResending={isResending}
      error={error}
      footer={
        <>
          {user ? (
            <Button
              variant="neutral"
              size="l"
              onClick={() => navigate(returnToPath, { replace: true })}
            >
              Continue to workspace
            </Button>
          ) : (
            <Link to={authPath("/login", searchParams)}>Sign in</Link>
          )}
        </>
      }
    />
  );
};
