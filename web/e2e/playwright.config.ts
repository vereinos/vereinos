import { defineConfig, devices, type Project } from '@playwright/test';
import { SESSION, VIEWS } from './src/core.ts';
import { baseURL, env } from './src/env.ts';
import { AFTER, LAST_FLOW } from './src/flow.ts';
import { GLOBAL_TIMEOUT_S, VORJAHR, VORJAHR_PROJECT } from './src/report.ts';

// Run by scripts/browsercheck inside the runner image (web/e2e/Dockerfile),
// in the network namespace of the test core, or with --core (mode core) of
// the real vos-core; see docs/browserpruefung.md.
const mobile = { viewport: { width: 360, height: 780 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 };
const desktop = { viewport: { width: 1280, height: 800 } };

// The flows of the shared SDK elements (flows/sdk, on the test pages of the
// test core) are part of every module run; --flow picks one flow of either
// kind. With --core only the core flows run (flows/core), after the set-up.
// The second pass of the treasury (mode vorjahr) runs only its flows
// (flows/finanzen-vorjahr), after its set-up, without the self-test.
const core = env.mode === 'core';
const vorjahr = env.mode === 'vorjahr';
const folder = vorjahr ? VORJAHR : env.module;
const flow = env.flow.includes('/') ? env.flow : env.flow ? `${folder}/${env.flow}` : '';
const testMatch = flow ? `${flow}.spec.ts` : core ? 'core/*.spec.ts' : vorjahr ? `${VORJAHR}/*.spec.ts` : [`${env.module}/*.spec.ts`, 'sdk/*.spec.ts'];
const setupProject = core ? 'core-setup' : vorjahr ? VORJAHR_PROJECT : '';

const views: Record<(typeof VIEWS)[number], Project['use']> = {
  'mobile-hell': { ...mobile, colorScheme: 'light' },
  'mobile-dunkel': { ...mobile, colorScheme: 'dark' },
  'desktop-hell': { ...desktop, colorScheme: 'light' },
  'desktop-dunkel': { ...desktop, colorScheme: 'dark' },
};
// Tests tagged @fokus check only the focus, which does not depend on the
// colour scheme: they run in the light projects only and do not exist in
// the dark ones (no test that passes without checking anything).
const LIGHT_ONLY = /@fokus/;
const flows: Project[] = VIEWS.map((name) => ({
  name,
  testMatch,
  testIgnore: `${LAST_FLOW}.spec.ts`,
  ...(name.endsWith('-dunkel') ? { grepInvert: LIGHT_ONLY } : {}),
  use: { ...devices['Desktop Chrome'], ...views[name], baseURL: baseURL(), ...(core ? { storageState: SESSION } : {}) },
  ...(setupProject ? { dependencies: [setupProject] } : {}),
}));

// The flow that turns the details of the members off, once every other core
// flow is done; the views take turns in it (withLock).
const last: Project[] = VIEWS.map((name) => ({
  name: `${name}${AFTER}`,
  testMatch: `${LAST_FLOW}.spec.ts`,
  use: { ...devices['Desktop Chrome'], ...views[name], baseURL: baseURL(), storageState: SESSION },
  dependencies: [...VIEWS],
}));

// The first start of the real core and its test data (flows/core/setup.ts).
const coreSetup: Project = {
  name: 'core-setup',
  testMatch: 'core/setup.ts',
  use: { ...devices['Desktop Chrome'], ...desktop, colorScheme: 'light', baseURL: env.coreURL },
};

// The closed and the past open year of the treasury, built through its
// surface in a fresh database (flows/finanzen-vorjahr/setup.ts).
const vorjahrSetup: Project = {
  name: VORJAHR_PROJECT,
  testMatch: `${VORJAHR}/setup.ts`,
  use: { ...devices['Desktop Chrome'], ...desktop, colorScheme: 'light', baseURL: env.moduleURL },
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
  projects: env.mode === 'selftest' ? [selftest] : core ? [coreSetup, ...flows, ...(!flow || flow === LAST_FLOW ? last : [])] : vorjahr ? [vorjahrSetup, ...flows] : [selftest, ...flows],
});
