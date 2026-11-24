import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// Separate from vite.config.ts: that one requires the repo's .env, tests must not.
export default defineConfig({
    plugins: [react()],
    test: {
        environment: "jsdom",
        setupFiles: ["./tests/support/setup.ts"],
        include: ["tests/**/*.test.{ts,tsx}"],
        css: false,
        restoreMocks: true,
    },
});
