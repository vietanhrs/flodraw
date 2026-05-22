import {
  Button,
  Modal,
  Select,
  Stack,
  Switch,
  Text,
  TextInput,
  Textarea,
} from "@flodesk/grain";
import type { SubmitEvent } from "react";
import { useMemo, useState } from "react";

import { PageDataRenderer, PreviewFrame } from "@flodraw/ui";
import type { Category, Template } from "@src/services/adminCatalog";
import {
  buildTemplatePayload,
  templateValuesFrom,
  type TemplateFormValues,
} from "@src/components/formUtils";

interface TemplateFormProps {
  template?: Template | null;
  categories: Category[];
  isOpen: boolean;
  isSaving?: boolean;
  onClose: () => void;
  onSubmit: (values: ReturnType<typeof buildTemplatePayload>) => Promise<void>;
}

export const TemplateForm = ({
  template,
  categories,
  isOpen,
  isSaving,
  onClose,
  onSubmit,
}: TemplateFormProps) => {
  const firstCategoryId = categories[0]?.id ?? "";
  const [values, setValues] = useState<TemplateFormValues>(() =>
    templateValuesFrom(template, firstCategoryId)
  );
  const [error, setError] = useState<string | null>(null);

  const categoryOptions = useMemo(
    () =>
      categories.map((category) => ({
        value: category.id,
        content: category.name,
        isDisabled: !category.isActive,
      })),
    [categories]
  );

  const update = <K extends keyof TemplateFormValues>(
    key: K,
    value: TemplateFormValues[K]
  ) => setValues((current) => ({ ...current, [key]: value }));

  const previewData = useMemo(() => {
    if (values.previewHtml.trim()) return null;
    try {
      return JSON.parse(values.initialPageData);
    } catch {
      return null;
    }
  }, [values.initialPageData, values.previewHtml]);

  const submit = async (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    try {
      setError(null);
      await onSubmit(buildTemplatePayload(values));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save template.");
    }
  };

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      hasCloseButton
      title={template ? "Edit template" : "New template"}
      cardMaxWidth="wide"
      cardMaxHeight="calc(100svh - 48px)"
      disableCloseHandler={isSaving}
    >
      <form onSubmit={submit} className="admin-template-form">
        <div className="admin-template-form__grid">
          <Stack gap="m">
            <Select
              id="template-category"
              label="Category"
              value={values.categoryId}
              options={categoryOptions}
              onChange={(option) => update("categoryId", option.value)}
              placeholder="Select category"
              isDisabled={isSaving}
            />
            <TextInput
              id="template-name"
              label="Name"
              value={values.name}
              onChange={(event) => update("name", event.target.value)}
              placeholder="Launch update"
              isDisabled={isSaving}
            />
            <TextInput
              id="template-slug"
              label="Slug"
              value={values.slug}
              onChange={(event) => update("slug", event.target.value)}
              placeholder="launch-update"
              isDisabled={isSaving}
            />
            <Textarea
              id="template-description"
              label="Description"
              value={values.description}
              onChange={(event) => update("description", event.target.value)}
              rows={3}
              isDisabled={isSaving}
            />
            <div className="admin-form__split">
              <TextInput
                id="template-page-data-version"
                label="PageData version"
                type="number"
                value={values.initialPageDataVersion}
                onChange={(event) =>
                  update("initialPageDataVersion", event.target.value)
                }
                isDisabled={isSaving}
              />
              <TextInput
                id="template-sort-order"
                label="Sort order"
                type="number"
                value={values.sortOrder}
                onChange={(event) => update("sortOrder", event.target.value)}
                isDisabled={isSaving}
              />
            </div>
            <Switch
              id="template-active"
              label="Active"
              isActive={values.isActive}
              onChange={(event) => update("isActive", event.target.checked)}
              isDisabled={isSaving}
            />
          </Stack>

          <Stack gap="m">
            <Textarea
              id="template-page-data"
              label="Initial PageData JSON"
              value={values.initialPageData}
              onChange={(event) =>
                update("initialPageData", event.target.value)
              }
              rows={12}
              isDisabled={isSaving}
            />
            <Textarea
              id="template-preview-html"
              label="Preview HTML"
              value={values.previewHtml}
              onChange={(event) => update("previewHtml", event.target.value)}
              rows={8}
              hint="When present, preview HTML is used ahead of PageData."
              isDisabled={isSaving}
            />
          </Stack>

          <section className="admin-template-form__preview">
            <Text tag="h3" size="m" weight="medium" color="shade13">
              Preview
            </Text>
            {values.previewHtml.trim() ? (
              <PreviewFrame
                title="Template preview"
                html={values.previewHtml}
              />
            ) : previewData ? (
              <PageDataRenderer pageData={previewData} />
            ) : (
              <div className="admin-preview-empty">
                Preview needs valid JSON.
              </div>
            )}
          </section>
        </div>

        {error ? <p className="admin-form__error">{error}</p> : null}
        <div className="admin-form__actions">
          <Button type="button" variant="neutral" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" hasSpinner={isSaving} isDisabled={isSaving}>
            Save template
          </Button>
        </div>
      </form>
    </Modal>
  );
};
