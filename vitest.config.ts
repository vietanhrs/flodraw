import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@flodesk/grain': fileURLToPath(
        new URL(
          './apps/admin/node_modules/@flodesk/grain/es/index.js',
          import.meta.url,
        ),
      ),
      '@flodraw/ui': fileURLToPath(
        new URL('./packages/ui/src/index.ts', import.meta.url),
      ),
      '@flodraw/contracts': fileURLToPath(
        new URL('./packages/contracts/src/index.ts', import.meta.url),
      ),
      react: fileURLToPath(
        new URL('./apps/admin/node_modules/react', import.meta.url),
      ),
      'react-dom': fileURLToPath(
        new URL('./apps/admin/node_modules/react-dom', import.meta.url),
      ),
      'react-dom/client': fileURLToPath(
        new URL('./apps/admin/node_modules/react-dom/client.js', import.meta.url),
      ),
      'react-dom/test-utils': fileURLToPath(
        new URL(
          './apps/admin/node_modules/react-dom/test-utils.js',
          import.meta.url,
        ),
      ),
      'react/jsx-runtime': fileURLToPath(
        new URL(
          './apps/admin/node_modules/react/jsx-runtime.js',
          import.meta.url,
        ),
      ),
      'react/jsx-dev-runtime': fileURLToPath(
        new URL(
          './apps/admin/node_modules/react/jsx-dev-runtime.js',
          import.meta.url,
        ),
      ),
    },
    dedupe: ['react', 'react-dom'],
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./apps/admin/src/test/setup.ts'],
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
      ],
      exclude: [
        '**/*.test.{ts,tsx}',
        'apps/admin/src/test/**',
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
