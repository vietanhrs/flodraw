import type { AxiosResponse } from "axios";
import { vi } from "vitest";

import { apiClient } from "@src/services/api";

export interface ApiCall {
  method: "get" | "post" | "patch" | "put" | "delete";
  url: string;
  body?: unknown;
  config?: unknown;
}

const response = (data: unknown): AxiosResponse =>
  ({
    data,
    status: 200,
    statusText: "OK",
    headers: {},
    config: {},
  }) as AxiosResponse;

export const mockApiClient = (responses: Record<string, unknown> = {}) => {
  const calls: ApiCall[] = [];
  const dataFor = (method: string, url: string) =>
    responses[method.toUpperCase() + " " + url] ?? {};

  vi.spyOn(apiClient, "get").mockImplementation((async (
    url: string,
    config?: unknown
  ) => {
    calls.push({ method: "get", url, config });
    return response(dataFor("get", url));
  }) as never);
  vi.spyOn(apiClient, "post").mockImplementation((async (
    url: string,
    body?: unknown,
    config?: unknown
  ) => {
    calls.push({ method: "post", url, body, config });
    return response(dataFor("post", url));
  }) as never);
  vi.spyOn(apiClient, "patch").mockImplementation((async (
    url: string,
    body?: unknown,
    config?: unknown
  ) => {
    calls.push({ method: "patch", url, body, config });
    return response(dataFor("patch", url));
  }) as never);
  vi.spyOn(apiClient, "put").mockImplementation((async (
    url: string,
    body?: unknown,
    config?: unknown
  ) => {
    calls.push({ method: "put", url, body, config });
    return response(dataFor("put", url));
  }) as never);
  vi.spyOn(apiClient, "delete").mockImplementation((async (
    url: string,
    config?: unknown
  ) => {
    calls.push({ method: "delete", url, config });
    return response(dataFor("delete", url));
  }) as never);

  return { calls };
};

export const primeCsrf = () => {
  sessionStorage.setItem("flodraw.csrfToken", "csrf-token");
};
