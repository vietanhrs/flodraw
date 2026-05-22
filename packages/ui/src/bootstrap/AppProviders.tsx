import { GrainProvider } from "@flodesk/grain";
import type { ReactNode } from "react";

import "../styles/global.css";
import { ToastProvider } from "../feedback/ToastProvider";

interface AppProvidersProps {
  children: ReactNode;
}

export const AppProviders = ({ children }: AppProvidersProps) => (
  <GrainProvider breakpoints={{ mobile: 768, tablet: 1280 }}>
    <ToastProvider>{children}</ToastProvider>
  </GrainProvider>
);
