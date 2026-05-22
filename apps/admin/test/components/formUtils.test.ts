import { describe, expect, it } from "vitest";

import {
  buildCategoryPayload,
  buildTemplatePayload,
  categoryValuesFrom,
  normalizeSlug,
  templateValuesFrom,
} from "@src/components/formUtils";

describe("formUtils", () => {
  it("normalizes slugs for backend payloads", () => {
    expect(normalizeSlug("  Launch Update! 2026 ")).toBe("launch-update-2026");
  });

  it("builds category payloads and trims names", () => {
    expect(
      buildCategoryPayload({
        slug: "Sales Page",
        name: " Sales page ",
        sortOrder: "4",
        isActive: true,
      })
    ).toEqual({
      slug: "sales-page",
      name: "Sales page",
      sortOrder: 4,
      isActive: true,
    });
  });

  it("rejects invalid category payloads", () => {
    expect(() =>
      buildCategoryPayload({
        slug: "",
        name: "Missing slug",
        sortOrder: "",
        isActive: true,
      })
    ).toThrow("Slug is required.");
    expect(() =>
      buildCategoryPayload({
        slug: "ok",
        name: "OK",
        sortOrder: "later",
        isActive: true,
      })
    ).toThrow("Sort order must be a number.");
  });

  it("builds template payloads from JSON fields", () => {
    expect(
      buildTemplatePayload({
        categoryId: "cat-1",
        slug: "Welcome Flow",
        name: " Welcome flow ",
        description: "",
        initialPageData: '{"rows":[]}',
        initialPageDataVersion: "2",
        previewHtml: " <main>Preview</main> ",
        sortOrder: "",
        isActive: false,
      })
    ).toEqual({
      categoryId: "cat-1",
      slug: "welcome-flow",
      name: "Welcome flow",
      description: null,
      initialPageData: { rows: [] },
      initialPageDataVersion: 2,
      previewHtml: "<main>Preview</main>",
      sortOrder: undefined,
      isActive: false,
    });
  });

  it("rejects invalid template payloads", () => {
    const values = templateValuesFrom(null);
    expect(() => buildTemplatePayload(values)).toThrow("Category is required.");
    expect(() =>
      buildTemplatePayload({
        ...values,
        categoryId: "cat-1",
        slug: "bad-json",
        name: "Bad JSON",
        initialPageData: "{",
      })
    ).toThrow("Initial PageData must be valid JSON.");
  });

  it("maps existing entities back to form values", () => {
    expect(
      categoryValuesFrom({
        id: "cat-1",
        slug: "newsletter",
        name: "Newsletter",
        sortOrder: 7,
        isActive: false,
      })
    ).toMatchObject({ sortOrder: "7", isActive: false });
    expect(
      templateValuesFrom(
        {
          id: "tpl-1",
          categoryId: "cat-1",
          slug: "launch",
          name: "Launch",
          description: null,
          previewHtml: null,
          isActive: true,
          sortOrder: 2,
          initialPageData: { rows: [] },
          initialPageDataVersion: 3,
        },
        "fallback"
      )
    ).toMatchObject({ categoryId: "cat-1", initialPageDataVersion: "3" });
  });
});
