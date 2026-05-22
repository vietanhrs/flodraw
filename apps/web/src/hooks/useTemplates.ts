import useSWR from "swr";

import { templateService } from "@src/services/templates";

export const templateKeys = {
  categories: "web.categories",
  templates: (categoryId?: string) => `web.templates.${categoryId ?? "all"}`,
  template: (templateId?: string) =>
    templateId ? `web.template.${templateId}` : null,
};

export const useCategories = () =>
  useSWR(templateKeys.categories, () => templateService.listCategories());

export const useTemplates = (categoryId?: string) =>
  useSWR(templateKeys.templates(categoryId), () =>
    templateService.listTemplates(categoryId)
  );

export const useTemplate = (templateId?: string) =>
  useSWR(templateKeys.template(templateId), () =>
    templateService.getTemplate(templateId!)
  );
