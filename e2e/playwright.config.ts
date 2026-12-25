import { defineConfig } from '@playwright/test'

/**
 * Drives the real app, built with -tags server, with real models.
 * See docs/BUILDING.md, "Tests with the whole app".
 */
export default defineConfig({
  testDir: '.',
  outputDir: '../build/out/e2e',
  globalSetup: './setup.ts',
  workers: 1, // one model at a time is all that a small computer can take
  retries: 0,
  timeout: 5 * 60_000,
  expect: { timeout: 15_000 },
  use: {
    viewport: { width: 1280, height: 800 },
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
})
