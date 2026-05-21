import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import { fileURLToPath, URL } from 'node:url'

const appScopedAlias = () => ({
  name: 'app-scoped-alias',
  enforce: 'pre' as const,
  async resolveId(source: string, importer?: string) {
    const alias =
      source === '@src' || source.startsWith('@src/')
        ? '@src'
        : source === '@test' || source.startsWith('@test/')
          ? '@test'
          : null

    if (!alias) return null

    const normalizedImporter = importer?.replaceAll('\\', '/') ?? ''
    const appName = normalizedImporter.includes('/apps/admin/') ? 'admin' : 'web'
    const targetDir = alias === '@src' ? 'src' : 'test'
    const suffix = source.slice(alias.length).replace(/^\//, '')
    const targetPath = fileURLToPath(
      new URL(
        `./apps/${appName}/${targetDir}${suffix ? `/${suffix}` : ''}`,
        import.meta.url,
      ),
    )

    return this.resolve(targetPath, importer, { skipSelf: true })
  },
})

const reactPath = fileURLToPath(
  new URL('./node_modules/.bun/react@19.2.6/node_modules/react', import.meta.url),
)
const reactDomPath = fileURLToPath(
  new URL(
    './node_modules/.bun/react-dom@19.2.6+d86b59289c1a13ae/node_modules/react-dom',
    import.meta.url,
  ),
)

export default defineConfig({
  plugins: [appScopedAlias(), react()],
  resolve: {
    alias: [
      {
        find: '@flodesk/grain',
        replacement: fileURLToPath(
          new URL(
            './apps/admin/node_modules/@flodesk/grain/es/index.js',
            import.meta.url,
          ),
        ),
      },
      {
        find: '@flodraw/ui',
        replacement: fileURLToPath(
          new URL('./packages/ui/src/index.ts', import.meta.url),
        ),
      },
      {
        find: '@flodraw/contracts',
        replacement: fileURLToPath(
          new URL('./packages/contracts/src/index.ts', import.meta.url),
        ),
      },
      { find: /^react$/, replacement: reactPath },
      { find: /^react\/(.*)$/, replacement: `${reactPath}/$1.js` },
      { find: /^react-dom$/, replacement: reactDomPath },
      { find: /^react-dom\/(.*)$/, replacement: `${reactDomPath}/$1.js` },
    ],
    dedupe: ['react', 'react-dom'],
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./apps/admin/test/setup.ts', './apps/web/test/setup.ts'],
    globals: true,
    deps: {
      optimizer: {
        web: {
          include: [
            'react',
            'react-dom',
            'react-dom/client',
            '@testing-library/react',
            '@flodesk/grain',
          ],
        },
      },
    },
    coverage: {
      provider: 'v8',
      reporter: ['text', 'lcov'],
      include: [
        'apps/admin/src/components/**/*.{ts,tsx}',
        'apps/admin/src/pages/CategoriesPage.tsx',
        'apps/admin/src/pages/TemplatesPage.tsx',
        'apps/web/src/services/**/*.{ts,tsx}',
        'apps/web/src/hooks/useWorkspace.ts',
        'apps/web/src/state/workspaceStore.ts',
        'apps/web/src/pages/Editor/backendPageAdapter.ts',
        'apps/web/src/pages/Templates/templateCategories.ts',
      ],
      exclude: [
        '**/*.test.{ts,tsx}',
        'apps/admin/test/**',
        'apps/web/test/**',
      ],
      thresholds: {
        lines: 80,
        functions: 75,
        branches: 70,
        statements: 80,
      },
    },
  },
})
