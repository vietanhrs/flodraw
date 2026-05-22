import { Button, Stack, Text } from "@flodesk/grain";
import type { ReactNode } from "react";

import type { CategoryOption } from "../categories/CategoryControls";
import { CategoryTag } from "../categories/CategoryControls";
import { PageDataRenderer, type PageData } from "../preview/PageDataRenderer";

export const TEMPLATE_PREVIEW_WIDTH = 600;
export const TEMPLATE_PREVIEW_HEIGHT = 785;

interface PreviewFrameProps {
  title: string;
  html?: string | null;
  width?: number;
  height?: number;
  children?: ReactNode;
}

export const PreviewFrame = ({
  title,
  html,
  width = TEMPLATE_PREVIEW_WIDTH,
  height = TEMPLATE_PREVIEW_HEIGHT,
  children,
}: PreviewFrameProps) => (
  <div
    className="fd-preview-frame"
    style={{ ["--fd-preview-aspect" as string]: `${width} / ${height}` }}
  >
    {html ? (
      <iframe
        title={title}
        srcDoc={html}
        sandbox=""
        aria-hidden="true"
        tabIndex={-1}
        className="fd-preview-frame__iframe"
        style={{
          width: `${width}px`,
          height: `${height}px`,
          transform: `scale(calc(100cqw / ${width}px))`,
        }}
      />
    ) : (
      children
    )}
  </div>
);

interface TemplatePreviewCardProps {
  title: string;
  category?: CategoryOption;
  previewHtml?: string | null;
  initialPageData?: PageData | null;
  actions?: ReactNode;
  onPrimaryAction?: () => void;
  primaryActionLabel?: string;
}

export const TemplatePreviewCard = ({
  title,
  category,
  previewHtml,
  initialPageData,
  actions,
  onPrimaryAction,
  primaryActionLabel = "Preview",
}: TemplatePreviewCardProps) => (
  <article className="fd-template-card">
    <PreviewFrame title={`${title} preview`} html={previewHtml}>
      <PageDataRenderer pageData={initialPageData} />
    </PreviewFrame>
    <Stack gap="xs">
      {category ? <CategoryTag category={category} /> : null}
      <Text tag="h3" size="l" weight="medium" color="shade13">
        {title}
      </Text>
    </Stack>
    {actions || onPrimaryAction ? (
      <div className="fd-template-card__actions">
        {onPrimaryAction ? (
          <Button variant="neutral" size="m" onClick={onPrimaryAction}>
            {primaryActionLabel}
          </Button>
        ) : null}
        {actions}
      </div>
    ) : null}
  </article>
);
