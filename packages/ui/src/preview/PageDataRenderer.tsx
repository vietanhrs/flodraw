import type { CSSProperties, ReactNode } from 'react'

export interface PageData {
  backgroundColor?: string
  paddingX?: number
  paddingY?: number
  rows?: PageDataRow[]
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

const blockContent = (block: PageDataBlock) => {
  if (block.html) {
    return <div dangerouslySetInnerHTML={{ __html: block.html }} />
  }

  if (block.text) {
    return <p>{block.text}</p>
  }

  return <span>{block.type ?? 'Empty block'}</span>
}

export const PageDataRenderer = ({
  pageData,
  previewHtml,
  fallback = null,
}: PageDataRendererProps) => {
  if (previewHtml) {
    return (
      <div
        className="fd-page-renderer"
        dangerouslySetInnerHTML={{ __html: previewHtml }}
      />
    )
  }

  if (!pageData) return fallback

  const style = {
    ['--fd-page-bg' as string]: pageData.backgroundColor ?? '#ffffff',
    ['--fd-page-padding-x' as string]: `${pageData.paddingX ?? 24}px`,
    ['--fd-page-padding-y' as string]: `${pageData.paddingY ?? 32}px`,
  } satisfies CSSProperties

  return (
    <div className="fd-page-renderer" style={style}>
      <div className="fd-page-renderer__inner">
        {(pageData.rows ?? []).map((row, rowIndex) => {
          const blocks =
            row.blocks ??
            row.columns?.flatMap((column) => column.blocks ?? []) ??
            []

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
