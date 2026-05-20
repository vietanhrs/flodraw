import useSWR from 'swr'

import { catalogService } from '../services/catalog'

export const useCategories = () =>
  useSWR('catalog.categories', () => catalogService().listCategories())

export const useTemplates = (categoryId?: string) =>
  useSWR(['catalog.templates', categoryId], () =>
    catalogService().listTemplates(categoryId),
  )
