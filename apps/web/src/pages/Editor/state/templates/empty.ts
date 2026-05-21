import type { PageData } from "../types";

export const createEmptyPage = (): PageData => ({
  title: "Untitled page",
  backgroundColor: "#ffffff",
  paddingX: 0,
  paddingY: 0,
  rows: [],
});
