import { AppProviders, ErrorBoundary } from "@flodraw/ui";
import { RouterProvider } from "react-router-dom";

import { router } from "./routes";
import "./styles/app.css";

function App() {
  return (
    <ErrorBoundary>
      <AppProviders>
        <RouterProvider router={router} />
      </AppProviders>
    </ErrorBoundary>
  );
}

export default App;
