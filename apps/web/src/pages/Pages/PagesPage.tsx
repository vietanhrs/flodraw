import { useMemo, useState } from 'react'

import { Arrange, Button, IconPlus, Text, Toast } from '@flodesk/grain'
import { EmptyState, ErrorState, LoadingState } from '@flodraw/ui'
import { useSession } from '@flodraw/contracts'
import { useNavigate, useSearchParams } from 'react-router-dom'

import { useFolders, usePageMutations, usePages } from '@src/hooks/usePages'
import { useActiveTeam } from '@src/hooks/useWorkspace'
import { toApiError } from '@src/services/api'
import type { PageSummary } from '@src/types/api'

import { FolderNav } from './components/FolderNav'
import { PageCard } from './components/PageCard'

export const PagesPage = () => {
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const { teams } = useSession()
  const { activeTeam } = useActiveTeam(teams)
  const folderId = searchParams.get('folder')
  const published = searchParams.get('published') === 'true' ? true : undefined
  const query = searchParams.get('q') ?? ''
  const [draftQuery, setDraftQuery] = useState(query)
  const [feedback, setFeedback] = useState('')
  const [feedbackVariant, setFeedbackVariant] = useState<'success' | 'danger'>(
    'success',
  )
  const { createFolder, duplicatePage, deletePage } = usePageMutations()

  const pageParams = useMemo(
    () =>
      activeTeam
        ? {
            teamId: activeTeam.id,
            folderId: folderId ?? undefined,
            published,
            q: query || undefined,
          }
        : null,
    [activeTeam, folderId, published, query],
  )
  const pagesQuery = usePages(pageParams)
  const foldersQuery = useFolders(activeTeam?.id)

  const makeFolder = async () => {
    if (!activeTeam) return
    const name = window.prompt('Folder name')
    if (!name?.trim()) return
    try {
      await createFolder(activeTeam.id, name.trim())
    } catch (err) {
      setFeedbackVariant('danger')
      setFeedback(toApiError(err).message)
    }
  }

  const duplicate = async (page: PageSummary) => {
    try {
      const next = await duplicatePage(page.id, {
        title: `${page.title} copy`,
        folderIds: folderId ? [folderId] : page.folderIds,
      })
      setFeedbackVariant('success')
      setFeedback('Page duplicated.')
      void navigate(`/pages/${next.id}/editor`)
    } catch (err) {
      setFeedbackVariant('danger')
      setFeedback(toApiError(err).message)
    }
  }

  const remove = async (page: PageSummary) => {
    if (!window.confirm(`Delete "${page.title}"?`)) return
    try {
      await deletePage(page.id)
      setFeedbackVariant('success')
      setFeedback('Page deleted.')
    } catch (err) {
      setFeedbackVariant('danger')
      setFeedback(toApiError(err).message)
    }
  }

  const applySearch = () => {
    const next = new URLSearchParams(searchParams)
    if (draftQuery.trim()) next.set('q', draftQuery.trim())
    else next.delete('q')
    setSearchParams(next)
  }

  if (!activeTeam) {
    return (
      <EmptyState
        title="No team workspace"
        body="Create or join a team before building pages."
      />
    )
  }

  if (foldersQuery.error || pagesQuery.error) {
    return (
      <ErrorState
        title="Could not load pages"
        body="Refresh after the backend is reachable."
      />
    )
  }

  return (
    <main className="pages-root">
      <FolderNav
        folders={foldersQuery.data ?? []}
        activeFolderId={folderId}
        onCreateFolder={() => {
          void makeFolder()
        }}
      />

      <section className="pages-main" aria-label="Pages list">
        <div className="pages-toolbar">
          <div>
            <Text tag="h1" size="xxl" weight="medium" color="shade13">
              {folderId
                ? foldersQuery.data?.find((folder) => folder.id === folderId)
                    ?.name ?? 'Folder'
                : published
                  ? 'Published pages'
                  : 'All pages'}
            </Text>
            <Text tag="p" size="m" color="content2">
              Build, organize, collaborate, and publish your pages.
            </Text>
          </div>
          <Button
            variant="accent"
            size="m"
            icon={<IconPlus width={14} height={14} />}
            onClick={() => {
              void navigate('/templates')
            }}
          >
            New page
          </Button>
        </div>

        <div className="pages-search" role="search">
          <input
            className="fd-input"
            value={draftQuery}
            placeholder="Search pages"
            aria-label="Search pages"
            onChange={(event) => setDraftQuery(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') applySearch()
            }}
          />
          <Button variant="neutral" size="m" onClick={applySearch}>
            Search
          </Button>
        </div>

        {pagesQuery.isLoading ? (
          <LoadingState title="Loading pages" />
        ) : !pagesQuery.data?.length ? (
          <EmptyState
            title="No pages yet"
            body="Start from a blank page or pick a template."
            actionLabel="New page"
            onAction={() => {
              void navigate('/templates')
            }}
          />
        ) : (
          <Arrange
            tag="div"
            columns={{
              default: 'repeat(3, minmax(0, 1fr))',
              tablet: 'repeat(2, minmax(0, 1fr))',
              mobile: '1fr',
            }}
            gap="l"
          >
            {pagesQuery.data.map((page) => (
              <PageCard
                key={page.id}
                page={page}
                onDuplicate={(nextPage) => {
                  void duplicate(nextPage)
                }}
                onDelete={(nextPage) => {
                  void remove(nextPage)
                }}
              />
            ))}
          </Arrange>
        )}
      </section>

      <Toast
        isOpen={feedback.length > 0}
        variant={feedbackVariant}
        dismissTimeout={5000}
        onDismiss={() => setFeedback('')}
      >
        <span role="status">{feedback}</span>
      </Toast>
    </main>
  )
}
