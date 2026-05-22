import type {
  CreatePagePayload,
  Page,
  PageSummary,
  PublishPagePayload,
  UpdatePagePayload,
} from "@src/types/api";

import { apiClient, runMutation } from "./api";

export interface ListPagesParams {
  teamId: string;
  folderId?: string;
  published?: boolean;
  q?: string;
}

export const pageService = {
  async listPages(params: ListPagesParams) {
    const { data } = await apiClient.get<{ pages: PageSummary[] }>("/pages", {
      params,
    });
    return data.pages;
  },

  async getPage(pageId: string) {
    const { data } = await apiClient.get<Page>(`/pages/${pageId}`);
    return data;
  },

  async createPage(payload: CreatePagePayload) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Page>("/pages", payload);
      return data;
    });
  },

  async updatePage(pageId: string, payload: UpdatePagePayload) {
    return runMutation(async () => {
      const { data } = await apiClient.patch<Page>(`/pages/${pageId}`, payload);
      return data;
    });
  },

  async deletePage(pageId: string) {
    return runMutation(async () => {
      await apiClient.delete(`/pages/${pageId}`);
    });
  },

  async duplicatePage(
    pageId: string,
    payload?: { title?: string; folderIds?: string[] }
  ) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Page>(
        `/pages/${pageId}/duplicate`,
        payload ?? {}
      );
      return data;
    });
  },

  async publishPage(pageId: string, payload?: PublishPagePayload) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Page>(
        `/pages/${pageId}/publish`,
        payload ?? {}
      );
      return data;
    });
  },

  async unpublishPage(pageId: string) {
    return runMutation(async () => {
      const { data } = await apiClient.delete<Page>(`/pages/${pageId}/publish`);
      return data;
    });
  },

  async addToFolder(pageId: string, folderId: string) {
    return runMutation(async () => {
      await apiClient.put(`/pages/${pageId}/folders/${folderId}`);
    });
  },

  async removeFromFolder(pageId: string, folderId: string) {
    return runMutation(async () => {
      await apiClient.delete(`/pages/${pageId}/folders/${folderId}`);
    });
  },
};
