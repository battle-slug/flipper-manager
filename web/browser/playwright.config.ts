import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { defineConfig } from '@playwright/test'

export default defineConfig({
  globalSetup: './build.ts',
  outputDir: join(tmpdir(), 'flipper-manager-browser-tests'),
  fullyParallel: true,
  workers: 4,
  // Only tests that fail take this long. The manager looks for an SD card every 5 seconds.
  expect: { timeout: 15_000 },
  projects: [
    { name: 'chromium', use: { browserName: 'chromium' } },
    { name: 'webkit', use: { browserName: 'webkit' } },
  ],
})
