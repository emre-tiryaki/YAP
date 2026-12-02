import { loadEnv } from "vite";
import path from "node:path";
import { existsSync } from "node:fs";

// Only the dev server needs this; `vite build` must work without a .env.
export function backendPort(): string {
  const envPath = path.resolve(process.cwd(), "../../.env");

  if (!existsSync(envPath)) {
    throw new Error(`Environment file not found: ${envPath}`);
  }

  const env = loadEnv("development", path.dirname(envPath), "");

  if (!env.BACKEND_PORT) {
    throw new Error("BACKEND_PORT is required in .env");
  }

  return env.BACKEND_PORT;
}
