import { useState } from "react";

import {
  authService,
  errorMessageForCode,
  startGoogleSignIn,
  toApiError,
  useSessionStore,
} from "@flodraw/contracts";
import { SignupScreen, type SignupFormValues } from "@flodraw/ui";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router-dom";
import { useSWRConfig } from "swr";

import { absoluteReturnTo, safeReturnTo } from "@src/utils/returnTo";

import { authPath } from "./authLinks";

export const SignupPage = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { mutate } = useSWRConfig();
  const setSession = useSessionStore((state) => state.setSession);
  const existingUser = useSessionStore((state) => state.user);
  const [values, setValues] = useState<SignupFormValues>({
    displayName: "",
    email: "",
    password: "",
  });
  const [error, setError] = useState(() =>
    searchParams.get("error")
      ? errorMessageForCode(searchParams.get("error") ?? "")
      : ""
  );
  const [isSubmitting, setSubmitting] = useState(false);
  const returnToPath = safeReturnTo(searchParams.get("returnTo"));
  const inviteToken = searchParams.get("inviteToken")?.trim() || undefined;

  if (existingUser) return <Navigate to={returnToPath} replace />;

  const submit = async (payload: SignupFormValues) => {
    setError("");
    setSubmitting(true);
    try {
      const result = await authService().signup({
        ...payload,
        inviteToken,
      });
      setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams);
      await mutate("session.me", result, { revalidate: false });
      const nextParams = new URLSearchParams({ email: result.user.email });
      if (returnToPath !== "/pages") nextParams.set("returnTo", returnToPath);
      navigate("/auth/email/check?" + nextParams.toString(), { replace: true });
    } catch (err) {
      const apiError = toApiError(err);
      setError(errorMessageForCode(apiError.code));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SignupScreen
      values={values}
      onChange={setValues}
      onSubmit={(nextValues) => {
        void submit(nextValues);
      }}
      isSubmitting={isSubmitting}
      error={error}
      inviteNotice={
        inviteToken
          ? "Create an account with the invited email to accept this team invitation."
          : undefined
      }
      onGoogle={() => {
        startGoogleSignIn({
          returnTo: absoluteReturnTo(returnToPath),
          inviteToken,
        });
      }}
      footer={
        <>
          Already have an account?{" "}
          <Link to={authPath("/login", searchParams)}>Sign in</Link>
        </>
      }
    />
  );
};
