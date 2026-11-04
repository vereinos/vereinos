import { defineConfig, devices, type Project } from '@playwright/test';
import { SESSION, VIEWS } from './src/core.ts';
import { baseURL, env } from './src/env.ts';
import { GLOBAL_TIMEOUT_S } from './src/report.ts';

// Run by scripts/browsercheck inside the runner image (web/e2e/Dockerfile),
// in the network namespace of the test core, or with --core (mode core) of
// the real vos-core; see docs/browserpruefung.md.
const mobile = { viewport: { width: 360, height: 780 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 };
const desktop = { viewport: { width: 1280, height: 800 } };

// The flows of the shared SDK elements (flows/sdk, on the test pages of the
// test core) are part of every module run; --flow picks one flow of either
// kind. With --core only the core flows run (flows/core), after the set-up.
const core = env.mode === 'core';
const flow = env.flow.includes('/') ? env.flow : env.flow ? `${env.module}/${env.flow}` : '';
const testMatch = flow ? `${flow}.spec.ts` : core ? 'core/*.spec.ts' : [`${env.module}/*.spec.ts`, 'sdk/*.spec.ts'];

const views: Record<(typeof VIEWS)[number], Project['use']> = {
  'mobile-hell': { ...mobile, colorScheme: 'light' },
  'mobile-dunkel': { ...mobile, colorScheme: 'dark' },
  'desktop-hell': { ...desktop, colorScheme: 'light' },
  'desktop-dunkel': { ...desktop, colorScheme: 'dark' },
};
const flows: Project[] = VIEWS.map((name) => ({
  name,
  testMatch,
  use: { ...devices['Desktop Chrome'], ...views[name], baseURL: baseURL(), ...(core ? { storageState: SESSION } : {}) },
  ...(core ? { dependencies: ['core-setup'] } : {}),
}));

// The first start of the real core and its test data (flows/core/setup.ts).
const coreSetup: Project = {
  name: 'core-setup',
  testMatch: 'core/setup.ts',
  use: { ...devices['Desktop Chrome'], ...desktop, colorScheme: 'light', baseURL: env.coreURL },
};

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
  projects: env.mode === 'selftest' ? [selftest] : core ? [coreSetup, ...flows] : [selftest, ...flows],
});
