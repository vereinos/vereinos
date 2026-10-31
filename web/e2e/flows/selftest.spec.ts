import { expect, test } from '../src/check.ts';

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
