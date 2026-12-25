import { defineConfig } from '@playwright/test'

const url = 'http://127.0.0.1:9246'

// Runs the real screen against the mock in tests/mock. Pictures go to tests/screenshots.
export default defineConfig({
  testDir: 'tests/e2e',
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: { baseURL: url, viewport: { width: 1280, height: 800 } },
  webServer: {
    command: 'npm run mock',
    url,
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
})
