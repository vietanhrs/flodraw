import useSWR, { useSWRConfig } from 'swr'

import type {
  UpsertCategoryPayload,
  UpsertTemplatePayload,
} from '../types'
import { adminService } from '../services/admin'

export const adminKeys = {
  categories: 'admin.categories',
  templates: 'admin.templates',
  template: (id: string) => ['admin.template', id] as const,
}

export const useAdminCategories = () =>
  useSWR(adminKeys.categories, () => adminService().listCategories())

export const useAdminTemplates = () =>
  useSWR(adminKeys.templates, () => adminService().listTemplates())

export const useAdminTemplate = (id?: string) =>
  useSWR(id ? adminKeys.template(id) : null, () =>
    adminService().getTemplate(id ?? ''),
  )

export const useAdminCatalogMutations = () => {
  const { mutate } = useSWRConfig()

  return {
    async saveCategory(id: string | undefined, payload: UpsertCategoryPayload) {
      const service = adminService()
      const category = id
        ? await service.updateCategory(id, payload)
        : await service.createCategory(payload)
      await mutate(adminKeys.categories)
      return category
    },
    async deactivateCategory(id: string) {
      await adminService().deactivateCategory(id)
      await mutate(adminKeys.categories)
      await mutate(adminKeys.templates)
    },
    async saveTemplate(id: string | undefined, payload: UpsertTemplatePayload) {
      const service = adminService()
      const template = id
        ? await service.updateTemplate(id, payload)
        : await service.createTemplate(payload)
      await mutate(adminKeys.templates)
      if (id) await mutate(adminKeys.template(id))
      return template
    },
    async deactivateTemplate(id: string) {
      await adminService().deactivateTemplate(id)
      await mutate(adminKeys.templates)
      await mutate(adminKeys.template(id))
    },
  }
}
