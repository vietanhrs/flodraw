/* eslint-disable react-refresh/only-export-components */
import { lazy } from "react";

import { LoadingState, SuspenseRoute } from "@flodraw/ui";
import { Navigate, Outlet, createBrowserRouter } from "react-router-dom";
import { useSession } from "@flodraw/contracts";

import { AppLayout } from "./components/AppLayout";
import { LoginPage } from "./pages/Auth/LoginPage";
import { PublicPage } from "./pages/PublicPage";

const PagesPage = lazy(() =>
  import("./pages/Pages/PagesPage").then((module) => ({
    default: module.PagesPage,
  }))
);

const Templates = lazy(() =>
  import("./pages/Templates").then((module) => ({ default: module.Templates }))
);

const Editor = lazy(() =>
  import("./pages/Editor").then((module) => ({ default: module.Editor }))
);

const TeamMembersPage = lazy(() =>
  import("./pages/Team/TeamMembersPage").then((module) => ({
    default: module.TeamMembersPage,
  }))
);

const ProtectedShell = () => {
  const { user, isLoading, error } = useSession();

  if (isLoading) return <LoadingState title="Loading workspace" />;
  if (error || !user) return <Navigate to="/login" replace />;

  return (
    <AppLayout>
      <Outlet />
    </AppLayout>
  );
};

export const router = createBrowserRouter([
  {
    path: "/login",
    element: <LoginPage />,
  },
  {
    path: "/p/:slug",
    element: <PublicPage />,
  },
  {
    path: "/",
    element: <ProtectedShell />,
    children: [
      { index: true, element: <Navigate to="pages" replace /> },
      {
        path: "pages",
        element: (
          <SuspenseRoute>
            <PagesPage />
          </SuspenseRoute>
        ),
      },
      {
        path: "pages/:pageId/editor",
        element: (
          <SuspenseRoute>
            <Editor />
          </SuspenseRoute>
        ),
      },
      {
        path: "templates",
        element: (
          <SuspenseRoute>
            <Templates />
          </SuspenseRoute>
        ),
      },
      {
        path: "account/team",
        element: (
          <SuspenseRoute>
            <TeamMembersPage />
          </SuspenseRoute>
        ),
      },
    ],
  },
]);
