import { beforeEach, describe, expect, it, vi } from 'vitest'

import { adminService } from './admin'
import type { UpsertTemplatePayload } from '../types'

const createClient = () => {
  const calls: Array<{ method: string; url: string; body?: unknown }> = []
  return {
    calls,
    client: {
      get: vi.fn(async (url: string) => {
        calls.push({ method: 'get', url })
        if (url === '/auth/csrf') return { data: { token: 'csrf-token' } }
        if (url === '/admin/categories') return { data: { categories: [] } }
        if (url === '/admin/templates') return { data: { templates: [] } }
        return { data: { id: 'template-1' } }
      }),
      post: vi.fn(async (url: string, body?: unknown) => {
        calls.push({ method: 'post', url, body })
        return { data: { id: 'created', ...(body as object) } }
      }),
      patch: vi.fn(async (url: string, body?: unknown) => {
        calls.push({ method: 'patch', url, body })
        return { data: { id: 'updated', ...(body as object) } }
      }),
      delete: vi.fn(async (url: string) => {
        calls.push({ method: 'delete', url })
        return { data: undefined }
      }),
    },
  }
}

describe('adminService', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('reads admin catalog endpoints', async () => {
    const { client, calls } = createClient()
    await adminService(client as never).listCategories()
    await adminService(client as never).listTemplates()
    await adminService(client as never).getTemplate('template-1')

    expect(calls).toEqual([
      { method: 'get', url: '/admin/categories' },
      { method: 'get', url: '/admin/templates' },
      { method: 'get', url: '/admin/templates/template-1' },
    ])
  })

  it('ensures csrf before category mutations', async () => {
    const { client, calls } = createClient()
    const payload = {
      slug: 'newsletter',
      name: 'Newsletter',
      sortOrder: 10,
      isActive: true,
    }

    await adminService(client as never).createCategory(payload)
    await adminService(client as never).updateCategory('cat-1', payload)
    await adminService(client as never).deactivateCategory('cat-1')

    expect(calls).toEqual([
      { method: 'get', url: '/auth/csrf' },
      { method: 'post', url: '/admin/categories', body: payload },
      { method: 'patch', url: '/admin/categories/cat-1', body: payload },
      { method: 'delete', url: '/admin/categories/cat-1' },
    ])
  })

  it('writes template mutations to admin template endpoints', async () => {
    const { client, calls } = createClient()
    const payload: UpsertTemplatePayload = {
      categoryId: 'cat-1',
      slug: 'launch',
      name: 'Launch',
      initialPageData: { rows: [] },
      initialPageDataVersion: 1,
      previewHtml: null,
      description: null,
      isActive: true,
    }

    await adminService(client as never).createTemplate(payload)
    await adminService(client as never).updateTemplate('tpl-1', payload)
    await adminService(client as never).deactivateTemplate('tpl-1')

    expect(calls).toEqual([
      { method: 'get', url: '/auth/csrf' },
      { method: 'post', url: '/admin/templates', body: payload },
      { method: 'patch', url: '/admin/templates/tpl-1', body: payload },
      { method: 'delete', url: '/admin/templates/tpl-1' },
    ])
  })
})
