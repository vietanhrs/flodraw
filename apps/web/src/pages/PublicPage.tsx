import { ErrorState, LoadingState, PublicPreview } from "@flodraw/ui";
import { usePublicPage } from "@flodraw/contracts";
import { useParams } from "react-router-dom";

export const PublicPage = () => {
  const { slug } = useParams<{ slug?: string }>();
  const { data, error, isLoading } = usePublicPage(slug);

  if (!slug) {
    return <ErrorState title="Page not found" />;
  }

  if (error) {
    return (
      <ErrorState
        title="Page unavailable"
        body="This page may have been unpublished."
      />
    );
  }

  if (isLoading || !data) {
    return <LoadingState title="Loading page" />;
  }

  return (
    <main className="public-page">
      <PublicPreview previewHtml={data.previewHtml} pageData={data.pageData} />
    </main>
  );
};
