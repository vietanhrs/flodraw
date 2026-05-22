import type { Category, Template, TemplateSummary } from "@src/types/api";

import { apiClient } from "./api";

export const templateService = {
  async listCategories() {
    const { data } = await apiClient.get<{ categories: Category[] }>(
      "/categories"
    );
    return data.categories;
  },

  async listTemplates(categoryId?: string) {
    const { data } = await apiClient.get<{ templates: TemplateSummary[] }>(
      "/templates",
      { params: categoryId ? { categoryId } : undefined }
    );
    return data.templates;
  },

  async getTemplate(templateId: string) {
    const { data } = await apiClient.get<Template>(`/templates/${templateId}`);
    return data;
  },
};
