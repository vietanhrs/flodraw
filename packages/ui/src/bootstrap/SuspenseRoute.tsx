import { Suspense, type ReactNode } from "react";

import { ErrorBoundary } from "./ErrorBoundary";
import { LoadingState } from "./States";

export const SuspenseRoute = ({ children }: { children: ReactNode }) => (
  <ErrorBoundary>
    <Suspense fallback={<LoadingState />}>{children}</Suspense>
  </ErrorBoundary>
);
