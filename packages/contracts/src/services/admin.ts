import type { AxiosInstance } from 'axios'

import type {
  Category,
  Template,
  UpsertCategoryPayload,
  UpsertTemplatePayload,
} from '../types'
import { authService } from './auth'
import { apiClient } from './http'

const ensureMutationToken = async (client: AxiosInstance) => {
  await authService(client).ensureCsrf()
}

export const adminService = (client: AxiosInstance = apiClient) => ({
  async listCategories() {
    const { data } = await client.get<{ categories: Category[] }>(
      '/admin/categories',
    )
    return data.categories
  },
  async createCategory(payload: UpsertCategoryPayload) {
    await ensureMutationToken(client)
    const { data } = await client.post<Category>('/admin/categories', payload)
    return data
  },
  async updateCategory(id: string, payload: UpsertCategoryPayload) {
    await ensureMutationToken(client)
    const { data } = await client.patch<Category>(
      `/admin/categories/${id}`,
      payload,
    )
    return data
  },
  async deactivateCategory(id: string) {
    await ensureMutationToken(client)
    await client.delete(`/admin/categories/${id}`)
  },
  async listTemplates() {
    const { data } = await client.get<{ templates: Template[] }>(
      '/admin/templates',
    )
    return data.templates
  },
  async getTemplate(id: string) {
    const { data } = await client.get<Template>(`/admin/templates/${id}`)
    return data
  },
  async createTemplate(payload: UpsertTemplatePayload) {
    await ensureMutationToken(client)
    const { data } = await client.post<Template>('/admin/templates', payload)
    return data
  },
  async updateTemplate(id: string, payload: UpsertTemplatePayload) {
    await ensureMutationToken(client)
    const { data } = await client.patch<Template>(
      `/admin/templates/${id}`,
      payload,
    )
    return data
  },
  async deactivateTemplate(id: string) {
    await ensureMutationToken(client)
    await client.delete(`/admin/templates/${id}`)
  },
})
