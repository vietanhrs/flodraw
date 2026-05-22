import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { AppProviders } from "@flodraw/ui";
import { CategoryForm } from "@src/components/CategoryForm";

const renderForm = (onSubmit = vi.fn()) =>
  render(
    <AppProviders>
      <CategoryForm
        isOpen
        isSaving={false}
        onClose={vi.fn()}
        onSubmit={onSubmit}
      />
    </AppProviders>
  );

describe("CategoryForm", () => {
  it("submits normalized category values", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn(async () => undefined);
    renderForm(onSubmit);

    await user.type(screen.getByLabelText("Name"), "Sales Page");
    await user.type(screen.getByLabelText("Slug"), "Sales Page");
    await user.type(screen.getByLabelText("Sort order"), "12");
    await user.click(screen.getByRole("button", { name: "Save category" }));

    expect(onSubmit).toHaveBeenCalledWith({
      slug: "sales-page",
      name: "Sales Page",
      sortOrder: 12,
      isActive: true,
    });
  });

  it("keeps invalid values local and shows the validation error", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn(async () => undefined);
    renderForm(onSubmit);

    await user.type(screen.getByLabelText("Name"), "No slug");
    await user.click(screen.getByRole("button", { name: "Save category" }));

    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText("Slug is required.")).toBeInTheDocument();
  });
});
