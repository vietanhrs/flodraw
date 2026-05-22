import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { AppProviders } from "@flodraw/ui";
import { TemplateForm } from "@src/components/TemplateForm";
import type { Category } from "@src/services/adminCatalog";

const categories: Category[] = [
  {
    id: "cat-1",
    slug: "newsletter",
    name: "Newsletter",
    sortOrder: 1,
    isActive: true,
  },
];

const renderForm = (onSubmit = vi.fn()) =>
  render(
    <AppProviders>
      <TemplateForm
        isOpen
        categories={categories}
        isSaving={false}
        onClose={vi.fn()}
        onSubmit={onSubmit}
      />
    </AppProviders>
  );

describe("TemplateForm", () => {
  it("submits template payloads from form fields", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn(async () => undefined);
    renderForm(onSubmit);

    await user.type(screen.getByLabelText("Name"), "Launch Page");
    await user.type(screen.getByLabelText("Slug"), "Launch Page");
    fireEvent.change(screen.getByLabelText("Initial PageData JSON"), {
      target: { value: '{"rows":[]}' },
    });
    await user.type(
      screen.getByLabelText("Preview HTML"),
      "<main>Launch</main>"
    );
    await user.click(screen.getByRole("button", { name: "Save template" }));

    expect(onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({
        categoryId: "cat-1",
        slug: "launch-page",
        name: "Launch Page",
        initialPageData: { rows: [] },
        previewHtml: "<main>Launch</main>",
        initialPageDataVersion: 1,
        isActive: true,
      })
    );
  });

  it("shows local validation for invalid PageData JSON", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn(async () => undefined);
    renderForm(onSubmit);

    await user.type(screen.getByLabelText("Name"), "Broken");
    await user.type(screen.getByLabelText("Slug"), "broken");
    fireEvent.change(screen.getByLabelText("Initial PageData JSON"), {
      target: { value: "{" },
    });
    await user.click(screen.getByRole("button", { name: "Save template" }));

    expect(onSubmit).not.toHaveBeenCalled();
    expect(
      screen.getByText("Initial PageData must be valid JSON.")
    ).toBeInTheDocument();
  });
});
