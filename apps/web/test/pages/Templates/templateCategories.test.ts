import { describe, expect, it } from "vitest";

import {
  ALL_CATEGORY_ID,
  allCategoryOption,
} from "@src/pages/Templates/templateCategories";

describe("template category options", () => {
  it("adds an all-templates option that is not tied to backend category data", () => {
    expect(ALL_CATEGORY_ID).toBe("all");
    expect(allCategoryOption).toMatchObject({
      id: "all",
      slug: "all",
      name: "All templates",
      isActive: true,
    });
  });
});
