import { defineConfig, devices } from '@playwright/test';
import { env } from './src/env.ts';

// Run by scripts/gesamtlauf only: one flow in one view against the real
// vos-core with the real supervisor and the example module. It writes no
// report, trace or picture: they would hold names, numbers and the
// one-time code (docs/browserpruefung.md, "Gesamtlauf").
export default defineConfig({
  testDir: 'flows/gesamtlauf',
  outputDir: '/tmp/vos-e2e-results',
  workers: 1,
  retries: 0,
  timeout: 420_000,
  globalTimeout: 480_000,
  expect: { timeout: 20_000 },
  forbidOnly: true,
  reporter: [['list']],
  use: {
    ...devices['Desktop Chrome'],
    browserName: 'chromium',
    viewport: { width: 1280, height: 900 },
    baseURL: env.coreURL,
    locale: 'de-DE',
    timezoneId: 'Europe/Berlin',
    trace: 'off',
    screenshot: 'off',
    video: 'off',
    actionTimeout: 20_000,
    navigationTimeout: 30_000,
  },
});
