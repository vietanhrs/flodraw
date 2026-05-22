import { Component, type ReactNode } from "react";

import { EmptyState } from "./States";

interface ErrorBoundaryProps {
  children: ReactNode;
  fallback?: (error: Error | null, retry: () => void) => ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends Component<
  ErrorBoundaryProps,
  ErrorBoundaryState
> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): Partial<ErrorBoundaryState> {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error): void {
    console.error("[ErrorBoundary] caught render error", error);
  }

  retry = () => {
    this.setState({ hasError: false, error: null });
  };

  render() {
    if (this.state.hasError) {
      if (this.props.fallback) {
        return this.props.fallback(this.state.error, this.retry);
      }

      return (
        <EmptyState
          title="Something went wrong"
          body="Refresh the page or try the action again."
          actionLabel="Try again"
          onAction={this.retry}
        />
      );
    }

    return this.props.children;
  }
}
