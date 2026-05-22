import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { folderService } from "@src/services/folders";

import { mockApiClient, primeCsrf } from "../testApiClient";

describe("folderService", () => {
  beforeEach(() => {
    sessionStorage.clear();
    primeCsrf();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("reads folders and folder details from backend endpoints", async () => {
    const folder = {
      id: "folder-1",
      teamId: "team-1",
      name: "Newsletters",
      createdAt: "2026-05-21T00:00:00Z",
      updatedAt: "2026-05-21T00:00:00Z",
    };
    const { calls } = mockApiClient({
      "GET /folders": { folders: [folder] },
      "GET /folders/folder-1": { ...folder, pages: [] },
    });

    await expect(folderService.listFolders("team-1")).resolves.toEqual([
      folder,
    ]);
    await expect(folderService.getFolder("folder-1")).resolves.toMatchObject({
      id: "folder-1",
      pages: [],
    });

    expect(calls).toMatchObject([
      {
        method: "get",
        url: "/folders",
        config: { params: { teamId: "team-1" } },
      },
      { method: "get", url: "/folders/folder-1" },
    ]);
  });

  it("writes folder mutations through csrf-protected endpoints", async () => {
    const created = {
      id: "folder-1",
      teamId: "team-1",
      name: "Newsletters",
      createdAt: "2026-05-21T00:00:00Z",
      updatedAt: "2026-05-21T00:00:00Z",
    };
    const renamed = { ...created, name: "Campaigns" };
    const { calls } = mockApiClient({
      "POST /folders": created,
      "PATCH /folders/folder-1": renamed,
    });

    await expect(
      folderService.createFolder({ teamId: "team-1", name: "Newsletters" })
    ).resolves.toEqual(created);
    await expect(
      folderService.renameFolder("folder-1", "Campaigns")
    ).resolves.toEqual(renamed);
    await expect(
      folderService.deleteFolder("folder-1")
    ).resolves.toBeUndefined();

    expect(calls).toMatchObject([
      {
        method: "post",
        url: "/folders",
        body: { teamId: "team-1", name: "Newsletters" },
      },
      {
        method: "patch",
        url: "/folders/folder-1",
        body: { name: "Campaigns" },
      },
      { method: "delete", url: "/folders/folder-1" },
    ]);
  });
});
