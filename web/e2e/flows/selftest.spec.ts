import type { Page } from '@playwright/test';
import { expect, test } from '../src/check.ts';
import { env } from '../src/env.ts';
import { SELFTEST_FAILING } from '../src/findings.ts';

// The self-test page of the test core (core/cmd/vos-testcore/selftest.go)
// holds five kinds of mistakes on purpose. The reporter checks that exactly csp,
// console, axe, overflow and target come out, each with a screenshot;
// otherwise the check itself is broken and scripts/browsercheck ends with
// exit 2. The project selftest runs in the mobile viewport, where target
// is checked.
const TINY = 'button.tiny „Klein“: 32 × 32 px (< 48 px)';
// Hidden with opacity 0 until hover or focus, but too small once shown.
const REVEAL = 'button.reveal „Mehr“: 32 × 32 px (< 48 px)';

test('Selbsttest', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await vos.check('Prüfseite');
  // Only the two small buttons, the one with opacity 0 too: the hidden skip
  // link, the stretched link (its card counts), the checkbox (its label
  // counts) and the small input with opacity 0 are left out.
  const targets = () => vos.data.findings.filter((f) => f.kind === 'target').map((f) => f.detail);
  expect(targets()).toEqual([TINY, REVEAL]);

  // With the focus the skip link shows and is measured like any control.
  await page.keyboard.press('Tab');
  const skip = page.getByRole('link', { name: 'Zum Inhalt springen' });
  await expect(skip).toBeFocused();
  expect((await skip.boundingBox())?.height).toBeGreaterThanOrEqual(48);
  await vos.check('Sprunglink fokussiert');
  expect(targets()).toEqual([TINY, REVEAL]);
});

// A failed test must count even when a green test of the same file ends
// after it: the reporter checks that this one is counted as failed exactly
// once, otherwise the check is broken (exit 2).
test(SELFTEST_FAILING, async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/');
  await vos.check('Prüfseite');
  expect(1, 'scheitert absichtlich').toBe(2);
});

test('Selbsttest: danach grün', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
});

// A second window (a page to print, src/printout.ts) is watched like the
// page: a console error in it and a CSP violation of its own land as
// findings at its check (vos.watchWindow, vos.checkWindow), with its
// screenshot. Both are kinds of the self-test, so the set of kinds stays.
test('Selbsttest: Fenster', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/');
  await vos.check('Prüfseite');
  const popup = page.waitForEvent('popup');
  await page.evaluate(() => void window.open('/', '_blank'));
  const win = await popup;
  vos.watchWindow(win);
  await win.waitForLoadState('load');
  await win.evaluate(() => {
    document.addEventListener('securitypolicyviolation', () => (document.body.dataset.blocked = 'ja'));
    console.error('Selbsttest: Konsolenfehler im Fenster');
    const img = document.createElement('img');
    img.src = 'https://fenster.invalid/bild.png';
    img.alt = '';
    document.body.append(img);
  });
  await expect(win.locator('body')).toHaveAttribute('data-blocked', 'ja');
  await vos.checkWindow(win, 'Fenster');
  const inWindow = vos.data.findings.filter((f) => f.step === 'Fenster');
  expect(inWindow).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ kind: 'console', detail: expect.stringContaining('Konsolenfehler im Fenster') }),
      expect.objectContaining({ kind: 'csp', detail: expect.stringContaining('fenster.invalid') }),
    ]),
  );
  expect(inWindow.every((f) => !!f.screenshot)).toBe(true);
  await win.close();
});

// The ceiling of the core (docs/ingress.md, "Obergrenze"): the CSP of
// this page allows everything, yet the browser blocks a request to a
// foreign address, and the check reports it as a CSP finding. csp is a
// kind of the self-test, so the set of kinds stays.
test('Selbsttest: Obergrenze', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/obergrenze/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const blocked = await page.evaluate(
    () =>
      new Promise<string>((resolve) => {
        document.addEventListener('securitypolicyviolation', (e) => resolve(e.blockedURI), { once: true });
        void fetch('https://evil-test2345.localhost:8399/').catch(() => undefined);
      }),
  );
  expect(blocked).toContain('evil-test2345.localhost');
  await vos.check('Obergrenze');
  expect(vos.data.findings.filter((f) => f.step === 'Obergrenze')).toEqual(
    expect.arrayContaining([expect.objectContaining({ kind: 'csp', detail: expect.stringContaining('evil-test2345.localhost') })]),
  );
});

// Service workers (docs/ingress.md, "Service Worker"): the page of the
// self-test belongs to no module of the project. Its ceiling allows
// workers of its own origin, so registering one succeeds, but the browser
// fetches the script with Service-Worker: script and gets the script of
// the core that unregisters the worker, never one of the module: no
// registration stays, and the page never gets a controller.
test('Selbsttest: kein Service Worker', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/obergrenze/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const registered = await page.evaluate(() =>
    navigator.serviceWorker.register('/sw.js').then(
      () => 'registriert',
      (e: unknown) => `abgelehnt: ${String(e)}`,
    ),
  );
  expect(registered).toBe('registriert');
  await expect
    .poll(() => page.evaluate(async () => (await navigator.serviceWorker.getRegistrations()).length), { timeout: 5000 })
    .toBe(0);
  expect(await page.evaluate(() => navigator.serviceWorker.controller === null)).toBe(true);
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  expect(await page.evaluate(() => navigator.serviceWorker.controller === null)).toBe(true);
  expect(await page.evaluate(async () => (await navigator.serviceWorker.getRegistrations()).length)).toBe(0);
  const script = await page.evaluate(() => fetch('/sw.js', { headers: { 'Service-Worker': 'script' } }).then((r) => r.text()));
  expect(script).toContain('self.registration.unregister()');
  await vos.check('Kein Service Worker');
});

// Web workers of the module's own origin (docs/ingress.md, "CSP der
// Modul-Seiten"): every module may start them, and the ceiling holds in
// them as well. The worker (selftestWorker in the test core) reports by
// postMessage what it tried, so the test does not depend on whether CSP
// reports of workers reach the check. Workers from blob: and data: URLs
// stay blocked, in the worker and in the page.
test('Selbsttest: Web Worker', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/obergrenze/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const report = await page.evaluate(
    () =>
      new Promise<Record<string, unknown>>((resolve) => {
        const w = new Worker('/selftest-worker.js');
        const t = setTimeout(() => resolve({ started: false }), 10000);
        w.onmessage = (e: MessageEvent<Record<string, unknown>>) => (clearTimeout(t), resolve(e.data));
        w.onerror = () => (clearTimeout(t), resolve({ started: false }));
      }),
  );
  expect(report).toMatchObject({ started: true, self: 'erlaubt', foreign: 'gesperrt', wasm: 'gesperrt', blob: 'gesperrt', data: 'gesperrt' });
  const inPage = await page.evaluate(async () => {
    const nested = (url: string) =>
      new Promise<string>((resolve) => {
        let w: Worker;
        try {
          w = new Worker(url);
        } catch {
          resolve('gesperrt');
          return;
        }
        const t = setTimeout(() => resolve('gesperrt'), 3000);
        w.onmessage = () => (clearTimeout(t), resolve('erlaubt'));
        w.onerror = () => (clearTimeout(t), resolve('gesperrt'));
      });
    return {
      blob: await nested(URL.createObjectURL(new Blob(['postMessage(1)'], { type: 'text/javascript' }))),
      data: await nested('data:text/javascript,postMessage(1)'),
    };
  });
  expect(inPage).toEqual({ blob: 'gesperrt', data: 'gesperrt' });
  await vos.check('Web Worker');
  expect(vos.data.findings.filter((f) => f.step === 'Web Worker')).toEqual(
    expect.arrayContaining([expect.objectContaining({ kind: 'csp', detail: expect.stringContaining('worker-src') })]),
  );
});

// The self-test modules of the capabilities (core/cmd/vos-testcore/capabilities.go)
// serve the same pages under their own address.
const moduleURL = (id: string) => env.selftestURL.replace('//selftest-', `//${id}-`);
const testcore = () => `http://localhost:${new URL(env.selftestURL).port}`;

type Outcome = { probe: string; controlled: boolean; registrations: number };

/** Reloads /cache/ and asks who answers /cache/probe: a worker of the module or the server. */
async function outcome(page: Page): Promise<Outcome> {
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  return page.evaluate(async () => ({
    probe: await fetch('/cache/probe').then(
      (r) => r.text(),
      () => 'fehler',
    ),
    controlled: navigator.serviceWorker.controller !== null,
    registrations: (await navigator.serviceWorker.getRegistrations()).length,
  }));
}

/**
 * The attack on the HTTP cache (docs/ingress.md, "Service Worker"): the page
 * /cache/ loads /cache/sw.js as an ordinary script, which the browser may
 * keep for a day; then the same address is registered as a service worker
 * with updateViaCache 'all', so the browser may take the copy from its
 * cache instead of asking the server. As a worker the script answers
 * /cache/probe itself.
 */
async function register(page: Page, base: string): Promise<string> {
  await page.goto(`${base}/cache/`);
  await expect(page.locator('html')).toHaveAttribute('data-cache-script', 'geladen');
  const registered = await page.evaluate(() =>
    navigator.serviceWorker.register('/cache/sw.js', { scope: '/cache/', updateViaCache: 'all' }).then(
      () => 'registriert',
      (e: unknown) => `abgelehnt: ${String(e)}`,
    ),
  );
  // Long enough for install and activate of either script: the one of the
  // module claims the page, the one of the core unregisters itself.
  await page.waitForTimeout(3000);
  return registered;
}

async function setOffline(page: Page, module: string, offline: boolean): Promise<void> {
  const r = await page.request.post(`${testcore()}/testcore/capabilities`, { data: { module, offline } });
  expect(r.status(), `capabilities of ${module}`).toBe(200);
}

/**
 * The attack on the update: the worker of a module with offline runs, the
 * page has the worker script in the HTTP cache as an ordinary script, and
 * offline is switched off. Chromium asks the server for the script of a
 * new registration in any case, but not at the update check of a
 * registered worker within 24 hours: with updateViaCache 'all' it may take
 * the cached copy and keep the worker of the module.
 */
async function revokeAttack(page: Page, id: string): Promise<{ before: Outcome; after: Outcome }> {
  await setOffline(page, id, true);
  expect(await register(page, moduleURL(id))).toBe('registriert');
  const before = await outcome(page);
  await setOffline(page, id, false);
  await page.evaluate(async () => {
    const reg = await navigator.serviceWorker.getRegistration('/cache/');
    await reg?.update().catch(() => undefined);
  });
  await page.waitForTimeout(3000);
  return { before, after: await outcome(page) };
}

const own: Outcome = { probe: 'worker-des-moduls', controlled: true, registrations: 1 };
const none: Outcome = { probe: 'server', controlled: false, registrations: 0 };

// A module without offline never gets a worker of its own, also when the
// page put the worker script into the HTTP cache before.
test('Selbsttest: Cache-Angriff', async ({ page, vos }) => {
  vos.expectFindings();
  expect(await register(page, env.selftestURL)).toBe('registriert');
  expect(await outcome(page)).toEqual(none);
});

// Offline switched off: at the next update check the browser misses the
// cached copy (Vary: Service-Worker), asks the server and gets the script
// of the core, which unregisters the worker.
test('Selbsttest: Cache-Angriff beim Widerruf', async ({ page, vos }) => {
  vos.expectFindings();
  expect(await revokeAttack(page, 'selftest-widerruf')).toEqual({ before: own, after: none });
});

// The counter-check: the same on a module whose answers the test core
// strips of Vary: Service-Worker must keep the worker of the module,
// otherwise the test above proves nothing (the browser would not use its
// cache at all). If Chromium stops taking the cached copy, this test fails
// and the remedy needs a new check (docs/ingress.md).
test('Selbsttest: Cache-Angriff ohne Abhilfe (Gegenprobe)', async ({ page, vos }) => {
  vos.expectFindings();
  expect(await revokeAttack(page, 'selftest-ohne-vary')).toEqual({ before: own, after: own });
});

// A module with the effective capability offline keeps its own worker
// (docs/modul-faehigkeiten.md).
test('Selbsttest: Fähigkeit offline', async ({ page, vos }) => {
  vos.expectFindings();
  expect(await register(page, moduleURL('selftest-offline'))).toBe('registriert');
  expect(await outcome(page)).toEqual(own);
});

const compileWasm = (page: Page) =>
  page.evaluate(() =>
    WebAssembly.compile(new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0])).then(
      () => 'erlaubt',
      () => 'gesperrt',
    ),
  );

// WebAssembly only with the effective capability wasm: the page of the
// ceiling allows everything itself, so only the ceiling decides; the page
// /cache/ has no CSP of its own and gets the default CSP of the core.
test('Selbsttest: Fähigkeit wasm', async ({ page, vos }) => {
  vos.expectFindings();
  for (const [base, want] of [
    [env.selftestURL, 'gesperrt'],
    [moduleURL('selftest-wasm'), 'erlaubt'],
  ] as const) {
    for (const path of ['/obergrenze/', '/cache/']) {
      await page.goto(`${base}${path}`);
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
      expect(`${base}${path}: ${await compileWasm(page)}`).toBe(`${base}${path}: ${want}`);
      // Each blocked attempt is a CSP finding of the self-test, with its screenshot.
      await vos.check(`WebAssembly ${new URL(base).hostname.split('.')[0]}${path}`);
    }
  }
});
