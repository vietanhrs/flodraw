import { useMemo, useState } from "react";

import { Button, IconChevronDown, IconPlus, Text, Toast } from "@flodesk/grain";
import { EmptyState, ErrorState, LoadingState } from "@flodraw/ui";
import { useSession } from "@flodraw/contracts";
import { useNavigate, useSearchParams } from "react-router-dom";

import { useFolders, usePageMutations, usePages } from "@src/hooks/usePages";
import { useActiveTeam } from "@src/hooks/useWorkspace";
import { toApiError } from "@src/services/api";
import type { PageSummary } from "@src/types/api";

import { PageCard } from "./components/PageCard";

export const PagesPage = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { teams } = useSession();
  const { activeTeam } = useActiveTeam(teams);
  const canEdit = activeTeam ? activeTeam.role !== "viewer" : false;
  const view = searchParams.get("view") === "folders" ? "folders" : "pages";
  const folderId = searchParams.get("folder");
  const [feedback, setFeedback] = useState("");
  const [feedbackVariant, setFeedbackVariant] = useState<"success" | "danger">(
    "success"
  );
  const { createFolder, duplicatePage, deletePage } = usePageMutations();

  const pageParams = useMemo(
    () =>
      activeTeam
        ? {
            teamId: activeTeam.id,
            folderId: folderId ?? undefined,
          }
        : null,
    [activeTeam, folderId]
  );
  const pagesQuery = usePages(pageParams);
  const foldersQuery = useFolders(activeTeam?.id);
  const currentFolderName = folderId
    ? foldersQuery.data?.find((folder) => folder.id === folderId)?.name
    : null;
  const pages = pagesQuery.data ?? [];

  const makeFolder = async () => {
    if (!activeTeam || !canEdit) return;
    const name = window.prompt("Folder name");
    if (!name?.trim()) return;
    try {
      await createFolder(activeTeam.id, name.trim());
    } catch (err) {
      setFeedbackVariant("danger");
      setFeedback(toApiError(err).message);
    }
  };

  const duplicate = async (page: PageSummary) => {
    if (!canEdit) return;
    try {
      const next = await duplicatePage(page.id, {
        title: `${page.title} copy`,
        folderIds: folderId ? [folderId] : page.folderIds,
      });
      setFeedbackVariant("success");
      setFeedback("Page duplicated.");
      void navigate(`/pages/${next.id}/editor`);
    } catch (err) {
      setFeedbackVariant("danger");
      setFeedback(toApiError(err).message);
    }
  };

  const remove = async (page: PageSummary) => {
    if (!canEdit) return;
    if (!window.confirm(`Delete "${page.title}"?`)) return;
    try {
      await deletePage(page.id);
      setFeedbackVariant("success");
      setFeedback("Page deleted.");
    } catch (err) {
      setFeedbackVariant("danger");
      setFeedback(toApiError(err).message);
    }
  };

  const setView = (nextView: "pages" | "folders") => {
    const next = new URLSearchParams();
    if (folderId) next.set("folder", folderId);
    if (nextView === "folders") next.set("view", "folders");
    setSearchParams(next);
  };

  if (!activeTeam) {
    return (
      <EmptyState
        title="No team workspace"
        body="Create or join a team before building pages."
      />
    );
  }

  if (foldersQuery.error || pagesQuery.error) {
    return (
      <ErrorState
        title="Could not load pages"
        body="Refresh after the backend is reachable."
      />
    );
  }

  return (
    <main className="pages-root">
      <section className="pages-main" aria-label="Pages list">
        <div className="pages-toolbar">
          <div className="pages-tabs" role="tablist" aria-label="Pages views">
            <button
              type="button"
              role="tab"
              aria-selected={view === "pages"}
              className={view === "pages" ? "active" : undefined}
              onClick={() => setView("pages")}
            >
              {currentFolderName ?? "My pages"}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={view === "folders"}
              className={view === "folders" ? "active" : undefined}
              onClick={() => setView("folders")}
            >
              Folders
            </button>
          </div>

          <div className="pages-controls">
            {canEdit ? (
              <Button
                className="pages-new-button"
                variant="accent"
                size="m"
                icon={<IconPlus width={14} height={14} />}
                onClick={() => {
                  void navigate("/templates");
                }}
              >
                New page
              </Button>
            ) : null}
          </div>
        </div>

        {view === "folders" ? (
          <div className="folders-grid">
            {canEdit ? (
              <button
                type="button"
                className="folder-card folder-card--create"
                onClick={() => {
                  void makeFolder();
                }}
              >
                <IconPlus width={18} height={18} aria-hidden="true" />
                New folder
              </button>
            ) : null}
            {(foldersQuery.data ?? []).map((folder) => (
              <button
                key={folder.id}
                type="button"
                className={
                  folder.id === folderId ? "folder-card active" : "folder-card"
                }
                onClick={() => {
                  const next = new URLSearchParams();
                  next.set("folder", folder.id);
                  setSearchParams(next);
                }}
              >
                <Text tag="span" size="m" weight="medium" color="shade13">
                  {folder.name}
                </Text>
                <Text tag="span" size="s" color="content2">
                  Updated {new Date(folder.updatedAt).toLocaleDateString()}
                </Text>
              </button>
            ))}
          </div>
        ) : pagesQuery.isLoading ? (
          <LoadingState title="Loading pages" />
        ) : !pages.length ? (
          <EmptyState
            title="No pages yet"
            body={
              canEdit
                ? "Start from a blank page or pick a template."
                : "No pages are available in this workspace yet."
            }
            actionLabel={canEdit ? "New page" : undefined}
            onAction={
              canEdit
                ? () => {
                    void navigate("/templates");
                  }
                : undefined
            }
          />
        ) : (
          <>
            <div className="pages-grid">
              {pages.map((page) => (
                <PageCard
                  key={page.id}
                  canEdit={canEdit}
                  page={page}
                  onDuplicate={(nextPage) => {
                    void duplicate(nextPage);
                  }}
                  onDelete={(nextPage) => {
                    void remove(nextPage);
                  }}
                />
              ))}
            </div>
            <div className="pages-pagination" aria-label="Pagination">
              <button type="button" className="pages-control-button">
                Show 9
                <IconChevronDown width={12} height={12} aria-hidden="true" />
              </button>
              <span>
                1 - {pages.length} of {pages.length} total
              </span>
            </div>
          </>
        )}
      </section>

      <Toast
        isOpen={feedback.length > 0}
        variant={feedbackVariant}
        dismissTimeout={5000}
        onDismiss={() => setFeedback("")}
      >
        <span role="status">{feedback}</span>
      </Toast>
    </main>
  );
};
