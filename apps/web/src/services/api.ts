import { apiClient, authService, toApiError } from "@flodraw/contracts";

export { apiClient, toApiError };

export const ensureMutationCsrf = async () => {
  await authService().ensureCsrf();
};

export const runMutation = async <T>(request: () => Promise<T>) => {
  await ensureMutationCsrf();
  return request();
};
