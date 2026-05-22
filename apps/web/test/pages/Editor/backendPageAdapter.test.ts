import { describe, expect, it } from "vitest";

import {
  backendPageToEditorPage,
  editorPageToBackendPageData,
} from "@src/pages/Editor/backendPageAdapter";
import type { Page, User } from "@src/types/api";

const user: User = {
  id: "user-1",
  email: "owner@flodraw.local",
  displayName: "Owner",
  isEmailVerified: true,
};

const basePage: Page = {
  id: "page-1",
  teamId: "team-1",
  folderIds: [],
  title: "Backend title",
  publishedSlug: null,
  publishedUrl: null,
  previewHtml: null,
  updatedAt: "2026-05-21T00:00:00Z",
  updatedBy: user,
  pageData: {},
  pageDataVersion: 1,
  createdAt: "2026-05-21T00:00:00Z",
  createdBy: user,
};

describe("backend page adapter", () => {
  it("uses backend title when legacy page data has no usable title", () => {
    expect(backendPageToEditorPage(basePage)).toMatchObject({
      title: "Backend title",
      rows: [],
    });
  });

  it("keeps legacy editor title when importing older page data", () => {
    const editorPage = backendPageToEditorPage({
      ...basePage,
      pageData: { title: "Legacy title", rows: [{ id: "row-1" }] },
    });

    expect(editorPage.title).toBe("Legacy title");
    expect(editorPage.rows).toEqual([{ id: "row-1" }]);
  });

  it("strips editor-only title before persisting page data to backend", () => {
    expect(
      editorPageToBackendPageData({
        title: "Editor title",
        backgroundColor: "#ffffff",
        paddingX: 0,
        paddingY: 0,
        rows: [],
      })
    ).toEqual({
      backgroundColor: "#ffffff",
      paddingX: 0,
      paddingY: 0,
      rows: [],
    });
  });
});
