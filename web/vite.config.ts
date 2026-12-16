import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  server: {
    // The list of sites and the quality results live beside the web folder.
    fs: { allow: [".."] },
    proxy: { "/v1": process.env.API ?? "http://localhost:8080" },
  },
  test: { environment: "jsdom", setupFiles: "src/test/setup.ts", include: ["src/**/*.test.{ts,tsx}"] },
});
