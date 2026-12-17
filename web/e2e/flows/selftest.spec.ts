import { expect, test } from '../src/check.ts';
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
// self-test belongs to no module of the project, so its ceiling has
// worker-src 'none'. Registering a worker fails as a CSP finding, and a
// request for a worker script gets the script of the core that
// unregisters a worker, never one of the module.
test('Selbsttest: kein Service Worker', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/obergrenze/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const registered = await page.evaluate(() =>
    navigator.serviceWorker.register('/sw.js').then(
      () => 'registriert',
      () => 'abgelehnt',
    ),
  );
  expect(registered).toBe('abgelehnt');
  const script = await page.evaluate(() => fetch('/sw.js', { headers: { 'Service-Worker': 'script' } }).then((r) => r.text()));
  expect(script).toContain('self.registration.unregister()');
  await vos.check('Kein Service Worker');
  expect(vos.data.findings.filter((f) => f.step === 'Kein Service Worker')).toEqual(
    expect.arrayContaining([expect.objectContaining({ kind: 'csp', detail: expect.stringContaining('worker-src') })]),
  );
});
