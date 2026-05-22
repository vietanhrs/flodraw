import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { Flex, Toast } from "@flodesk/grain";
import { ErrorState, LoadingState, PublicPreview } from "@flodraw/ui";
import { useSession } from "@flodraw/contracts";
import { useNavigate, useParams } from "react-router-dom";

import { usePage, usePageMutations } from "@src/hooks/usePages";
import { usePageCollaboration } from "@src/hooks/usePageCollaboration";
import type { Page } from "@src/types/api";

import "./editor.css";
import { Canvas } from "./components/Canvas/Canvas";
import { ConfigPane } from "./components/ConfigPane/ConfigPane";
import { ElementMenu } from "./components/ElementMenu/ElementMenu";
import { Header } from "./components/Header/Header";
import { DragProvider } from "./state/DragContext";
import {
  EditorProvider,
  useEditorActions,
  useEditorDocument,
} from "./state/EditorContext";
import {
  backendPageToEditorPage,
  editorPageToBackendPageData,
} from "./backendPageAdapter";
import { buildHtml } from "./exporter/buildHtml";

const MOBILE_EDITOR_QUERY = "(max-width: 767px)";
const TITLE_SYNC_DELAY_MS = 600;

const useIsMobileEditorChrome = () => {
  const [isMobile, setIsMobile] = useState(() =>
    typeof window === "undefined" || !window.matchMedia
      ? false
      : window.matchMedia(MOBILE_EDITOR_QUERY).matches
  );

  useEffect(() => {
    if (!window.matchMedia) return;
    const query = window.matchMedia(MOBILE_EDITOR_QUERY);
    const sync = () => setIsMobile(query.matches);
    sync();
    query.addEventListener("change", sync);
    return () => query.removeEventListener("change", sync);
  }, []);

  return isMobile;
};

interface EditorShellProps {
  pageRecord: Page;
}

const EditorShell = ({ pageRecord }: EditorShellProps) => {
  const navigate = useNavigate();
  const { user, teams } = useSession();
  const { page } = useEditorDocument();
  const { resetTo } = useEditorActions();
  const { updatePage, publishPage, unpublishPage } = usePageMutations();
  const isMobileEditorChrome = useIsMobileEditorChrome();
  const [feedback, setFeedback] = useState("");
  const [isPublishing, setPublishing] = useState(false);
  const lastSyncedTitleRef = useRef(pageRecord.title);
  const pageTeam = teams.find((team) => team.id === pageRecord.teamId);
  const canEdit = pageTeam ? pageTeam.role !== "viewer" : false;

  const handleRemotePage = useCallback(
    (remotePage: typeof page) => {
      resetTo(remotePage);
    },
    [resetTo]
  );

  const collaboration = usePageCollaboration({
    enabled: canEdit && Boolean(user),
    pageId: pageRecord.id,
    page,
    user: user ?? pageRecord.updatedBy,
    onRemotePage: handleRemotePage,
    pageDataSnapshot: editorPageToBackendPageData,
    previewHtmlSnapshot: buildHtml,
  });

  useEffect(() => {
    if (!canEdit) return;
    if (!page.title.trim()) return;
    if (page.title === lastSyncedTitleRef.current) return;

    const timeout = window.setTimeout(() => {
      void updatePage(pageRecord.id, { title: page.title }).then(() => {
        lastSyncedTitleRef.current = page.title;
      });
    }, TITLE_SYNC_DELAY_MS);

    return () => window.clearTimeout(timeout);
  }, [canEdit, page.title, pageRecord.id, updatePage]);

  if (!canEdit) {
    return (
      <Flex
        direction="column"
        wrap="nowrap"
        alignItems="stretch"
        height="100vh"
        width="100%"
        backgroundColor="background2"
        className="edt-shell"
      >
        <Header
          canEdit={false}
          collaborationError={null}
          collaborationStatus="offline"
          collaborators={[]}
          isCompact={isMobileEditorChrome}
          isPublished={Boolean(pageRecord.publishedSlug)}
          isPublishing={false}
          pageTitle={page.title}
          publishedUrl={pageRecord.publishedUrl}
          onBack={() => navigate("/pages")}
          onPublish={() => undefined}
          onUnpublish={() => undefined}
        />
        <main className="edt-readonly">
          <PublicPreview
            previewHtml={pageRecord.previewHtml}
            pageData={pageRecord.pageData}
          />
        </main>
      </Flex>
    );
  }

  const publish = async () => {
    setPublishing(true);
    try {
      if (page.title.trim() && page.title !== lastSyncedTitleRef.current) {
        await updatePage(pageRecord.id, { title: page.title });
        lastSyncedTitleRef.current = page.title;
      }
      await collaboration.flushPendingUpdates();
      const collaborationUpdate = collaboration.encodeSnapshotUpdate(page);
      const next = await publishPage(pageRecord.id, {
        pageData: editorPageToBackendPageData(page),
        previewHtml: buildHtml(page),
        collaborationUpdate,
      });
      setFeedback(
        next.publishedUrl
          ? `Published to ${next.publishedUrl}`
          : "Page published."
      );
    } catch (error) {
      console.error("Publish failed", error);
      setFeedback("Could not publish this page. Please try again.");
    } finally {
      setPublishing(false);
    }
  };

  const unpublish = async () => {
    setPublishing(true);
    try {
      await unpublishPage(pageRecord.id);
      setFeedback("Page unpublished.");
    } catch (error) {
      console.error("Unpublish failed", error);
      setFeedback("Could not unpublish this page. Please try again.");
    } finally {
      setPublishing(false);
    }
  };

  return (
    <Flex
      direction="column"
      wrap="nowrap"
      alignItems="stretch"
      height="100vh"
      width="100%"
      backgroundColor="background2"
      className={
        isMobileEditorChrome ? "edt-shell edt-shell--mobile" : "edt-shell"
      }
    >
      <Header
        collaborationError={collaboration.error}
        collaborationStatus={collaboration.status}
        collaborators={collaboration.presences}
        isCompact={isMobileEditorChrome}
        isPublished={Boolean(pageRecord.publishedSlug)}
        isPublishing={isPublishing}
        pageTitle={page.title}
        publishedUrl={pageRecord.publishedUrl}
        onBack={() => navigate("/pages")}
        onPublish={() => {
          void publish();
        }}
        onUnpublish={() => {
          void unpublish();
        }}
      />
      {isMobileEditorChrome && (
        <div className="edt-mobile-notice" role="status">
          Please switch to desktop to be able to add elements & configure the
          page
        </div>
      )}
      <Flex
        tag="main"
        wrap="nowrap"
        alignItems="stretch"
        flex="1 1 auto"
        minHeight={0}
        className="edt-main"
      >
        {!isMobileEditorChrome && <ElementMenu />}
        <Canvas />
        {!isMobileEditorChrome && <ConfigPane />}
      </Flex>
      <Toast
        isOpen={feedback.length > 0}
        variant={feedback.startsWith("Could not") ? "danger" : "success"}
        dismissTimeout={5000}
        onDismiss={() => setFeedback("")}
      >
        <span role="status">{feedback}</span>
      </Toast>
    </Flex>
  );
};

export const Editor = () => {
  const params = useParams<{ pageId?: string }>();
  const { data, error, isLoading } = usePage(params.pageId);
  const initialPage = useMemo(
    () => (data ? backendPageToEditorPage(data) : null),
    [data]
  );

  if (!params.pageId) {
    return <ErrorState title="Page not found" body="Open a page to edit it." />;
  }

  if (error) {
    return (
      <ErrorState
        title="Could not load page"
        body="Refresh the page or go back to your pages list."
      />
    );
  }

  if (isLoading || !data || !initialPage) {
    return <LoadingState title="Loading page" />;
  }

  return (
    <EditorProvider key={data.id} initialPage={initialPage}>
      <DragProvider>
        <EditorShell pageRecord={data} />
      </DragProvider>
    </EditorProvider>
  );
};
