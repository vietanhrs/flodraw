import { useState } from "react";

import {
  authService,
  errorMessageForCode,
  startGoogleSignIn,
  toApiError,
  useSessionStore,
} from "@flodraw/contracts";
import { LoginScreen, type LoginFormValues } from "@flodraw/ui";
import { useSWRConfig } from "swr";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router-dom";

import { absoluteReturnTo, safeReturnTo } from "@src/utils/returnTo";

import { authPath } from "./authLinks";

export const LoginPage = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { mutate } = useSWRConfig();
  const setSession = useSessionStore((state) => state.setSession);
  const existingUser = useSessionStore((state) => state.user);
  const [values, setValues] = useState<LoginFormValues>({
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

  if (existingUser) return <Navigate to={returnToPath} replace />;

  const submit = async (payload: LoginFormValues) => {
    setError("");
    setSubmitting(true);
    try {
      const result = await authService().login(payload);
      setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams);
      await mutate("session.me", result, { revalidate: false });
      navigate(returnToPath, { replace: true });
    } catch (err) {
      const apiError = toApiError(err);
      setError(errorMessageForCode(apiError.code));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <LoginScreen
      values={values}
      onChange={setValues}
      onSubmit={(nextValues) => {
        void submit(nextValues);
      }}
      isSubmitting={isSubmitting}
      error={error}
      onGoogle={() => {
        startGoogleSignIn({
          returnTo: absoluteReturnTo(returnToPath),
          inviteToken: searchParams.get("inviteToken"),
        });
      }}
      footer={
        <>
          New to Flodraw?{" "}
          <Link to={authPath("/signup", searchParams)}>Create an account</Link>
        </>
      }
    />
  );
};
