import type { AxiosInstance } from 'axios'

import type { Category, TemplateSummary } from '../types'
import { apiClient } from './http'

export const catalogService = (client: AxiosInstance = apiClient) => ({
  async listCategories() {
    const { data } = await client.get<{ categories: Category[] }>(
      '/categories',
    )
    return data.categories
  },
  async listTemplates(categoryId?: string) {
    const { data } = await client.get<{ templates: TemplateSummary[] }>(
      '/templates',
      { params: categoryId ? { categoryId } : undefined },
    )
    return data.templates
  },
})
