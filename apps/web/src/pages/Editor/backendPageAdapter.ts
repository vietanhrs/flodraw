import type { Page } from "@src/types/api";
import { createEmptyPage } from "./state/initialData";
import type { PageData } from "./state/types";

const pageLike = (value: unknown): value is Partial<PageData> =>
  typeof value === "object" && value !== null;

export const backendPageToEditorPage = (page: Page): PageData => {
  const fallback = createEmptyPage();
  const data = pageLike(page.pageData) ? page.pageData : {};

  return {
    ...fallback,
    ...data,
    title:
      typeof data.title === "string" && data.title.trim()
        ? data.title
        : page.title,
    rows: Array.isArray(data.rows) ? (data.rows as PageData["rows"]) : [],
  };
};

export const editorPageToBackendPageData = (
  page: PageData
): Record<string, unknown> => {
  const pageData = { ...page } as Record<string, unknown>;
  delete pageData.title;
  return pageData;
};
