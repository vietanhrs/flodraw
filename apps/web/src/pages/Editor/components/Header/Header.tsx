import {
  Arrange,
  Button,
  Flex,
  IconButton,
  IconChevronLeft,
  IconLink,
  IconMonitor,
  IconPhone,
  IconRedo,
  IconUndo,
  IconUpload,
  Text,
  TextButton,
} from "@flodesk/grain";
import { FlodeskLogo } from "@flodraw/ui";

import type { CollaborationPresence } from "@src/services/realtime";
import {
  useEditorActions,
  useEditorHistoryState,
  useEditorViewport,
} from "@src/pages/Editor/state/EditorContext";

interface Props {
  pageTitle: string;
  collaborationStatus: "connecting" | "connected" | "offline" | "error";
  collaborationError: string | null;
  collaborators: CollaborationPresence[];
  isPublished: boolean;
  publishedUrl?: string | null;
  isPublishing: boolean;
  onBack: () => void;
  onPublish: () => void;
  onUnpublish: () => void;
  isCompact?: boolean;
  canEdit?: boolean;
}

const collaborationLabel = (
  status: Props["collaborationStatus"],
  error: string | null
) => {
  if (status === "connected") return "Live";
  if (status === "connecting") return "Connecting";
  if (status === "error") return error ?? "Realtime error";
  return "Offline";
};

const initialsFor = (name: string) =>
  name
    .split(" ")
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0])
    .join("")
    .toUpperCase() || "FD";

export const Header = ({
  pageTitle,
  collaborationStatus,
  collaborationError,
  collaborators,
  isPublished,
  publishedUrl,
  isPublishing,
  onBack,
  onPublish,
  onUnpublish,
  isCompact = false,
  canEdit = true,
}: Props) => {
  const { canUndo, canRedo } = useEditorHistoryState();
  const viewport = useEditorViewport();
  const { undo, redo, setViewport } = useEditorActions();
  const statusLabel = canEdit
    ? collaborationLabel(collaborationStatus, collaborationError)
    : "Preview";

  return (
    <Flex
      tag="header"
      wrap="nowrap"
      alignItems="center"
      justifyContent="space-between"
      gap="m"
      paddingX="m"
      height="64px"
      backgroundColor="shade1"
      borderColor="border"
      borderWidth="1px"
      borderSide="bottom"
      flex="0 0 auto"
    >
      <Flex
        wrap="nowrap"
        alignItems="center"
        gap="s2"
        minWidth={0}
        flex="1 1 auto"
      >
        <IconButton
          type="button"
          aria-label="Back to pages"
          title="Back to pages"
          onClick={onBack}
          icon={<IconChevronLeft width={16} height={16} />}
        />
        {!isCompact && <FlodeskLogo className="edt-header-logo" />}
        <Flex direction="column" gap="xs" minWidth={0}>
          <Text
            tag="span"
            size="m"
            color="shade13"
            className="edt-header-filename"
            aria-label="Current page"
          >
            {pageTitle}
          </Text>
          {!isCompact && (
            <span
              className={`edt-presence edt-presence--${collaborationStatus}`}
              title={collaborationError ?? statusLabel}
            >
              {statusLabel}
            </span>
          )}
        </Flex>
      </Flex>

      <Flex wrap="nowrap" alignItems="center" gap="s">
        {canEdit && !isCompact && collaborators.length > 0 && (
          <div className="edt-collaborators" aria-label="Active collaborators">
            {collaborators.slice(0, 3).map((presence) => (
              <span
                key={presence.connectionId}
                className="edt-collaborator"
                title={presence.displayName}
              >
                {initialsFor(presence.displayName)}
              </span>
            ))}
          </div>
        )}

        {canEdit && !isCompact && (
          <Arrange gap="s" role="toolbar" aria-label="History">
            <TextButton
              type="button"
              aria-label="Undo"
              title="Undo (Ctrl/Cmd+Z)"
              isDisabled={!canUndo}
              onClick={undo}
              icon={<IconUndo width={16} height={16} />}
            >
              Undo
            </TextButton>
            <TextButton
              type="button"
              aria-label="Redo"
              title="Redo (Ctrl/Cmd+Shift+Z)"
              isDisabled={!canRedo}
              onClick={redo}
              icon={<IconRedo width={16} height={16} />}
            >
              Redo
            </TextButton>
          </Arrange>
        )}

        <Arrange role="radiogroup" aria-label="Viewport">
          <IconButton
            role="radio"
            type="button"
            isActive={viewport === "desktop"}
            aria-checked={viewport === "desktop"}
            aria-label="Desktop view"
            title="Desktop view"
            onClick={() => setViewport("desktop")}
            icon={<IconMonitor width={16} height={16} />}
          />
          <IconButton
            role="radio"
            type="button"
            isActive={viewport === "mobile"}
            aria-checked={viewport === "mobile"}
            aria-label="Mobile view"
            title="Mobile view"
            onClick={() => setViewport("mobile")}
            icon={<IconPhone width={16} height={16} />}
          />
        </Arrange>

        {isPublished && publishedUrl ? (
          <IconButton
            type="button"
            aria-label="Open published page"
            title="Open published page"
            onClick={() => window.open(publishedUrl, "_blank", "noopener")}
            icon={<IconLink width={16} height={16} />}
          />
        ) : null}

        {canEdit && isPublished ? (
          <TextButton
            type="button"
            isDisabled={isPublishing}
            onClick={onUnpublish}
          >
            Unpublish
          </TextButton>
        ) : null}
        {canEdit ? (
          <Button
            variant="accent"
            size="m"
            icon={<IconUpload width={14} height={14} />}
            isDisabled={isPublishing}
            hasSpinner={isPublishing}
            onClick={onPublish}
          >
            {isPublishing
              ? "Publishing"
              : isPublished
                ? "Republish"
                : "Publish"}
          </Button>
        ) : null}
      </Flex>
    </Flex>
  );
};
