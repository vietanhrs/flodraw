import { Button, Stack, Text } from '@flodesk/grain'
import {
  AppProviders,
  CategorySelect,
  LoginScreen,
  PublicPreview,
  TemplatePreviewCard,
  type CategoryOption,
} from '@flodraw/ui'
import { useState } from 'react'

const categories: CategoryOption[] = [
  { id: 'all', label: 'All templates' },
  { id: 'newsletter', label: 'Newsletter' },
  { id: 'sales-page', label: 'Sales page' },
]

const previewHtml =
  "<main style='font-family: Arial, sans-serif; padding: 48px; color: #1f1a17;'><h1>Welcome to Flodraw</h1><p>Public template and page previews use the same shared renderer.</p></main>"

function App() {
  const [activeCategoryId, setActiveCategoryId] = useState('all')
  const [login, setLogin] = useState({ email: '', password: '' })

  return (
    <AppProviders>
      <main style={{ display: 'grid', gap: 48, padding: 32 }}>
        <LoginScreen
          values={login}
          onChange={setLogin}
          onSubmit={() => undefined}
          onGoogle={() => undefined}
          footer="New auth screens for signup, invite errors, and email verification can reuse this shell."
        />

        <Stack gap="l">
          <Text tag="h1" size="xxl" weight="medium" color="shade13">
            Public gallery preview
          </Text>
          <CategorySelect
            categories={categories}
            activeCategoryId={activeCategoryId}
            onChange={setActiveCategoryId}
          />
          <TemplatePreviewCard
            title="Welcome page"
            category={categories.find((item) => item.id === activeCategoryId)}
            previewHtml={previewHtml}
            actions={<Button size="m">Use template</Button>}
          />
          <PublicPreview previewHtml={previewHtml} />
        </Stack>
      </main>
    </AppProviders>
  )
}

export default App
