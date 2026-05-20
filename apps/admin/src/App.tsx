import { Button, Stack, Text } from '@flodesk/grain'
import {
  AppProviders,
  CategorySidebar,
  FlodeskLogo,
  HeaderShell,
  NotAuthorizedScreen,
  PageDataRenderer,
  TemplatePreviewCard,
  type CategoryOption,
  type SessionUser,
} from '@flodraw/ui'

const adminUser: SessionUser = {
  id: 'admin-demo',
  email: 'admin@flodraw.test',
  displayName: 'Admin User',
  isAdmin: true,
}

const categories: CategoryOption[] = [
  { id: 'all', label: 'All templates' },
  { id: 'newsletter', label: 'Newsletter' },
  { id: 'sales-page', label: 'Sales page' },
  { id: 'event', label: 'Event' },
]

const previewHtml =
  "<main style='font-family: Arial, sans-serif; padding: 48px; color: #1f1a17;'><p style='letter-spacing:.08em;text-transform:uppercase'>Template</p><h1 style='font-size:48px;line-height:1'>A calm launch page</h1><p>Shared preview shell for admin CRUD and the public gallery.</p></main>"

function App() {
  return (
    <AppProviders>
      <HeaderShell
        brand={<FlodeskLogo />}
        user={adminUser}
        onLogout={() => undefined}
      />
      <main style={{ padding: 32 }}>
        <Stack gap="xl">
          <Stack gap="xs">
            <Text tag="p" variant="caps" color="content2">
              Admin
            </Text>
            <Text tag="h1" size="xxl" weight="medium" color="shade13">
              Shared frontend foundation
            </Text>
          </Stack>

          <div
            style={{
              display: 'grid',
              gridTemplateColumns: '220px minmax(0, 360px) minmax(0, 1fr)',
              gap: 32,
              alignItems: 'start',
            }}
          >
            <CategorySidebar
              categories={categories}
              activeCategoryId="all"
              onChange={() => undefined}
            />
            <TemplatePreviewCard
              title="Launch update"
              category={categories[1]}
              previewHtml={previewHtml}
              actions={
                <>
                  <Button size="m">Edit</Button>
                  <Button size="m" variant="neutral">
                    Archive
                  </Button>
                </>
              }
            />
            <PageDataRenderer
              pageData={{
                backgroundColor: '#fbf7f2',
                rows: [
                  {
                    blocks: [
                      {
                        type: 'heading',
                        text: 'PageData renderer preview',
                      },
                      {
                        type: 'paragraph',
                        text: 'Admin templates, editor preview, and public pages can share this renderer surface.',
                      },
                    ],
                  },
                ],
              }}
            />
          </div>

          <NotAuthorizedScreen adminRequired />
        </Stack>
      </main>
    </AppProviders>
  )
}

export default App
