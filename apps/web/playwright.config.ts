import { defineConfig, devices } from "@playwright/test";
import { API_URL, WEB_URL } from "./e2e/support/env";

// End-to-end tests against a running stack (docker compose up --build).
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // One worker runs submissions one at a time, so a test can wait behind others'
  // time-limit runs (a Go one alone takes over 30 s).
  timeout: 240_000,
  // Fail with a report before the CI job's own timeout cancels it, which would skip the
  // report and log upload steps.
  globalTimeout: process.env.CI ? 20 * 60_000 : 0,
  reporter: process.env.CI
    ? [["github"], ["list"], ["html", { open: "never" }]]
    : [["list"], ["html", { open: "never" }]],
  use: {
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [
    {
      name: "api",
      testMatch: "api/**/*.spec.ts",
      use: { baseURL: API_URL },
    },
    {
      name: "chromium",
      testMatch: "browser/**/*.spec.ts",
      use: { ...devices["Desktop Chrome"], baseURL: WEB_URL },
    },
    {
      name: "firefox",
      testMatch: "browser/**/*.spec.ts",
      grep: /@core/,
      use: { ...devices["Desktop Firefox"], baseURL: WEB_URL },
    },
    {
      name: "webkit",
      testMatch: "browser/**/*.spec.ts",
      grep: /@core/,
      use: { ...devices["Desktop Safari"], baseURL: WEB_URL },
    },
  ],
});
