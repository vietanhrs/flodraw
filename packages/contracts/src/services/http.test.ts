import {
  AxiosError,
  AxiosHeaders,
  type AxiosAdapter,
  type AxiosResponse,
  type InternalAxiosRequestConfig,
} from 'axios'
import { beforeEach, describe, expect, it } from 'vitest'

import {
  createApiClient,
  CSRF_STORAGE_KEY,
  getStoredCsrfToken,
  setStoredCsrfToken,
} from './http'

// Build an axios adapter from a path → handler map. Handlers return
// either an [status, data] tuple (resolved as 2xx/4xx with that data)
// or a thrown AxiosError for transport-level failures. The adapter
// records every call so the test can assert ordering.
type Reply = [number, unknown]
type Handler = (config: InternalAxiosRequestConfig) => Reply

interface Call {
  method?: string
  url?: string
  headers: Record<string, unknown>
}

const buildAdapter = (
  routes: Record<string, Handler>,
): { adapter: AxiosAdapter; calls: Call[] } => {
  const calls: Call[] = []
  const adapter: AxiosAdapter = async (config) => {
    calls.push({
      method: config.method,
      url: config.url,
      headers: { ...(config.headers as Record<string, unknown>) },
    })
    const handler = routes[config.url ?? '']
    if (!handler) {
      throw new Error(`no route registered for ${config.url}`)
    }
    const [status, data] = handler(config)
    const response: AxiosResponse = {
      data,
      status,
      statusText: `${status}`,
      headers: {},
      config,
      request: {},
    }
    if (status >= 400) {
      throw new AxiosError(
        `request failed with status ${status}`,
        String(status),
        config,
        {},
        response,
      )
    }
    return response
  }
  return { adapter, calls }
}

const installAdapter = (
  client: ReturnType<typeof createApiClient>,
  adapter: AxiosAdapter,
) => {
  // axios accepts a string | AxiosAdapter | AxiosAdapter[]; assigning
  // a single function works at runtime even though the typings prefer
  // strings.
  ;(client.defaults as unknown as { adapter: AxiosAdapter }).adapter = adapter
}

const headerValue = (
  headers: Record<string, unknown>,
  name: string,
): string | undefined => {
  if (headers instanceof AxiosHeaders) {
    const v = headers.get(name)
    return typeof v === 'string' ? v : undefined
  }
  const v = headers[name]
  return typeof v === 'string' ? v : undefined
}

describe('createApiClient CSRF auto-refresh', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('refetches /auth/csrf on 403 csrf_invalid and retries once', async () => {
    setStoredCsrfToken('stale-token')
    const client = createApiClient({
      baseURL: '/v1',
      getCsrfToken: getStoredCsrfToken,
    })
    const { adapter, calls } = buildAdapter({
      '/folders': (config) => {
        const token = headerValue(
          config.headers as unknown as Record<string, unknown>,
          'X-CSRF-Token',
        )
        if (token === 'stale-token') {
          return [403, { code: 'csrf_invalid', message: 'invalid' }]
        }
        if (token === 'fresh-token') {
          return [201, { id: 'folder-1' }]
        }
        return [400, { code: 'invalid_input', message: 'no token' }]
      },
      '/auth/csrf': () => [200, { token: 'fresh-token' }],
    })
    installAdapter(client, adapter)

    const response = await client.post('/folders', { name: 'Marketing' })

    expect(response.status).toBe(201)
    expect(calls).toHaveLength(3)
    expect(calls[0]?.url).toBe('/folders')
    expect(calls[1]?.url).toBe('/auth/csrf')
    expect(calls[2]?.url).toBe('/folders')
    expect(
      headerValue(calls[2]?.headers ?? {}, 'X-CSRF-Token'),
    ).toBe('fresh-token')
    expect(sessionStorage.getItem(CSRF_STORAGE_KEY)).toBe('fresh-token')
  })

  it('does not retry on non-csrf 403s (e.g. admin_required)', async () => {
    setStoredCsrfToken('any-token')
    const client = createApiClient({
      baseURL: '/v1',
      getCsrfToken: getStoredCsrfToken,
    })
    const { adapter, calls } = buildAdapter({
      '/admin/templates': () => [
        403,
        { code: 'admin_required', message: 'nope' },
      ],
    })
    installAdapter(client, adapter)

    await expect(
      client.post('/admin/templates', { slug: 'x' }),
    ).rejects.toMatchObject({ response: { status: 403 } })
    expect(calls).toHaveLength(1)
    expect(
      calls.some((c) => c.url === '/auth/csrf'),
    ).toBe(false)
  })

  it('does not loop when /auth/csrf itself returns 403 csrf_invalid', async () => {
    setStoredCsrfToken('stale-token')
    const client = createApiClient({
      baseURL: '/v1',
      getCsrfToken: getStoredCsrfToken,
    })
    const { adapter, calls } = buildAdapter({
      '/auth/csrf': () => [
        403,
        { code: 'csrf_invalid', message: 'invalid' },
      ],
    })
    installAdapter(client, adapter)

    await expect(client.get('/auth/csrf')).rejects.toMatchObject({
      response: { status: 403 },
    })
    expect(calls).toHaveLength(1)
  })

  it('surfaces the original 403 when the refresh fails', async () => {
    setStoredCsrfToken('stale-token')
    const client = createApiClient({
      baseURL: '/v1',
      getCsrfToken: getStoredCsrfToken,
    })
    const { adapter } = buildAdapter({
      '/folders': () => [
        403,
        { code: 'csrf_invalid', message: 'invalid' },
      ],
      '/auth/csrf': () => [500, { code: 'internal_error', message: 'oops' }],
    })
    installAdapter(client, adapter)

    await expect(client.post('/folders', { name: 'x' })).rejects.toMatchObject({
      response: { status: 403, data: { code: 'csrf_invalid' } },
    })
  })

  it('only retries once even if the second attempt also 403s', async () => {
    setStoredCsrfToken('stale-token')
    const client = createApiClient({
      baseURL: '/v1',
      getCsrfToken: getStoredCsrfToken,
    })
    const { adapter, calls } = buildAdapter({
      '/folders': () => [
        403,
        { code: 'csrf_invalid', message: 'invalid' },
      ],
      '/auth/csrf': () => [200, { token: 'fresh-token' }],
    })
    installAdapter(client, adapter)

    await expect(client.post('/folders', { name: 'x' })).rejects.toMatchObject({
      response: { status: 403 },
    })
    const folderCalls = calls.filter((c) => c.url === '/folders')
    expect(folderCalls).toHaveLength(2) // initial + one retry, never a third
  })
})
