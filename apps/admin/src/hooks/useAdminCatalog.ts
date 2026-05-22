import { adminService } from "@flodraw/contracts";
import type {
  UpsertCategoryPayload,
  UpsertTemplatePayload,
} from "@flodraw/contracts";
import useSWR, { useSWRConfig } from "swr";

export const adminCatalogKeys = {
  categories: "admin.categories",
  templates: "admin.templates",
};

export const useAdminCategories = () =>
  useSWR(adminCatalogKeys.categories, () => adminService().listCategories());

export const useAdminTemplates = () =>
  useSWR(adminCatalogKeys.templates, () => adminService().listTemplates());

export const useAdminCatalogMutations = () => {
  const { mutate } = useSWRConfig();

  const refreshCatalog = async () => {
    await Promise.all([
      mutate(adminCatalogKeys.categories),
      mutate(adminCatalogKeys.templates),
    ]);
  };

  return {
    async saveCategory(id: string | undefined, payload: UpsertCategoryPayload) {
      const service = adminService();
      const category = id
        ? await service.updateCategory(id, payload)
        : await service.createCategory(payload);
      await refreshCatalog();
      return category;
    },
    async deactivateCategory(id: string) {
      await adminService().deactivateCategory(id);
      await refreshCatalog();
    },
    async saveTemplate(id: string | undefined, payload: UpsertTemplatePayload) {
      const service = adminService();
      const template = id
        ? await service.updateTemplate(id, payload)
        : await service.createTemplate(payload);
      await mutate(adminCatalogKeys.templates);
      return template;
    },
    async deactivateTemplate(id: string) {
      await adminService().deactivateTemplate(id);
      await mutate(adminCatalogKeys.templates);
    },
  };
};
