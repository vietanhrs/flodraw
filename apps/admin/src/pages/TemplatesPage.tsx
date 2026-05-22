import {
  Button,
  IconButton,
  IconPencil,
  IconPlus,
  IconTrash,
  Select,
  Stack,
  Text,
  TextInput,
} from "@flodesk/grain";
import { useMemo, useState } from "react";

import {
  DestructiveActionDialog,
  EmptyState,
  ErrorState,
  LoadingState,
  TemplatePreviewCard,
} from "@flodraw/ui";
import { useAdminCatalogMutations } from "@src/hooks/useAdminCatalog";
import type {
  Category,
  Template,
  UpsertTemplatePayload,
} from "@src/services/adminCatalog";
import { StatusPill } from "@src/components/StatusPill";
import { TemplateForm } from "@src/components/TemplateForm";

interface TemplatesPageProps {
  categories?: Category[];
  templates?: Template[];
  isLoading?: boolean;
  error?: unknown;
}

const allCategoriesOption = { value: "all", content: "All categories" };

export const TemplatesPage = ({
  categories = [],
  templates = [],
  isLoading,
  error,
}: TemplatesPageProps) => {
  const [query, setQuery] = useState("");
  const [categoryId, setCategoryId] = useState("all");
  const [editing, setEditing] = useState<Template | null>(null);
  const [deactivating, setDeactivating] = useState<Template | null>(null);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [isWorking, setIsWorking] = useState(false);
  const { saveTemplate, deactivateTemplate } = useAdminCatalogMutations();

  const categoryById = useMemo(
    () => new Map(categories.map((category) => [category.id, category])),
    [categories]
  );

  const categoryOptions = useMemo(
    () => [
      allCategoriesOption,
      ...categories.map((category) => ({
        value: category.id,
        content: category.name,
      })),
    ],
    [categories]
  );

  const filteredTemplates = useMemo(() => {
    const normalizedQuery = query.trim().toLowerCase();
    return templates
      .filter((template) =>
        categoryId === "all" ? true : template.categoryId === categoryId
      )
      .filter((template) => {
        if (!normalizedQuery) return true;
        return [template.name, template.slug, template.description ?? ""]
          .join(" ")
          .toLowerCase()
          .includes(normalizedQuery);
      })
      .sort(
        (left, right) =>
          (left.sortOrder ?? 0) - (right.sortOrder ?? 0) ||
          left.name.localeCompare(right.name)
      );
  }, [categoryId, query, templates]);

  const openCreate = () => {
    setEditing(null);
    setIsFormOpen(true);
  };

  const openEdit = (template: Template) => {
    setEditing(template);
    setIsFormOpen(true);
  };

  const submit = async (payload: UpsertTemplatePayload) => {
    setIsWorking(true);
    try {
      await saveTemplate(editing?.id, payload);
      setIsFormOpen(false);
      setEditing(null);
    } finally {
      setIsWorking(false);
    }
  };

  const confirmDeactivate = async () => {
    if (!deactivating) return;
    setIsWorking(true);
    try {
      await deactivateTemplate(deactivating.id);
      setDeactivating(null);
    } finally {
      setIsWorking(false);
    }
  };

  if (isLoading) return <LoadingState title="Loading templates" />;
  if (error) return <ErrorState title="Could not load templates" />;

  return (
    <Stack gap="l">
      <div className="admin-section-header">
        <div>
          <Text tag="h1" size="xxl" weight="medium" color="shade13">
            Templates
          </Text>
          <Text tag="p" size="m" color="content2">
            Create, preview, activate, and retire reusable page templates.
          </Text>
        </div>
        <Button
          icon={<IconPlus />}
          onClick={openCreate}
          isDisabled={!categories.length}
        >
          New template
        </Button>
      </div>

      <div className="admin-filter-row">
        <TextInput
          id="template-search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Search templates"
          label="Search"
        />
        <Select
          id="template-category-filter"
          label="Category"
          value={categoryId}
          options={categoryOptions}
          onChange={(option) => setCategoryId(option.value)}
        />
      </div>

      {filteredTemplates.length ? (
        <div className="admin-template-grid">
          {filteredTemplates.map((template) => {
            const category = categoryById.get(template.categoryId);
            return (
              <article className="admin-template-item" key={template.id}>
                <TemplatePreviewCard
                  title={template.name}
                  category={
                    category
                      ? { id: category.id, label: category.name }
                      : undefined
                  }
                  previewHtml={template.previewHtml}
                  initialPageData={template.initialPageData}
                  actions={
                    <>
                      <StatusPill isActive={template.isActive} />
                      <IconButton
                        aria-label={`Edit ${template.name}`}
                        icon={<IconPencil />}
                        onClick={() => openEdit(template)}
                      />
                      <IconButton
                        aria-label={`Deactivate ${template.name}`}
                        icon={<IconTrash />}
                        variant="danger"
                        isDisabled={!template.isActive}
                        onClick={() => setDeactivating(template)}
                      />
                    </>
                  }
                />
              </article>
            );
          })}
        </div>
      ) : (
        <EmptyState
          title="No templates found"
          body={
            categories.length
              ? "Adjust the filters or create a new template."
              : "Create a category first, then add templates."
          }
        />
      )}

      {isFormOpen ? (
        <TemplateForm
          key={editing?.id ?? "new-template"}
          template={editing}
          categories={categories}
          isOpen
          isSaving={isWorking}
          onClose={() => setIsFormOpen(false)}
          onSubmit={submit}
        />
      ) : null}
      <DestructiveActionDialog
        isOpen={Boolean(deactivating)}
        title="Deactivate template"
        body={
          deactivating
            ? `Deactivate “${deactivating.name}”? It will stop appearing in user-facing template browse flows.`
            : ""
        }
        confirmLabel="Deactivate"
        isWorking={isWorking}
        onClose={() => setDeactivating(null)}
        onConfirm={confirmDeactivate}
      />
    </Stack>
  );
};
