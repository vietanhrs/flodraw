import react from "@vitejs/plugin-react";
import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";

const manualChunks = (id: string) => {
  const normalized = id.replaceAll("\\\\", "/");
  if (!normalized.includes("node_modules")) return undefined;

  if (
    /node_modules\/(?:react|react-dom|scheduler|react-router|react-router-dom)\//.test(
      normalized
    )
  ) {
    return "vendor-react";
  }

  if (
    normalized.includes("node_modules/@flodesk/grain") ||
    normalized.includes("node_modules/@emotion/") ||
    normalized.includes("node_modules/@floating-ui/") ||
    normalized.includes("node_modules/@headlessui/")
  ) {
    return "vendor-grain";
  }

  if (normalized.includes("node_modules/yjs/")) return "vendor-yjs";

  return "vendor";
};

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@src": fileURLToPath(new URL("./src", import.meta.url)),
      "@test": fileURLToPath(new URL("./test", import.meta.url)),
      "@flodraw/ui": fileURLToPath(
        new URL("../../packages/ui/src/index.ts", import.meta.url)
      ),
      "@flodraw/contracts": fileURLToPath(
        new URL("../../packages/contracts/src/index.ts", import.meta.url)
      ),
      react: fileURLToPath(new URL("./node_modules/react", import.meta.url)),
      "react-dom": fileURLToPath(
        new URL("./node_modules/react-dom", import.meta.url)
      ),
      "react/jsx-runtime": fileURLToPath(
        new URL("./node_modules/react/jsx-runtime.js", import.meta.url)
      ),
      "react/jsx-dev-runtime": fileURLToPath(
        new URL("./node_modules/react/jsx-dev-runtime.js", import.meta.url)
      ),
    },
    dedupe: ["react", "react-dom"],
    mainFields: ["browser", "module", "jsnext:main", "main"],
  },
  optimizeDeps: {
    include: ["@flodesk/grain"],
  },
  server: {
    proxy: {
      "/v1": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
        ws: true,
      },
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks,
      },
    },
  },
});
