import { defineConfig, devices, type Project } from '@playwright/test';
import { env } from './src/env.ts';
import { GLOBAL_TIMEOUT_S } from './src/report.ts';

// Run by scripts/browsercheck inside the runner image (web/e2e/Dockerfile),
// in the network namespace of the test core; see docs/browserpruefung.md.
const mobile = { viewport: { width: 360, height: 780 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 };
const desktop = { viewport: { width: 1280, height: 800 } };

// The flows of the shared SDK elements (flows/sdk, on the test pages of the
// test core) are part of every run; --flow picks one flow of either kind.
const flow = env.flow.includes('/') ? env.flow : env.flow ? `${env.module}/${env.flow}` : '';
const testMatch = flow ? `${flow}.spec.ts` : [`${env.module}/*.spec.ts`, 'sdk/*.spec.ts'];

const flows: Project[] = [
  { name: 'mobile-hell', use: { ...mobile, colorScheme: 'light' } },
  { name: 'mobile-dunkel', use: { ...mobile, colorScheme: 'dark' } },
  { name: 'desktop-hell', use: { ...desktop, colorScheme: 'light' } },
  { name: 'desktop-dunkel', use: { ...desktop, colorScheme: 'dark' } },
].map((p) => ({
  ...p,
  testMatch,
  use: { ...devices['Desktop Chrome'], ...p.use, baseURL: env.moduleURL },
}));

const selftest: Project = {
  name: 'selftest',
  testMatch: 'selftest.spec.ts',
  use: { ...devices['Desktop Chrome'], ...mobile, colorScheme: 'light', baseURL: env.selftestURL },
};

export default defineConfig({
  testDir: 'flows',
  outputDir: '/tmp/vos-e2e-results',
  // Every flow brings its own data, so flows and projects run side by side.
  fullyParallel: true,
  workers: 4,
  retries: 0,
  timeout: 120_000,
  // A hanging browser must not block an agent: the whole run ends after
  // 10 min, the reporter then reports exit 2 (scripts/browsercheck also
  // stops the runner container after 15 min).
  globalTimeout: GLOBAL_TIMEOUT_S * 1000,
  expect: { timeout: 10_000 },
  forbidOnly: true,
  reporter: [['list'], ['./src/report.ts']],
  use: {
    browserName: 'chromium',
    locale: 'de-DE',
    timezoneId: 'Europe/Berlin',
    trace: 'retain-on-failure',
    actionTimeout: 10_000,
    navigationTimeout: 20_000,
  },
  projects: env.mode === 'selftest' ? [selftest] : [selftest, ...flows],
});
