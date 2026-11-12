import { expect, test } from '../src/check.ts';
import { SELFTEST_FAILING } from '../src/findings.ts';

// The self-test page of the test core (core/cmd/vos-testcore/selftest.go)
// holds four mistakes on purpose. The reporter checks that exactly csp,
// console, axe and overflow come out, each with a screenshot; otherwise the
// check itself is broken and scripts/browsercheck ends with exit 2.
test('Selbsttest', async ({ page, vos }) => {
  vos.expectFindings();
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await vos.check('Prüfseite');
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
