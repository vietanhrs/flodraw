import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { templateService } from "@src/services/templates";

import { mockApiClient } from "../testApiClient";

describe("templateService", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("reads catalog categories and templates from backend endpoints", async () => {
    const category = {
      id: "cat-1",
      slug: "welcome",
      name: "Welcome",
      sortOrder: 1,
      isActive: true,
    };
    const template = {
      id: "tpl-1",
      categoryId: "cat-1",
      slug: "launch",
      name: "Launch",
      description: null,
      previewHtml: "<main>Preview</main>",
      sortOrder: 1,
    };
    const { calls } = mockApiClient({
      "GET /categories": { categories: [category] },
      "GET /templates": { templates: [template] },
      "GET /templates/tpl-1": {
        ...template,
        initialPageData: { rows: [] },
        initialPageDataVersion: 1,
        isActive: true,
      },
    });

    await expect(templateService.listCategories()).resolves.toEqual([category]);
    await expect(templateService.listTemplates("cat-1")).resolves.toEqual([
      template,
    ]);
    await expect(templateService.getTemplate("tpl-1")).resolves.toMatchObject({
      id: "tpl-1",
      initialPageDataVersion: 1,
    });

    expect(calls).toMatchObject([
      { method: "get", url: "/categories" },
      {
        method: "get",
        url: "/templates",
        config: { params: { categoryId: "cat-1" } },
      },
      { method: "get", url: "/templates/tpl-1" },
    ]);
  });
});
