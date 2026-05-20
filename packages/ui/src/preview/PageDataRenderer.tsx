import type { CSSProperties, ReactNode } from 'react'

export interface PageData {
  backgroundColor?: string
  paddingX?: number
  paddingY?: number
  rows?: unknown[]
}

export interface PageDataRow {
  id?: string
  columns?: PageDataColumn[]
  blocks?: PageDataBlock[]
}

export interface PageDataColumn {
  id?: string
  blocks?: PageDataBlock[]
}

export interface PageDataBlock {
  id?: string
  type?: string
  text?: string
  html?: string
  props?: Record<string, unknown>
}

interface PageDataRendererProps {
  pageData?: PageData | null
  previewHtml?: string | null
  fallback?: ReactNode
}

const SandboxedHtmlFrame = ({
  title,
  html,
  className,
}: {
  title: string
  html: string
  className: string
}) => (
  <iframe
    title={title}
    srcDoc={html}
    sandbox=""
    className={className}
    loading="lazy"
  />
)

const blockContent = (block: PageDataBlock) => {
  if (block.html) {
    return (
      <SandboxedHtmlFrame
        title={block.type ? `${block.type} block preview` : 'HTML block preview'}
        html={block.html}
        className="fd-page-renderer__block-frame"
      />
    )
  }

  if (block.text) {
    return <p>{block.text}</p>
  }

  return <span>{block.type ?? 'Empty block'}</span>
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null

const toPageDataRow = (value: unknown): PageDataRow =>
  isRecord(value) ? (value as PageDataRow) : {}

const toBlocks = (value: unknown): PageDataBlock[] =>
  Array.isArray(value)
    ? value.filter(isRecord).map((block) => block as PageDataBlock)
    : []

const toColumns = (value: unknown): PageDataColumn[] =>
  Array.isArray(value)
    ? value.filter(isRecord).map((column) => column as PageDataColumn)
    : []

export const PageDataRenderer = ({
  pageData,
  previewHtml,
  fallback = null,
}: PageDataRendererProps) => {
  if (previewHtml) {
    return (
      <SandboxedHtmlFrame
        title="Page preview"
        html={previewHtml}
        className="fd-page-renderer fd-page-renderer__iframe"
      />
    )
  }

  if (!pageData) return fallback
  const rows = Array.isArray(pageData.rows) ? pageData.rows : []

  const style = {
    ['--fd-page-bg' as string]: pageData.backgroundColor ?? '#ffffff',
    ['--fd-page-padding-x' as string]: `${pageData.paddingX ?? 24}px`,
    ['--fd-page-padding-y' as string]: `${pageData.paddingY ?? 32}px`,
  } satisfies CSSProperties

  return (
    <div className="fd-page-renderer" style={style}>
      <div className="fd-page-renderer__inner">
        {rows.map((rowValue, rowIndex) => {
          const row = toPageDataRow(rowValue)
          const rowBlocks = toBlocks(row.blocks)
          const columnBlocks = toColumns(row.columns).flatMap((column) =>
            toBlocks(column.blocks),
          )
          const blocks = rowBlocks.length ? rowBlocks : columnBlocks

          return (
            <section
              key={row.id ?? rowIndex}
              className="fd-page-renderer__row"
            >
              {blocks.map((block, blockIndex) => (
                <div
                  key={block.id ?? blockIndex}
                  className="fd-page-renderer__block"
                >
                  {blockContent(block)}
                </div>
              ))}
            </section>
          )
        })}
      </div>
    </div>
  )
}

export const PublicPreview = PageDataRenderer
