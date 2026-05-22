import type {
  Category,
  PageData,
  Template,
  UpsertCategoryPayload,
  UpsertTemplatePayload,
} from "@flodraw/contracts";

export interface CategoryFormValues {
  slug: string;
  name: string;
  sortOrder: string;
  isActive: boolean;
}

export interface TemplateFormValues {
  categoryId: string;
  slug: string;
  name: string;
  description: string;
  initialPageData: string;
  initialPageDataVersion: string;
  previewHtml: string;
  sortOrder: string;
  isActive: boolean;
}

export const emptyPageData: PageData = {
  backgroundColor: "#ffffff",
  paddingX: 24,
  paddingY: 32,
  rows: [],
};

export const normalizeSlug = (value: string) =>
  value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");

const parseOptionalNumber = (value: string) => {
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  const parsed = Number(trimmed);
  if (!Number.isFinite(parsed)) {
    throw new Error("Sort order must be a number.");
  }
  return parsed;
};

const parseRequiredNumber = (value: string, label: string) => {
  const parsed = Number(value);
  if (!Number.isInteger(parsed) || parsed < 0) {
    throw new Error(`${label} must be a non-negative integer.`);
  }
  return parsed;
};

export const categoryValuesFrom = (
  category?: Category | null
): CategoryFormValues => ({
  slug: category?.slug ?? "",
  name: category?.name ?? "",
  sortOrder:
    category?.sortOrder === undefined ? "" : String(category.sortOrder),
  isActive: category?.isActive ?? true,
});

export const templateValuesFrom = (
  template: Template | null | undefined,
  fallbackCategoryId = ""
): TemplateFormValues => ({
  categoryId: template?.categoryId ?? fallbackCategoryId,
  slug: template?.slug ?? "",
  name: template?.name ?? "",
  description: template?.description ?? "",
  initialPageData: JSON.stringify(
    template?.initialPageData ?? emptyPageData,
    null,
    2
  ),
  initialPageDataVersion: String(template?.initialPageDataVersion ?? 1),
  previewHtml: template?.previewHtml ?? "",
  sortOrder:
    template?.sortOrder === undefined ? "" : String(template.sortOrder),
  isActive: template?.isActive ?? true,
});

export const buildCategoryPayload = (
  values: CategoryFormValues
): UpsertCategoryPayload => {
  const slug = normalizeSlug(values.slug);
  if (!slug) throw new Error("Slug is required.");
  if (!values.name.trim()) throw new Error("Name is required.");

  return {
    slug,
    name: values.name.trim(),
    sortOrder: parseOptionalNumber(values.sortOrder),
    isActive: values.isActive,
  };
};

export const buildTemplatePayload = (
  values: TemplateFormValues
): UpsertTemplatePayload => {
  const slug = normalizeSlug(values.slug);
  if (!values.categoryId) throw new Error("Category is required.");
  if (!slug) throw new Error("Slug is required.");
  if (!values.name.trim()) throw new Error("Name is required.");

  let initialPageData: PageData;
  try {
    initialPageData = JSON.parse(values.initialPageData) as PageData;
  } catch {
    throw new Error("Initial PageData must be valid JSON.");
  }

  return {
    categoryId: values.categoryId,
    slug,
    name: values.name.trim(),
    description: values.description.trim() || null,
    initialPageData,
    initialPageDataVersion: parseRequiredNumber(
      values.initialPageDataVersion,
      "PageData version"
    ),
    previewHtml: values.previewHtml.trim() || null,
    sortOrder: parseOptionalNumber(values.sortOrder),
    isActive: values.isActive,
  };
};
