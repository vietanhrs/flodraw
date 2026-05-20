import useSWR from 'swr'

import { pageService } from '../services/pages'

export const usePublicPage = (slug?: string) =>
  useSWR(slug ? ['public-page', slug] : null, () =>
    pageService().getPublicPage(slug as string),
  )
