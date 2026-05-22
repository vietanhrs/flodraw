import { createContext } from "react";

export interface Toast {
  id: string;
  message: string;
  tone?: "neutral" | "error";
}

export interface ToastContextValue {
  notify: (message: string, tone?: Toast["tone"]) => void;
  dismiss: (id: string) => void;
}

export const ToastContext = createContext<ToastContextValue | null>(null);
