import {
  Button,
  IconButton,
  IconPencil,
  IconPlus,
  IconTrash,
  Stack,
  Text,
} from "@flodesk/grain";
import { useMemo, useState } from "react";

import {
  DestructiveActionDialog,
  EmptyState,
  ErrorState,
  LoadingState,
} from "@flodraw/ui";
import { useAdminCatalogMutations } from "@src/hooks/useAdminCatalog";
import type {
  Category,
  UpsertCategoryPayload,
} from "@src/services/adminCatalog";
import { StatusPill } from "@src/components/StatusPill";
import { CategoryForm } from "@src/components/CategoryForm";

interface CategoriesPageProps {
  categories?: Category[];
  isLoading?: boolean;
  error?: unknown;
}

export const CategoriesPage = ({
  categories = [],
  isLoading,
  error,
}: CategoriesPageProps) => {
  const [editing, setEditing] = useState<Category | null>(null);
  const [deactivating, setDeactivating] = useState<Category | null>(null);
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [isWorking, setIsWorking] = useState(false);
  const { saveCategory, deactivateCategory } = useAdminCatalogMutations();

  const sortedCategories = useMemo(
    () =>
      [...categories].sort(
        (left, right) =>
          left.sortOrder - right.sortOrder ||
          left.name.localeCompare(right.name)
      ),
    [categories]
  );

  const openCreate = () => {
    setEditing(null);
    setIsFormOpen(true);
  };

  const openEdit = (category: Category) => {
    setEditing(category);
    setIsFormOpen(true);
  };

  const submit = async (payload: UpsertCategoryPayload) => {
    setIsWorking(true);
    try {
      await saveCategory(editing?.id, payload);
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
      await deactivateCategory(deactivating.id);
      setDeactivating(null);
    } finally {
      setIsWorking(false);
    }
  };

  if (isLoading) return <LoadingState title="Loading categories" />;
  if (error) return <ErrorState title="Could not load categories" />;

  return (
    <Stack gap="l">
      <div className="admin-section-header">
        <div>
          <Text tag="h1" size="xxl" weight="medium" color="shade13">
            Categories
          </Text>
          <Text tag="p" size="m" color="content2">
            Manage template browsing and assignment groups.
          </Text>
        </div>
        <Button icon={<IconPlus />} onClick={openCreate}>
          New category
        </Button>
      </div>

      {sortedCategories.length ? (
        <div className="admin-table" role="table" aria-label="Categories">
          <div className="admin-table__row admin-table__row--head" role="row">
            <span>Name</span>
            <span>Slug</span>
            <span>Sort</span>
            <span>Status</span>
            <span>Actions</span>
          </div>
          {sortedCategories.map((category) => (
            <div className="admin-table__row" role="row" key={category.id}>
              <span>{category.name}</span>
              <code>{category.slug}</code>
              <span>{category.sortOrder}</span>
              <StatusPill isActive={category.isActive} />
              <span className="admin-row-actions">
                <IconButton
                  aria-label={`Edit ${category.name}`}
                  icon={<IconPencil />}
                  onClick={() => openEdit(category)}
                />
                <IconButton
                  aria-label={`Deactivate ${category.name}`}
                  icon={<IconTrash />}
                  variant="danger"
                  isDisabled={!category.isActive}
                  onClick={() => setDeactivating(category)}
                />
              </span>
            </div>
          ))}
        </div>
      ) : (
        <EmptyState
          title="No categories yet"
          body="Create a category before adding templates."
        />
      )}

      {isFormOpen ? (
        <CategoryForm
          key={editing?.id ?? "new-category"}
          category={editing}
          isOpen
          isSaving={isWorking}
          onClose={() => setIsFormOpen(false)}
          onSubmit={submit}
        />
      ) : null}
      <DestructiveActionDialog
        isOpen={Boolean(deactivating)}
        title="Deactivate category"
        body={
          deactivating
            ? `Deactivate “${deactivating.name}”? Existing templates keep their category but this category leaves active browsing.`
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
