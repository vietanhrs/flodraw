import { Button, Stack, Tab, TabGroup, Text } from "@flodesk/grain";
import { useState } from "react";

import {
  FlodeskLogo,
  HeaderShell,
  InlineErrorMessage,
  LoginScreen,
  NotAuthorizedScreen,
  type LoginFormValues,
} from "@flodraw/ui";
import {
  authService,
  errorMessageForCode,
  startGoogleSignIn,
  toApiError,
  useLogout,
  useSession,
  useSessionStore,
} from "@flodraw/contracts";
import { CategoriesPage } from "@src/pages/CategoriesPage";
import { TemplatesPage } from "@src/pages/TemplatesPage";
import {
  useAdminCategories,
  useAdminTemplates,
} from "@src/hooks/useAdminCatalog";

type AdminSection = "templates" | "categories";

const tabs: Array<{ id: AdminSection; label: string }> = [
  { id: "templates", label: "Templates" },
  { id: "categories", label: "Categories" },
];

const AdminAuthGate = () => {
  const session = useSession();
  const logout = useLogout();
  const setSession = useSessionStore((state) => state.setSession);
  const [loginValues, setLoginValues] = useState<LoginFormValues>({
    email: "",
    password: "",
  });
  const [isLoggingIn, setIsLoggingIn] = useState(false);
  const [loginError, setLoginError] = useState<string | null>(() => {
    const errorCode = new URLSearchParams(window.location.search).get("error");
    return errorCode ? errorMessageForCode(errorCode) : null;
  });

  if (session.isLoading) {
    return (
      <main className="admin-centered">
        <Text color="content2">Loading admin session...</Text>
      </main>
    );
  }

  if (!session.user) {
    const submitLogin = async (values: LoginFormValues) => {
      setIsLoggingIn(true);
      setLoginError(null);
      try {
        const result = await authService().login(values);
        await authService().csrf();
        setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams);
      } catch (error) {
        setLoginError(toApiError(error).message);
      } finally {
        setIsLoggingIn(false);
      }
    };

    return (
      <LoginScreen
        values={loginValues}
        onChange={setLoginValues}
        isSubmitting={isLoggingIn}
        error={loginError}
        onSubmit={submitLogin}
        onGoogle={() => {
          startGoogleSignIn({
            returnTo: new URL("/", window.location.origin).toString(),
          });
        }}
      />
    );
  }

  if (!session.isAdmin) return <NotAuthorizedScreen adminRequired />;

  return (
    <AdminWorkspace
      user={session.user}
      onLogout={() => {
        void logout();
      }}
    />
  );
};

const AdminWorkspace = ({
  user,
  onLogout,
}: {
  user: NonNullable<ReturnType<typeof useSession>["user"]>;
  onLogout: () => void;
}) => {
  const [section, setSection] = useState<AdminSection>("templates");
  const categories = useAdminCategories();
  const templates = useAdminTemplates();
  const hasError = categories.error || templates.error;

  return (
    <div className="fd-shell admin-shell">
      <HeaderShell brand={<FlodeskLogo />} user={user} onLogout={onLogout}>
        <TabGroup>
          {tabs.map((tab) => (
            <Tab
              key={tab.id}
              isActive={section === tab.id}
              onClick={() => setSection(tab.id)}
            >
              {tab.label}
            </Tab>
          ))}
        </TabGroup>
      </HeaderShell>
      <main className="admin-main">
        <Stack gap="l">
          <div className="admin-hero">
            <div>
              <Text tag="p" variant="caps" color="content2">
                flodraw admin
              </Text>
              <Text tag="h1" size="xxl" weight="medium" color="shade13">
                Content operations
              </Text>
            </div>
            <Button variant="neutral" onClick={() => setSection("templates")}>
              Review templates
            </Button>
          </div>

          {hasError ? (
            <InlineErrorMessage>
              Some admin data could not be refreshed.
            </InlineErrorMessage>
          ) : null}

          {section === "templates" ? (
            <TemplatesPage
              categories={categories.data}
              templates={templates.data}
              isLoading={categories.isLoading || templates.isLoading}
              error={templates.error}
            />
          ) : (
            <CategoriesPage
              categories={categories.data}
              isLoading={categories.isLoading}
              error={categories.error}
            />
          )}
        </Stack>
      </main>
    </div>
  );
};

export const AdminDashboard = () => <AdminAuthGate />;
