import { Stack, Text } from "@flodesk/grain";
import { FlodeskLogo } from "@flodraw/ui";
import { Link } from "react-router-dom";

import type { Category } from "@src/types/api";
import { ALL_CATEGORY_ID } from "../templateCategories";

interface SidebarProps {
  categories: Category[];
  activeCategoryId: string;
  onStartBlank: () => void;
}

export const Sidebar = ({
  categories,
  activeCategoryId,
  onStartBlank,
}: SidebarProps) => {
  return (
    <aside aria-label="Template categories" className="tpl-sidebar">
      <FlodeskLogo to="/pages" />

      <Stack gap="xl" className="tpl-sidebar__inner">
        <Text
          tag="h2"
          size="xl"
          weight="medium"
          color="shade13"
          className="tpl-sidebar__heading"
        >
          What's your goal?
        </Text>
        <Stack tag="nav" gap="s" aria-label="Template categories">
          {categories.map((category) => {
            const isActive = category.id === activeCategoryId;
            const to =
              category.id === ALL_CATEGORY_ID
                ? "/templates"
                : `/templates?category=${category.id}`;
            return (
              <Link
                key={category.id}
                to={to}
                aria-current={isActive ? "page" : undefined}
                className={
                  "tpl-sidebar__link" +
                  (isActive ? " tpl-sidebar__link--active" : "")
                }
              >
                {category.name}
              </Link>
            );
          })}
          <button
            type="button"
            onClick={onStartBlank}
            className="tpl-sidebar__link tpl-sidebar__link--action"
          >
            Start from scratch
          </button>
        </Stack>
      </Stack>
    </aside>
  );
};
