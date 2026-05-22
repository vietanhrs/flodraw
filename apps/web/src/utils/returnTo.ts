const fallbackPath = "/pages";

export const safeReturnTo = (value: string | null | undefined) => {
  if (!value) return fallbackPath;

  let url: URL;
  try {
    url = new URL(value, window.location.origin);
  } catch {
    return fallbackPath;
  }

  if (url.origin !== window.location.origin) {
    return fallbackPath;
  }
  if (url.pathname === "/login") {
    return fallbackPath;
  }

  return url.pathname + url.search + url.hash;
};

export const absoluteReturnTo = (path: string) =>
  new URL(path, window.location.origin).toString();
