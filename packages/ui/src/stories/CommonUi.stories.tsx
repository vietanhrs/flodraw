import { Button } from "@flodesk/grain";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";

import { AuthNotice, AuthShell } from "../auth/AuthShell";
import { SignupScreen } from "../auth/AuthForms";
import {
  CategorySidebar,
  type CategoryOption,
} from "../categories/CategoryControls";
import { UserMenu, type SessionUser } from "../session/UserMenu";
import { TemplatePreviewCard } from "../templates/TemplatePreview";

const categories: CategoryOption[] = [
  { id: "all", label: "All templates" },
  { id: "newsletter", label: "Newsletter" },
  { id: "sales", label: "Sales page" },
];

const user: SessionUser = {
  id: "user-1",
  email: "founder@flodraw.test",
  displayName: "Avery Stone",
  isAdmin: true,
};

const meta: Meta = {
  title: "Common UI/Foundation",
};

export default meta;

export const Auth: StoryObj = {
  render: () => (
    <AuthShell title="Sign in" subtitle="Welcome back to your workspace.">
      <AuthNotice>Use the same session cookie in admin and web.</AuthNotice>
      <Button variant="accent" size="l">
        Continue
      </Button>
    </AuthShell>
  ),
};

export const Signup: StoryObj = {
  render: () => (
    <SignupScreen
      values={{ displayName: "Avery Stone", email: "", password: "" }}
      onChange={() => undefined}
      onSubmit={() => undefined}
      onGoogle={() => undefined}
      inviteNotice="You are joining the Design team."
    />
  ),
};

export const SessionMenu: StoryObj = {
  render: () => <UserMenu user={user} onLogout={() => undefined} />,
};

export const CategoryNavigation: StoryObj = {
  render: () => <CategoryNavigationDemo />,
};

const CategoryNavigationDemo = () => {
  const [active, setActive] = useState("all");
  return (
    <CategorySidebar
      categories={categories}
      activeCategoryId={active}
      onChange={setActive}
    />
  );
};

export const TemplateCard: StoryObj = {
  render: () => (
    <TemplatePreviewCard
      title="Launch update"
      category={categories[1]}
      previewHtml="<main style='font-family: Arial; padding: 48px;'><h1>New collection</h1><p>Bring your launch story to life.</p></main>"
      actions={<Button size="m">Edit</Button>}
    />
  ),
};
