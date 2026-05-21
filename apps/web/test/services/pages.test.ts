import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { pageService } from '@src/services/pages'
import type { Page, PageSummary, User } from '@src/types/api'

import { mockApiClient, primeCsrf } from '../testApiClient'

const user: User = {
  id: 'user-1',
  email: 'owner@flodraw.local',
  displayName: 'Owner',
  isEmailVerified: true,
}

const pageSummary: PageSummary = {
  id: 'page-1',
  teamId: 'team-1',
  folderIds: ['folder-1'],
  title: 'Launch page',
  publishedSlug: null,
  publishedUrl: null,
  previewHtml: null,
  updatedAt: '2026-05-21T00:00:00Z',
  updatedBy: user,
}

const page: Page = {
  ...pageSummary,
  pageData: { rows: [] },
  pageDataVersion: 1,
  createdAt: '2026-05-21T00:00:00Z',
  createdBy: user,
}

describe('pageService', () => {
  beforeEach(() => {
    sessionStorage.clear()
    primeCsrf()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('reads page lists and page details from backend endpoints', async () => {
    const { calls } = mockApiClient({
      'GET /pages': { pages: [pageSummary] },
      'GET /pages/page-1': page,
    })

    await expect(
      pageService.listPages({
        teamId: 'team-1',
        folderId: 'folder-1',
        published: true,
        q: 'launch',
      }),
    ).resolves.toEqual([pageSummary])
    await expect(pageService.getPage('page-1')).resolves.toEqual(page)

    expect(calls).toMatchObject([
      {
        method: 'get',
        url: '/pages',
        config: {
          params: {
            teamId: 'team-1',
            folderId: 'folder-1',
            published: true,
            q: 'launch',
          },
        },
      },
      { method: 'get', url: '/pages/page-1' },
    ])
  })

  it('writes page, publish, folder, and duplicate mutations through backend endpoints', async () => {
    const publishedPage = {
      ...page,
      publishedSlug: 'launch',
      publishedUrl: 'https://flodraw.local/p/launch',
    }
    const { calls } = mockApiClient({
      'POST /pages': page,
      'PATCH /pages/page-1': { ...page, title: 'Updated title' },
      'POST /pages/page-1/duplicate': { ...page, id: 'page-2' },
      'POST /pages/page-1/publish': publishedPage,
      'DELETE /pages/page-1/publish': page,
    })

    await pageService.createPage({ teamId: 'team-1', templateId: 'tpl-1' })
    await pageService.updatePage('page-1', { title: 'Updated title' })
    await pageService.duplicatePage('page-1', { title: 'Launch copy' })
    await pageService.publishPage('page-1', {
      slug: 'launch',
      pageData: { backgroundColor: '#fff', paddingX: 0, paddingY: 0, rows: [] },
      previewHtml: '<!doctype html><html></html>',
      collaborationUpdate: 'AQID',
    })
    await pageService.unpublishPage('page-1')
    await pageService.addToFolder('page-1', 'folder-1')
    await pageService.removeFromFolder('page-1', 'folder-1')
    await pageService.deletePage('page-1')

    expect(calls.map(({ method, url, body }) => ({ method, url, body }))).toEqual(
      [
        {
          method: 'post',
          url: '/pages',
          body: { teamId: 'team-1', templateId: 'tpl-1' },
        },
        {
          method: 'patch',
          url: '/pages/page-1',
          body: { title: 'Updated title' },
        },
        {
          method: 'post',
          url: '/pages/page-1/duplicate',
          body: { title: 'Launch copy' },
        },
        {
          method: 'post',
          url: '/pages/page-1/publish',
          body: {
            slug: 'launch',
            pageData: {
              backgroundColor: '#fff',
              paddingX: 0,
              paddingY: 0,
              rows: [],
            },
            previewHtml: '<!doctype html><html></html>',
            collaborationUpdate: 'AQID',
          },
        },
        { method: 'delete', url: '/pages/page-1/publish', body: undefined },
        {
          method: 'put',
          url: '/pages/page-1/folders/folder-1',
          body: undefined,
        },
        {
          method: 'delete',
          url: '/pages/page-1/folders/folder-1',
          body: undefined,
        },
        { method: 'delete', url: '/pages/page-1', body: undefined },
      ],
    )
  })
})
