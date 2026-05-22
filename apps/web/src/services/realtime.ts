export type ClientCollaborationMessage =
  | {
      type: "join";
      displayName?: string;
      color?: string;
    }
  | {
      type: "awareness";
      awareness?: unknown;
    }
  | {
      type: "doc-update";
      update: string;
      clientUpdateId?: string;
      pageData?: Record<string, unknown>;
      previewHtml?: string;
    }
  | {
      type: "leave";
    };

export interface CollaborationPresence {
  connectionId: string;
  userId: string;
  displayName: string;
  color?: string;
  role: string;
  awareness?: unknown;
}

export interface ServerCollaborationMessage {
  type:
    | "joined"
    | "presence-list"
    | "awareness"
    | "doc-update"
    | "doc-ack"
    | "error"
    | "kicked";
  connectionId?: string;
  userId?: string;
  displayName?: string;
  role?: string;
  stateVersion?: number;
  state?: string;
  presences?: CollaborationPresence[];
  awareness?: unknown;
  update?: string;
  updateId?: number;
  clientUpdateId?: string;
  code?: string;
  message?: string;
}

export const encodeBase64 = (update: Uint8Array) => {
  let binary = "";
  for (let index = 0; index < update.length; index += 1) {
    binary += String.fromCharCode(update[index]);
  }
  return btoa(binary);
};

export const decodeBase64 = (encoded: string) => {
  const binary = atob(encoded);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
};

export const collaborationUrlForPage = (pageId: string) => {
  const configured = import.meta.env.VITE_FLODRAW_API_BASE_URL as
    | string
    | undefined;
  const base = configured || window.location.origin;
  const url = new URL(`/v1/pages/${pageId}/collaboration`, base);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  return url.toString();
};
