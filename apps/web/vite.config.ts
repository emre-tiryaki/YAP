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
                target: `http://127.0.0.1:${backendPort()}`,
                changeOrigin: true,
              },
            }
          : undefined,
    },
  };
});
