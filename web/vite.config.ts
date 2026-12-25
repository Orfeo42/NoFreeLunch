import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

const DEV_PORT = 5173;
const TEST_TIMEOUT_MS = 20_000;

export default defineConfig({
  plugins: [react()],
  server: {
    port: DEV_PORT,
    proxy: {
      "/api": {
        target: process.env.API_URL ?? "http://localhost:8100",
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: "dist",
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: "mantine", test: /node_modules\/@mantine\/(?!charts\/)/ },
            { name: "react", test: /node_modules\/(react|react-dom|react-router|scheduler)\// },
          ],
        },
      },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/setupTests.ts"],
    testTimeout: TEST_TIMEOUT_MS,
    env: { TZ: "America/Los_Angeles" },
  },
});
