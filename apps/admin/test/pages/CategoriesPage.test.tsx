import { SWRConfig } from "swr";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { AppProviders } from "@flodraw/ui";
import { CategoriesPage } from "@src/pages/CategoriesPage";
import type { Category } from "@src/services/adminCatalog";

const saveCategory = vi.fn(async () => undefined);
const deactivateCategory = vi.fn(async () => undefined);

vi.mock("@src/hooks/useAdminCatalog", () => ({
  useAdminCatalogMutations: () => ({
    saveCategory,
    deactivateCategory,
  }),
}));

const categories: Category[] = [
  {
    id: "cat-1",
    slug: "newsletter",
    name: "Newsletter",
    sortOrder: 1,
    isActive: true,
  },
];

const renderPage = () =>
  render(
    <SWRConfig value={{ provider: () => new Map() }}>
      <AppProviders>
        <CategoriesPage categories={categories} />
      </AppProviders>
    </SWRConfig>
  );

describe("CategoriesPage", () => {
  it("renders category rows", () => {
    renderPage();

    expect(screen.getByText("Newsletter")).toBeInTheDocument();
    expect(screen.getByText("newsletter")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
  });

  it("creates a category through the modal flow", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(screen.getByRole("button", { name: "New category" }));
    await user.type(screen.getByLabelText("Name"), "Sales page");
    await user.type(screen.getByLabelText("Slug"), "sales page");
    await user.click(screen.getByRole("button", { name: "Save category" }));

    expect(saveCategory).toHaveBeenCalledWith(
      undefined,
      expect.objectContaining({ slug: "sales-page", name: "Sales page" })
    );
  });

  it("edits a category through the modal flow", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(screen.getByRole("button", { name: "Edit Newsletter" }));
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Weekly newsletter");
    await user.click(screen.getByRole("button", { name: "Save category" }));

    expect(saveCategory).toHaveBeenCalledWith(
      "cat-1",
      expect.objectContaining({
        slug: "newsletter",
        name: "Weekly newsletter",
      })
    );
  });

  it("deactivates a category through the confirm dialog", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(
      screen.getByRole("button", { name: "Deactivate Newsletter" })
    );
    await user.click(screen.getByRole("button", { name: "Deactivate" }));

    expect(deactivateCategory).toHaveBeenCalledWith("cat-1");
  });

  it("shows empty state when the category list is empty", () => {
    render(
      <SWRConfig value={{ provider: () => new Map() }}>
        <AppProviders>
          <CategoriesPage categories={[]} />
        </AppProviders>
      </SWRConfig>
    );

    expect(screen.getByText("No categories yet")).toBeInTheDocument();
  });
});
