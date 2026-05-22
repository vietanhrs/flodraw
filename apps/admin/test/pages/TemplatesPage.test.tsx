import { SWRConfig } from "swr";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { AppProviders } from "@flodraw/ui";
import { TemplatesPage } from "@src/pages/TemplatesPage";
import type { Category, Template } from "@src/services/adminCatalog";

const saveTemplate = vi.fn(async () => undefined);
const deactivateTemplate = vi.fn(async () => undefined);

vi.mock("@src/hooks/useAdminCatalog", () => ({
  useAdminCatalogMutations: () => ({
    saveTemplate,
    deactivateTemplate,
  }),
}));

const categories: Category[] = [
  {
    id: "cat-news",
    slug: "newsletter",
    name: "Newsletter",
    sortOrder: 1,
    isActive: true,
  },
  {
    id: "cat-sales",
    slug: "sales-page",
    name: "Sales page",
    sortOrder: 2,
    isActive: true,
  },
];

const templates: Template[] = [
  {
    id: "tpl-1",
    categoryId: "cat-news",
    slug: "weekly-note",
    name: "Weekly note",
    description: "Newsletter layout",
    previewHtml: "<main>Weekly</main>",
    isActive: true,
    initialPageData: { rows: [] },
    initialPageDataVersion: 1,
    sortOrder: 1,
  },
  {
    id: "tpl-2",
    categoryId: "cat-sales",
    slug: "launch-page",
    name: "Launch page",
    description: "Sales layout",
    previewHtml: "<main>Launch</main>",
    isActive: false,
    initialPageData: { rows: [] },
    initialPageDataVersion: 1,
    sortOrder: 2,
  },
];

const renderPage = () =>
  render(
    <SWRConfig value={{ provider: () => new Map() }}>
      <AppProviders>
        <TemplatesPage categories={categories} templates={templates} />
      </AppProviders>
    </SWRConfig>
  );

describe("TemplatesPage", () => {
  it("renders template cards with status and category labels", () => {
    renderPage();

    expect(screen.getByText("Weekly note")).toBeInTheDocument();
    expect(screen.getByText("Launch page")).toBeInTheDocument();
    expect(screen.getByText("Newsletter")).toBeInTheDocument();
    expect(screen.getByText("Inactive")).toBeInTheDocument();
  });

  it("renders PageData previews when template preview HTML is absent", () => {
    render(
      <SWRConfig value={{ provider: () => new Map() }}>
        <AppProviders>
          <TemplatesPage
            categories={categories}
            templates={[
              {
                ...templates[0],
                previewHtml: null,
                initialPageData: {
                  rows: [
                    {
                      blocks: [{ text: "Preview rendered from PageData" }],
                    },
                  ],
                },
              },
            ]}
          />
        </AppProviders>
      </SWRConfig>
    );

    expect(
      screen.getByText("Preview rendered from PageData")
    ).toBeInTheDocument();
  });

  it("does not crash when PageData rows are not an array", () => {
    expect(() =>
      render(
        <SWRConfig value={{ provider: () => new Map() }}>
          <AppProviders>
            <TemplatesPage
              categories={categories}
              templates={[
                {
                  ...templates[0],
                  previewHtml: null,
                  initialPageData: { rows: {} } as never,
                },
              ]}
            />
          </AppProviders>
        </SWRConfig>
      )
    ).not.toThrow();
  });

  it("does not crash when PageData blocks or columns are not arrays", () => {
    for (const initialPageData of [
      { rows: [{ blocks: {} }] },
      { rows: [{ columns: {} }] },
      { rows: [{ blocks: [null] }] },
      { rows: [{ columns: [null] }] },
      { rows: [{ blocks: [{ html: {} }] }] },
      { rows: [{ blocks: [{ text: {} }] }] },
      { rows: [{ blocks: [{ type: {} }] }] },
    ]) {
      const { unmount } = render(
        <SWRConfig value={{ provider: () => new Map() }}>
          <AppProviders>
            <TemplatesPage
              categories={categories}
              templates={[
                {
                  ...templates[0],
                  previewHtml: null,
                  initialPageData: initialPageData as never,
                },
              ]}
            />
          </AppProviders>
        </SWRConfig>
      );

      expect(screen.getByText("Weekly note")).toBeInTheDocument();
      unmount();
    }
  });

  it("filters templates by search query", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(screen.getByLabelText("Search"), "launch");

    expect(screen.queryByText("Weekly note")).not.toBeInTheDocument();
    expect(screen.getByText("Launch page")).toBeInTheDocument();
  });

  it("deactivates templates through the confirm dialog", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(
      screen.getByRole("button", { name: "Deactivate Weekly note" })
    );
    await user.click(screen.getByRole("button", { name: "Deactivate" }));

    expect(deactivateTemplate).toHaveBeenCalledWith("tpl-1");
  });

  it("edits templates through the modal flow", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(screen.getByRole("button", { name: "Edit Weekly note" }));
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Weekly digest");
    await user.click(screen.getByRole("button", { name: "Save template" }));

    expect(saveTemplate).toHaveBeenCalledWith(
      "tpl-1",
      expect.objectContaining({
        slug: "weekly-note",
        name: "Weekly digest",
        categoryId: "cat-news",
      })
    );
  });

  it("shows empty guidance when no categories exist", () => {
    render(
      <SWRConfig value={{ provider: () => new Map() }}>
        <AppProviders>
          <TemplatesPage categories={[]} templates={[]} />
        </AppProviders>
      </SWRConfig>
    );

    expect(screen.getByText("No templates found")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New template" })).toBeDisabled();
  });
});
