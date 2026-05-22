import type { Category } from "@src/types/api";

export const ALL_CATEGORY_ID = "all";

export const allCategoryOption: Category = {
  id: ALL_CATEGORY_ID,
  slug: ALL_CATEGORY_ID,
  name: "All templates",
  sortOrder: 0,
  isActive: true,
};
