import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests",
  outputDir: "../test-results",
  workers: 1,
  retries: 0,
  timeout: 45_000,
  use: {
    browserName: "chromium",
    viewport: { width: 1440, height: 1050 },
    screenshot: "only-on-failure",
  },
});
