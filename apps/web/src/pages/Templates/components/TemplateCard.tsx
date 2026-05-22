import { Stack, Text } from "@flodesk/grain";

import type { TemplateSummary } from "@src/types/api";

const TEMPLATE_PREVIEW_WIDTH = 600;
const TEMPLATE_PREVIEW_HEIGHT = 785;

interface TemplateCardProps {
  template: TemplateSummary;
  categoryName: string;
  isCreating?: boolean;
  onUse: (templateId: string) => void;
}

export const TemplateCard = ({
  template,
  categoryName,
  isCreating = false,
  onUse,
}: TemplateCardProps) => {
  return (
    <Stack tag="article" gap="l" className="tpl-card">
      <div className="tpl-card__preview">
        <iframe
          title={`${template.name} preview`}
          srcDoc={template.previewHtml ?? ""}
          aria-hidden="true"
          tabIndex={-1}
          loading="lazy"
          sandbox=""
          className="tpl-card__iframe"
          style={{
            width: `${TEMPLATE_PREVIEW_WIDTH}px`,
            height: `${TEMPLATE_PREVIEW_HEIGHT}px`,
            transform: `scale(calc(100cqw / ${TEMPLATE_PREVIEW_WIDTH}px))`,
          }}
        />
        <button
          type="button"
          className="tpl-card__overlay"
          aria-label={`Use template: ${template.name}`}
          disabled={isCreating}
          onClick={() => onUse(template.id)}
        >
          <span className="tpl-card__button">
            {isCreating ? "Creating" : "Use template"}
          </span>
        </button>
      </div>

      <Stack gap="xs">
        <Text
          tag="p"
          size="s"
          color="content2"
          textTransform="uppercase"
          letterSpacing="0.06em"
        >
          {categoryName}
        </Text>
        <Text tag="h3" size="l" weight="medium" color="shade13">
          {template.name}
        </Text>
      </Stack>
    </Stack>
  );
};
