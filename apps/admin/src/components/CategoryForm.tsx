import { Button, Modal, Stack, Switch, TextInput } from "@flodesk/grain";
import type { SubmitEvent } from "react";
import { useState } from "react";

import type { Category } from "@src/services/adminCatalog";
import {
  buildCategoryPayload,
  categoryValuesFrom,
  type CategoryFormValues,
} from "@src/components/formUtils";

interface CategoryFormProps {
  category?: Category | null;
  isOpen: boolean;
  isSaving?: boolean;
  onClose: () => void;
  onSubmit: (values: ReturnType<typeof buildCategoryPayload>) => Promise<void>;
}

export const CategoryForm = ({
  category,
  isOpen,
  isSaving,
  onClose,
  onSubmit,
}: CategoryFormProps) => {
  const [values, setValues] = useState<CategoryFormValues>(() =>
    categoryValuesFrom(category)
  );
  const [error, setError] = useState<string | null>(null);

  const update = <K extends keyof CategoryFormValues>(
    key: K,
    value: CategoryFormValues[K]
  ) => setValues((current) => ({ ...current, [key]: value }));

  const submit = async (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    try {
      setError(null);
      await onSubmit(buildCategoryPayload(values));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save category.");
    }
  };

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      hasCloseButton
      title={category ? "Edit category" : "New category"}
      cardMaxWidth="medium"
      disableCloseHandler={isSaving}
    >
      <form onSubmit={submit} className="admin-form">
        <Stack gap="m">
          <TextInput
            id="category-name"
            label="Name"
            value={values.name}
            onChange={(event) => update("name", event.target.value)}
            placeholder="Newsletter"
            isDisabled={isSaving}
          />
          <TextInput
            id="category-slug"
            label="Slug"
            value={values.slug}
            onChange={(event) => update("slug", event.target.value)}
            placeholder="newsletter"
            hint="Lowercase URL key. Spaces will be converted to hyphens."
            isDisabled={isSaving}
          />
          <TextInput
            id="category-sort-order"
            label="Sort order"
            type="number"
            value={values.sortOrder}
            onChange={(event) => update("sortOrder", event.target.value)}
            placeholder="10"
            isDisabled={isSaving}
          />
          <Switch
            id="category-active"
            label="Active"
            isActive={values.isActive}
            onChange={(event) => update("isActive", event.target.checked)}
            isDisabled={isSaving}
          />
          {error ? <p className="admin-form__error">{error}</p> : null}
          <div className="admin-form__actions">
            <Button type="button" variant="neutral" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" hasSpinner={isSaving} isDisabled={isSaving}>
              Save category
            </Button>
          </div>
        </Stack>
      </form>
    </Modal>
  );
};
