import { useMemo, useState } from "react";

import { Arrange, Text, Toast } from "@flodesk/grain";
import { ErrorState, LoadingState } from "@flodraw/ui";
import { useSession } from "@flodraw/contracts";
import { useNavigate, useSearchParams } from "react-router-dom";

import { usePageMutations } from "@src/hooks/usePages";
import { useActiveTeam } from "@src/hooks/useWorkspace";
import { useCategories, useTemplates } from "@src/hooks/useTemplates";
import { toApiError } from "@src/services/api";

import { MobileHeader } from "./components/MobileHeader";
import { Sidebar } from "./components/Sidebar";
import { TemplateCard } from "./components/TemplateCard";
import { ALL_CATEGORY_ID, allCategoryOption } from "./templateCategories";
import "./templates.css";

export const Templates = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { teams } = useSession();
  const { activeTeam, activeTeamId } = useActiveTeam(teams);
  const { createPage } = usePageMutations();
  const categoriesQuery = useCategories();
  const [creatingTemplateId, setCreatingTemplateId] = useState<string | null>(
    null
  );
  const [error, setError] = useState("");

  const categories = useMemo(
    () => [allCategoryOption, ...(categoriesQuery.data ?? [])],
    [categoriesQuery.data]
  );
  const requestedCategory = searchParams.get("category") ?? ALL_CATEGORY_ID;
  const activeCategoryId = useMemo(() => {
    const known = categories.some(
      (category) => category.id === requestedCategory
    );
    return known ? requestedCategory : ALL_CATEGORY_ID;
  }, [categories, requestedCategory]);
  const templateCategoryId =
    activeCategoryId === ALL_CATEGORY_ID ? undefined : activeCategoryId;
  const templatesQuery = useTemplates(templateCategoryId);

  const categoryNameById = useMemo(
    () =>
      new Map(
        categories.map((category) => [category.id, category.name] as const)
      ),
    [categories]
  );

  const createBlankPage = async () => {
    if (!activeTeamId) return;
    setError("");
    setCreatingTemplateId("__blank");
    try {
      const page = await createPage({ teamId: activeTeamId });
      void navigate(`/pages/${page.id}/editor`);
    } catch (err) {
      setError(toApiError(err).message);
    } finally {
      setCreatingTemplateId(null);
    }
  };

  const createFromTemplate = async (templateId: string) => {
    if (!activeTeamId) return;
    setError("");
    setCreatingTemplateId(templateId);
    try {
      const page = await createPage({ teamId: activeTeamId, templateId });
      void navigate(`/pages/${page.id}/editor`);
    } catch (err) {
      setError(toApiError(err).message);
    } finally {
      setCreatingTemplateId(null);
    }
  };

  if (categoriesQuery.isLoading) {
    return <LoadingState title="Loading templates" />;
  }

  if (activeTeam?.role === "viewer") {
    return (
      <ErrorState
        title="Editor access required"
        body="Ask a workspace owner for editor access before creating pages."
      />
    );
  }

  if (categoriesQuery.error || templatesQuery.error) {
    return (
      <ErrorState
        title="Could not load templates"
        body="Refresh the page after the backend is reachable."
      />
    );
  }

  return (
    <main className="tpl-page">
      <Sidebar
        categories={categories}
        activeCategoryId={activeCategoryId}
        onStartBlank={() => {
          void createBlankPage();
        }}
      />

      <section aria-label="Templates" className="tpl-section">
        <MobileHeader
          categories={categories}
          activeCategoryId={activeCategoryId}
          onStartBlank={() => {
            void createBlankPage();
          }}
        />

        {templatesQuery.isLoading ? (
          <LoadingState title="Loading templates" />
        ) : !templatesQuery.data?.length ? (
          <Text
            tag="p"
            size="m"
            color="content2"
            className="tpl-section__empty"
          >
            No templates in this category yet.
          </Text>
        ) : (
          <Arrange
            tag="ul"
            role="list"
            columns={{
              default: "repeat(2, min-content)",
              tablet: "repeat(2, minmax(0, 1fr))",
              mobile: "1fr",
            }}
            columnGap="72px"
            rowGap="60px"
            padding={0}
            margin={0}
            style={{ listStyle: "none" }}
          >
            {templatesQuery.data.map((template) => (
              <li key={template.id}>
                <TemplateCard
                  template={template}
                  categoryName={
                    categoryNameById.get(template.categoryId) ?? "Template"
                  }
                  isCreating={creatingTemplateId === template.id}
                  onUse={(templateId) => {
                    void createFromTemplate(templateId);
                  }}
                />
              </li>
            ))}
          </Arrange>
        )}
      </section>
      <Toast
        isOpen={error.length > 0}
        variant="danger"
        dismissTimeout={5000}
        onDismiss={() => setError("")}
      >
        <span role="alert">{error}</span>
      </Toast>
    </main>
  );
};
