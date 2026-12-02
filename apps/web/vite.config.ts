import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { backendPort } from "./src/util/env.ts";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig(({ command }) => {
  return {
    plugins: [react(), tailwindcss()],
    server: {
      proxy:
        command === "serve"
          ? {
              "/api": {
                target: `http://localhost:${backendPort()}`,
                changeOrigin: true,
              },
            }
          : undefined,
    },
  };
});
