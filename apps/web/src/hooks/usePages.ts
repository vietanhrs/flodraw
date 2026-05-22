import useSWR, { useSWRConfig } from "swr";

import { folderService } from "@src/services/folders";
import { pageService, type ListPagesParams } from "@src/services/pages";
import type {
  CreatePagePayload,
  Page,
  PublishPagePayload,
  UpdatePagePayload,
} from "@src/types/api";

export const pageKeys = {
  pages: (params: ListPagesParams | null) =>
    params
      ? [
          "web.pages",
          params.teamId,
          params.folderId ?? "all",
          params.published === undefined ? "any" : String(params.published),
          params.q ?? "",
        ]
      : null,
  page: (pageId?: string) => (pageId ? ["web.page", pageId] : null),
  folders: (teamId?: string | null) =>
    teamId ? ["web.folders", teamId] : null,
};

const isPagesKey = (key: unknown) =>
  Array.isArray(key) &&
  (key[0] === "web.pages" || key[0] === "web.page" || key[0] === "web.folders");

export const usePages = (params: ListPagesParams | null) =>
  useSWR(pageKeys.pages(params), () => pageService.listPages(params!));

export const usePage = (pageId?: string) =>
  useSWR(pageKeys.page(pageId), () => pageService.getPage(pageId!));

export const useFolders = (teamId?: string | null) =>
  useSWR(pageKeys.folders(teamId), () => folderService.listFolders(teamId!));

export const usePageMutations = () => {
  const { mutate } = useSWRConfig();
  const invalidate = async () => {
    await mutate(isPagesKey, undefined, { revalidate: true });
  };

  const updateCachedPage = async (page: Page) => {
    await mutate(pageKeys.page(page.id), page, { revalidate: false });
    await invalidate();
  };

  return {
    async createPage(payload: CreatePagePayload) {
      const page = await pageService.createPage(payload);
      await updateCachedPage(page);
      return page;
    },

    async updatePage(pageId: string, payload: UpdatePagePayload) {
      const page = await pageService.updatePage(pageId, payload);
      await updateCachedPage(page);
      return page;
    },

    async deletePage(pageId: string) {
      await pageService.deletePage(pageId);
      await mutate(pageKeys.page(pageId), undefined, { revalidate: false });
      await invalidate();
    },

    async duplicatePage(
      pageId: string,
      payload?: { title?: string; folderIds?: string[] }
    ) {
      const page = await pageService.duplicatePage(pageId, payload);
      await updateCachedPage(page);
      return page;
    },

    async publishPage(pageId: string, payload?: PublishPagePayload) {
      const page = await pageService.publishPage(pageId, payload);
      await updateCachedPage(page);
      return page;
    },

    async unpublishPage(pageId: string) {
      const page = await pageService.unpublishPage(pageId);
      await updateCachedPage(page);
      return page;
    },

    async addToFolder(pageId: string, folderId: string) {
      await pageService.addToFolder(pageId, folderId);
      await invalidate();
    },

    async removeFromFolder(pageId: string, folderId: string) {
      await pageService.removeFromFolder(pageId, folderId);
      await invalidate();
    },

    async createFolder(teamId: string, name: string) {
      const folder = await folderService.createFolder({ teamId, name });
      await invalidate();
      return folder;
    },

    async renameFolder(folderId: string, name: string) {
      const folder = await folderService.renameFolder(folderId, name);
      await invalidate();
      return folder;
    },

    async deleteFolder(folderId: string) {
      await folderService.deleteFolder(folderId);
      await invalidate();
    },
  };
};
