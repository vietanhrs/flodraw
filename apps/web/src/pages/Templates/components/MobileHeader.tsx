import { Box, Select, Stack, Text } from "@flodesk/grain";
import { FlodeskLogo } from "@flodraw/ui";
import { useNavigate } from "react-router-dom";

import type { Category } from "@src/types/api";
import { ALL_CATEGORY_ID } from "../templateCategories";

interface MobileHeaderProps {
  categories: Category[];
  activeCategoryId: string;
  onStartBlank: () => void;
}

const SCRATCH_VALUE = "__start-from-scratch";

export const MobileHeader = ({
  categories,
  activeCategoryId,
  onStartBlank,
}: MobileHeaderProps) => {
  const navigate = useNavigate();

  const options = [
    ...categories.map((category) => ({
      value: category.id,
      content: category.name,
    })),
    { value: SCRATCH_VALUE, content: "Start from scratch" },
  ];

  return (
    <>
      <Stack gap="l" className="tpl-mobile">
        <Box alignSelf="start" paddingBottom="xl">
          <FlodeskLogo to="/pages" />
        </Box>
        <Text tag="h2" size="xxl" weight="medium" color="shade13">
          What's your goal?
        </Text>
      </Stack>
      <div className="tpl-mobile__filter">
        <Select
          aria-label="Filter templates by category"
          options={options}
          value={activeCategoryId}
          onChange={(option) => {
            if (option.value === SCRATCH_VALUE) {
              onStartBlank();
            } else if (option.value === ALL_CATEGORY_ID) {
              void navigate("/templates");
            } else {
              void navigate(`/templates?category=${option.value}`);
            }
          }}
        />
      </div>
    </>
  );
};
