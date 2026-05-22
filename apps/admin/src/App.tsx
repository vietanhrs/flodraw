import { AppProviders, ErrorBoundary } from "@flodraw/ui";

import { AdminDashboard } from "@src/pages/AdminDashboard";
import "@src/styles/admin.css";

function App() {
  return (
    <ErrorBoundary
      fallback={(error, retry) => (
        <main className="admin-root-error">
          <h1>Something went wrong</h1>
          <p>{error?.message ?? "Refresh the page or try again."}</p>
          <button type="button" onClick={retry}>
            Try again
          </button>
        </main>
      )}
    >
      <AppProviders>
        <AdminDashboard />
      </AppProviders>
    </ErrorBoundary>
  );
}

export default App;
