import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import * as Y from "yjs";

import {
  collaborationUrlForPage,
  decodeBase64,
  encodeBase64,
  type ClientCollaborationMessage,
  type CollaborationPresence,
  type ServerCollaborationMessage,
} from "@src/services/realtime";
import type { User } from "@src/types/api";
import type { PageData } from "@src/pages/Editor/state/types";

interface UsePageCollaborationParams {
  enabled?: boolean;
  pageId: string;
  page: PageData;
  user: User;
  onRemotePage: (page: PageData) => void;
  pageDataSnapshot?: (page: PageData) => Record<string, unknown>;
  previewHtmlSnapshot?: (page: PageData) => string;
}

type CollaborationStatus = "connecting" | "connected" | "offline" | "error";

const docMapName = "editor";
const pageKey = "page";
const localOrigin = "flodraw-local";
const remoteOrigin = "flodraw-remote";
const publishSnapshotOrigin = "flodraw-publish-snapshot";
const ACK_TIMEOUT_MS = 5_000;

interface PendingAck {
  promise: Promise<void>;
  resolve: () => void;
  reject: (error: Error) => void;
  timeoutId: number;
}

const isPageData = (value: unknown): value is PageData =>
  typeof value === "object" &&
  value !== null &&
  typeof (value as PageData).title === "string" &&
  Array.isArray((value as PageData).rows);

const userColor = (userId: string) => {
  const colors = ["#0d9488", "#7c3aed", "#d97706", "#2563eb", "#be123c"];
  let hash = 0;
  for (const char of userId) hash = (hash + char.charCodeAt(0)) % colors.length;
  return colors[hash];
};

export const usePageCollaboration = ({
  enabled = true,
  pageId,
  page,
  user,
  onRemotePage,
  pageDataSnapshot,
  previewHtmlSnapshot,
}: UsePageCollaborationParams) => {
  const [status, setStatus] = useState<CollaborationStatus>("connecting");
  const [error, setError] = useState<string | null>(null);
  const [presences, setPresences] = useState<CollaborationPresence[]>([]);
  const docRef = useRef<Y.Doc | null>(null);
  const socketRef = useRef<WebSocket | null>(null);
  const joinedRef = useRef(false);
  const latestPageRef = useRef(page);
  const applyingRemoteRef = useRef(false);
  const sentBootstrapRef = useRef(false);
  const pendingAcksRef = useRef<Map<string, PendingAck>>(new Map());
  const nextClientUpdateIdRef = useRef(0);

  const displayName = user.displayName || user.email;
  const color = useMemo(() => userColor(user.id), [user.id]);

  useEffect(() => {
    latestPageRef.current = page;
  }, [page]);

  const clearPendingAck = useCallback((clientUpdateId: string) => {
    const pending = pendingAcksRef.current.get(clientUpdateId);
    if (!pending) return;
    window.clearTimeout(pending.timeoutId);
    pending.resolve();
    pendingAcksRef.current.delete(clientUpdateId);
  }, []);

  const rejectPendingAcks = useCallback((error: Error) => {
    for (const [clientUpdateId, pending] of pendingAcksRef.current) {
      window.clearTimeout(pending.timeoutId);
      pending.reject(error);
      pendingAcksRef.current.delete(clientUpdateId);
    }
  }, []);

  const flushPendingUpdates = useCallback(async () => {
    const pending = Array.from(pendingAcksRef.current.values());
    if (pending.length === 0) return;
    await Promise.all(pending.map((ack) => ack.promise));
  }, []);

  const encodeSnapshotUpdate = useCallback((snapshot: PageData) => {
    const currentDoc = docRef.current;
    const doc = currentDoc ?? new Y.Doc();
    const map = doc.getMap<unknown>(docMapName);
    doc.transact(() => {
      map.set(pageKey, snapshot);
    }, publishSnapshotOrigin);
    const encoded = encodeBase64(Y.encodeStateAsUpdate(doc));
    if (!currentDoc) {
      doc.destroy();
    }
    return encoded;
  }, []);

  useEffect(() => {
    if (!enabled) {
      return;
    }

    const doc = new Y.Doc();
    const map = doc.getMap<unknown>(docMapName);
    const socket = new WebSocket(collaborationUrlForPage(pageId));

    docRef.current = doc;
    socketRef.current = socket;
    joinedRef.current = false;
    sentBootstrapRef.current = false;
    queueMicrotask(() => {
      setStatus("connecting");
      setError(null);
      setPresences([]);
    });

    const applyPageFromDoc = () => {
      const remotePage = map.get(pageKey);
      if (!isPageData(remotePage)) return;
      if (
        JSON.stringify(remotePage) === JSON.stringify(latestPageRef.current)
      ) {
        return;
      }
      applyingRemoteRef.current = true;
      onRemotePage(remotePage);
      latestPageRef.current = remotePage;
      queueMicrotask(() => {
        applyingRemoteRef.current = false;
      });
    };

    const sendDocUpdate = (update: Uint8Array, origin: unknown) => {
      if (origin !== localOrigin || !joinedRef.current) return;
      if (socket.readyState !== WebSocket.OPEN) return;
      const clientUpdateId = `${pageId}:${Date.now().toString(36)}:${(nextClientUpdateIdRef.current += 1).toString(
        36
      )}`;
      let resolveAck!: () => void;
      let rejectAck!: (error: Error) => void;
      const promise = new Promise<void>((resolve, reject) => {
        resolveAck = resolve;
        rejectAck = reject;
      });
      void promise.catch(() => undefined);
      const timeoutId = window.setTimeout(() => {
        pendingAcksRef.current.delete(clientUpdateId);
        rejectAck(new Error("Timed out waiting for collaboration update ack."));
      }, ACK_TIMEOUT_MS);
      pendingAcksRef.current.set(clientUpdateId, {
        promise,
        resolve: resolveAck,
        reject: rejectAck,
        timeoutId,
      });
      const currentPage = latestPageRef.current;
      const payload: ClientCollaborationMessage = {
        type: "doc-update",
        update: encodeBase64(update),
        clientUpdateId,
        pageData: pageDataSnapshot?.(currentPage),
        previewHtml: previewHtmlSnapshot?.(currentPage),
      };
      try {
        socket.send(JSON.stringify(payload));
      } catch (error) {
        window.clearTimeout(timeoutId);
        pendingAcksRef.current.delete(clientUpdateId);
        rejectAck(error instanceof Error ? error : new Error("Send failed."));
      }
    };

    const bootstrapIfNeeded = () => {
      if (sentBootstrapRef.current || map.has(pageKey)) return;
      sentBootstrapRef.current = true;
      doc.transact(() => {
        map.set(pageKey, latestPageRef.current);
      }, localOrigin);
    };

    doc.on("update", sendDocUpdate);
    map.observe(applyPageFromDoc);

    socket.addEventListener("open", () => {
      socket.send(
        JSON.stringify({
          type: "join",
          displayName,
          color,
        })
      );
    });

    socket.addEventListener("message", (event) => {
      const message = JSON.parse(
        String(event.data)
      ) as ServerCollaborationMessage;

      if (message.type === "joined") {
        joinedRef.current = true;
        if (message.state) {
          Y.applyUpdate(doc, decodeBase64(message.state), remoteOrigin);
        }
        return;
      }

      if (message.type === "doc-update" && message.update) {
        Y.applyUpdate(doc, decodeBase64(message.update), remoteOrigin);
        return;
      }

      if (message.type === "doc-ack" && message.clientUpdateId) {
        clearPendingAck(message.clientUpdateId);
        return;
      }

      if (message.type === "presence-list") {
        setPresences(message.presences ?? []);
        bootstrapIfNeeded();
        setStatus("connected");
        return;
      }

      if (message.type === "awareness") {
        const connectionId = message.connectionId;
        if (!connectionId) return;
        setPresences((current) => {
          const next = current.filter(
            (presence) => presence.connectionId !== connectionId
          );
          if (message.awareness === null) return next;
          return [
            ...next,
            {
              connectionId,
              userId: message.userId ?? "",
              displayName: message.displayName ?? "Collaborator",
              role: message.role ?? "editor",
              awareness: message.awareness,
            },
          ];
        });
        return;
      }

      if (message.type === "error" || message.type === "kicked") {
        setStatus("error");
        setError(
          message.message ?? message.code ?? "Collaboration disconnected."
        );
      }
    });

    socket.addEventListener("close", () => {
      joinedRef.current = false;
      rejectPendingAcks(new Error("Collaboration connection closed."));
      setStatus((current) => (current === "error" ? current : "offline"));
    });

    socket.addEventListener("error", () => {
      rejectPendingAcks(new Error("Collaboration connection failed."));
      setStatus("error");
      setError("Could not connect to realtime collaboration.");
    });

    return () => {
      doc.off("update", sendDocUpdate);
      map.unobserve(applyPageFromDoc);
      rejectPendingAcks(new Error("Collaboration session ended."));
      socket.close(1000, "leaving page");
      doc.destroy();
    };
  }, [
    clearPendingAck,
    color,
    displayName,
    enabled,
    onRemotePage,
    pageDataSnapshot,
    pageId,
    previewHtmlSnapshot,
    rejectPendingAcks,
  ]);

  useEffect(() => {
    if (!enabled || applyingRemoteRef.current || !joinedRef.current) return;
    const doc = docRef.current;
    if (!doc) return;
    const map = doc.getMap<unknown>(docMapName);
    const existing = map.get(pageKey);
    if (JSON.stringify(existing) === JSON.stringify(page)) return;
    doc.transact(() => {
      map.set(pageKey, page);
    }, localOrigin);
  }, [enabled, page]);

  return {
    status: enabled ? status : "offline",
    error,
    presences,
    encodeSnapshotUpdate,
    flushPendingUpdates,
  };
};
