import type { AxiosInstance } from 'axios'

import type { PublicPage } from '../types'
import { apiClient } from './http'

export const pageService = (client: AxiosInstance = apiClient) => ({
  async getPublicPage(slug: string) {
    const { data } = await client.get<PublicPage>(`/public/pages/${slug}`)
    return data
  },
})
