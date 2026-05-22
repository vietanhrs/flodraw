import type { Folder, PageSummary } from "@src/types/api";

import { apiClient, runMutation } from "./api";

export interface FolderDetail extends Folder {
  pages: PageSummary[];
}

export const folderService = {
  async listFolders(teamId: string) {
    const { data } = await apiClient.get<{ folders: Folder[] }>("/folders", {
      params: { teamId },
    });
    return data.folders;
  },

  async getFolder(folderId: string) {
    const { data } = await apiClient.get<FolderDetail>(`/folders/${folderId}`);
    return data;
  },

  async createFolder(payload: { teamId: string; name: string }) {
    return runMutation(async () => {
      const { data } = await apiClient.post<Folder>("/folders", payload);
      return data;
    });
  },

  async renameFolder(folderId: string, name: string) {
    return runMutation(async () => {
      const { data } = await apiClient.patch<Folder>(`/folders/${folderId}`, {
        name,
      });
      return data;
    });
  },

  async deleteFolder(folderId: string) {
    return runMutation(async () => {
      await apiClient.delete(`/folders/${folderId}`);
    });
  },
};
