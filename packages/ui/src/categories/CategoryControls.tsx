import { Select } from "@flodesk/grain";

export interface CategoryOption {
  id: string;
  label: string;
  description?: string;
}

interface CategoryControlProps {
  categories: CategoryOption[];
  activeCategoryId: string;
  onChange: (categoryId: string) => void;
  allLabel?: string;
}

export const CategorySidebar = ({
  categories,
  activeCategoryId,
  onChange,
}: CategoryControlProps) => (
  <nav className="fd-category-list" aria-label="Template categories">
    {categories.map((category) => (
      <button
        key={category.id}
        type="button"
        className={
          "fd-category-list__item" +
          (category.id === activeCategoryId
            ? " fd-category-list__item--active"
            : "")
        }
        aria-current={category.id === activeCategoryId ? "page" : undefined}
        onClick={() => onChange(category.id)}
      >
        {category.label}
      </button>
    ))}
  </nav>
);

export const CategorySelect = ({
  categories,
  activeCategoryId,
  onChange,
}: CategoryControlProps) => (
  <Select
    aria-label="Select category"
    value={activeCategoryId}
    options={categories.map((category) => ({
      value: category.id,
      content: category.label,
    }))}
    onChange={(option) => onChange(String(option.value))}
  />
);

export const CategoryTag = ({
  category,
  isActive,
}: {
  category: CategoryOption;
  isActive?: boolean;
}) => (
  <span
    className={"fd-category-tag" + (isActive ? " fd-category-tag--active" : "")}
  >
    {category.label}
  </span>
);
