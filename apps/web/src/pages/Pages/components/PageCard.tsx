import {
  Button,
  IconDuplicate,
  IconTrash,
  Text,
  TextButton,
} from "@flodesk/grain";
import { useNavigate } from "react-router-dom";

import type { PageSummary } from "@src/types/api";

interface PageCardProps {
  page: PageSummary;
  canEdit?: boolean;
  onDuplicate: (page: PageSummary) => void;
  onDelete: (page: PageSummary) => void;
}

const formatUpdatedAt = (value: string) =>
  new Intl.RelativeTimeFormat(undefined, { numeric: "auto" }).format(
    Math.max(
      -30,
      Math.min(
        0,
        Math.round((new Date(value).getTime() - Date.now()) / 86_400_000)
      )
    ),
    "day"
  );

export const PageCard = ({
  page,
  canEdit = true,
  onDuplicate,
  onDelete,
}: PageCardProps) => {
  const navigate = useNavigate();
  const statusLabel = page.publishedUrl ? "Published" : "Draft";
  const openPage = () => {
    if (canEdit) {
      navigate("/pages/" + page.id + "/editor");
      return;
    }
    if (page.publishedUrl) {
      window.open(page.publishedUrl, "_blank", "noopener");
    }
  };
  const canOpen = canEdit || Boolean(page.publishedUrl);

  return (
    <article className="page-card">
      <div className="page-card__preview-wrap">
        <button
          type="button"
          className="page-card__preview"
          disabled={!canOpen}
          onClick={openPage}
          aria-label={(canEdit ? "Edit " : "Preview ") + page.title}
        >
          {page.previewHtml ? (
            <iframe
              title={page.title + " preview"}
              srcDoc={page.previewHtml}
              sandbox=""
              scrolling="no"
              tabIndex={-1}
              aria-hidden="true"
            />
          ) : (
            <div className="page-card__blank">
              <span>{page.title.slice(0, 1)}</span>
            </div>
          )}
        </button>
        {canEdit ? (
          <div className="page-card__tools" aria-label="Page actions">
            <Button
              type="button"
              onClick={openPage}
              style={{ backgroundColor: "white" }}
            >
              Edit
            </Button>
            <button
              type="button"
              className="page-card__icon-action"
              aria-label={"Duplicate " + page.title}
              onClick={() => onDuplicate(page)}
            >
              <IconDuplicate width={14} height={14} aria-hidden="true" />
            </button>
            <button
              type="button"
              className="page-card__icon-action page-card__icon-action--danger"
              aria-label={"Delete " + page.title}
              onClick={() => onDelete(page)}
            >
              <IconTrash width={14} height={14} aria-hidden="true" />
            </button>
          </div>
        ) : null}
      </div>
      <div className="page-card__body">
        <div>
          {canOpen ? (
            <button
              type="button"
              className="page-card__title"
              onClick={openPage}
            >
              {page.title}
            </button>
          ) : (
            <Text tag="span" size="m" weight="medium" color="shade13">
              {page.title}
            </Text>
          )}
          <Text tag="p" size="s" color="content2">
            {statusLabel} last edited {formatUpdatedAt(page.updatedAt)}
          </Text>
        </div>
        {page.publishedUrl ? (
          <TextButton
            type="button"
            onClick={() =>
              window.open(page.publishedUrl!, "_blank", "noopener")
            }
          >
            View
          </TextButton>
        ) : null}
      </div>
    </article>
  );
};
