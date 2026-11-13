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
