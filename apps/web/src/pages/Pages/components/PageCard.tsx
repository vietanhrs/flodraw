import {
  Button,
  IconDuplicate,
  IconTrash,
  Text,
  TextButton,
} from '@flodesk/grain'
import { useNavigate } from 'react-router-dom'

import type { PageSummary } from '@src/types/api'

interface PageCardProps {
  page: PageSummary
  onDuplicate: (page: PageSummary) => void
  onDelete: (page: PageSummary) => void
}

const formatUpdatedAt = (value: string) =>
  new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(value))

export const PageCard = ({ page, onDuplicate, onDelete }: PageCardProps) => {
  const navigate = useNavigate()

  return (
    <article className="page-card">
      <button
        type="button"
        className="page-card__preview"
        onClick={() => navigate(`/pages/${page.id}/editor`)}
      >
        {page.previewHtml ? (
          <iframe
            title={`${page.title} preview`}
            srcDoc={page.previewHtml}
            sandbox=""
            tabIndex={-1}
            aria-hidden="true"
          />
        ) : (
          <div className="page-card__blank">{page.title.slice(0, 1)}</div>
        )}
      </button>
      <div className="page-card__body">
        <div>
          <Text tag="h3" size="m" weight="medium" color="shade13">
            {page.title}
          </Text>
          <Text tag="p" size="s" color="content2">
            Updated {formatUpdatedAt(page.updatedAt)} by{' '}
            {page.updatedBy.displayName}
          </Text>
        </div>
        <div className="page-card__actions">
          {page.publishedUrl ? (
            <TextButton
              type="button"
              onClick={() => window.open(page.publishedUrl!, '_blank', 'noopener')}
            >
              View
            </TextButton>
          ) : null}
          <Button
            size="m"
            variant="neutral"
            icon={<IconDuplicate width={14} height={14} />}
            onClick={() => onDuplicate(page)}
          >
            Duplicate
          </Button>
          <Button
            size="m"
            variant="neutral"
            icon={<IconTrash width={14} height={14} />}
            onClick={() => onDelete(page)}
          >
            Delete
          </Button>
        </div>
      </div>
    </article>
  )
}
