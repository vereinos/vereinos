import type { Browser, BrowserContext, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { menuEntry, names, t } from './steps.ts';

// The test person of a browser context (vos-testcore PersonCookie): "tom"
// and "gina" are made-up guests with the guest rights of the manifest,
// without the cookie Anna signs in. The bar asks the core from the module
// host, a request of another site, so the cookie needs SameSite=None and
// with it Secure, as the language cookie of chat/sprache.
const PERSON_COOKIE = 'vos_testcore_person';
const TOM = 'Tom Gartenfreund';
const ANNA = 'Anna Imkerin';

/** The host of the test core: the module host without its first label (imkerei-test2345.localhost → localhost). */
function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

async function signInAs(context: BrowserContext, info: TestInfo, person: 'tom' | 'gina'): Promise<void> {
  await context.addCookies([{ name: PERSON_COOKIE, value: person, domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

/**
 * Anna, in a context of her own (unwatched: her steps are the ones of
 * grundablauf, planung and freigaben): an apiary with a hive planned for
 * today, shared with her guest Tom as "Bearbeiten".
 */
async function annaShares(browser: Browser, info: TestInfo, apiary: string, hive: string): Promise<void> {
  const anna = await browser.newContext({ baseURL: info.project.use.baseURL, locale: 'de-DE', timezoneId: 'Europe/Berlin' });
  try {
    const page = await anna.newPage();
    await page.goto('/login');
    await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
    await page.goto('/apiaries/create');
    await page.getByLabel(t('apiary.field.name'), { exact: true }).fill(apiary);
    await page.getByRole('button', { name: t('action.create'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: apiary })).toBeVisible();
    const apiaryUrl = page.url();

    await page.getByRole('link', { name: t('hive.create'), exact: true }).click();
    await page.getByLabel(t('hive.field.name'), { exact: true }).fill(hive);
    await page.getByRole('button', { name: t('action.create'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: hive })).toBeVisible();
    const planned = page.getByRole('region', { name: t('planning.title') });
    await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
    const plan = page.getByRole('dialog', { name: t('planning.planTitle', { name: hive }) });
    await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
    await expect(plan).toBeHidden();
    await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();

    await page.goto(apiaryUrl);
    const section = page.getByRole('region', { name: t('sharing.title') });
    await section.getByRole('button', { name: t('sharing.add'), exact: true }).click();
    const dialog = page.getByRole('dialog', { name: t('sharing.addTitle') });
    await dialog.getByRole('radio', { name: TOM }).check();
    await dialog.getByRole('radio', { name: t('sharing.role.EDITOR'), exact: true }).check();
    await dialog.getByRole('button', { name: t('sharing.addConfirm'), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(section.getByLabel(t('sharing.roleOf', { name: TOM }), { exact: true })).toHaveValue('EDITOR');
  } finally {
    await anna.close();
  }
}

// Browser check of gastkonten-5b: Anna shares an apiary with a hive due
// today with her guest Tom as "Bearbeiten" (own context) → Tom signs in
// here (the watched context, 360 px or desktop): the start "Heute" with
// the card of the apiary, "von Anna Imkerin", "Runde am Stand",
// "Sammeldurchsicht" and "Durchsicht starten"; the menu holds "Heute" and
// "Stände" → "Runde am Stand" → network off → quick check of the hive
// ("Ohne Netz gespeichert") → menu "Heute": the device's apiaries without
// Anna's name and "1 Eintrag ist noch nicht gesendet …" with the way to
// the queue → network on: the hint goes (the entry went out) → Gina signs
// in on the same browser after Tom's session is gone: "Noch nichts
// freigegeben", nothing of Tom's apiary. Gina comes in this context, not a
// new one, so that her page runs through the same checks (axe, CSP,
// console) and the device is the shared phone of the spec.
test('Gast am Handy', async ({ page, context, vos, browser }, info) => {
  const n = names(info, 'Gast');
  await annaShares(browser, info, n.apiary, n.hive);

  await signInAs(context, info, 'tom');
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('today.title') })).toBeVisible();
  await expect(menuEntry(page, 'nav.today')).toHaveAttribute('aria-current', 'page');
  await expect(menuEntry(page, 'nav.apiaries')).toBeVisible();
  await expect(menuEntry(page, 'nav.overview')).toHaveCount(0);
  const card = page.getByRole('region', { name: n.apiary });
  await expect(card.getByText(t('today.owner', { name: ANNA }), { exact: true })).toBeVisible();
  const round = card.getByRole('link', { name: t('today.roundNamed', { name: n.apiary }), exact: true });
  await expect(round).toBeVisible();
  expect((await round.boundingBox())!.height).toBeGreaterThanOrEqual(48);
  await expect(card.getByRole('link', { name: t('today.batchNamed', { name: n.apiary }), exact: true })).toBeVisible();
  await expect(card.getByRole('link', { name: t('today.inspectNamed', { name: n.hive }), exact: true })).toBeVisible();
  await card.scrollIntoViewIfNeeded();
  await vos.check('Tom: Heute');

  // The round, then the quick check without network.
  await round.click();
  await expect(page.getByRole('heading', { level: 1, name: t('round.title', { name: n.apiary }) })).toBeVisible();
  await vos.offline(true);
  await page.getByRole('button', { name: t('quickCheck.open'), exact: true }).click();
  const quick = page.getByRole('dialog', { name: t('quickCheck.title', { name: n.hive }) });
  await quick.getByRole('button', { name: t('observation.additional.calm'), exact: true }).click();
  await quick.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(quick).toBeHidden();
  await expect(page.getByText(t('round.quickCheckOffline', { name: n.hive }))).toBeVisible();
  await vos.check('Tom: Schnellkontrolle ohne Netz');

  // Back at "Heute" without network: the apiary from the device, the waiting entry.
  await menuEntry(page, 'nav.today').click();
  await expect(page.getByRole('heading', { level: 1, name: t('today.title') })).toBeVisible();
  const unsent = page.getByText(t('today.unsent_one', { count: 1 }), { exact: true });
  await expect(unsent).toBeVisible();
  await expect(page.getByRole('link', { name: t('today.queue'), exact: true })).toHaveAttribute('href', '/queue');
  await expect(page.getByRole('region', { name: n.apiary })).toBeVisible();
  await expect(page.getByText(t('today.owner', { name: ANNA }))).toHaveCount(0);
  await vos.check('Tom ohne Netz: ein Eintrag wartet');

  // Network back: the entry goes out and the hint with it.
  await vos.offline(false);
  await expect(unsent).toBeHidden({ timeout: 30_000 });
  await expect(page.getByRole('region', { name: n.apiary }).getByText(t('today.owner', { name: ANNA }), { exact: true })).toBeVisible();
  await vos.check('Tom wieder mit Netz: alles gesendet');

  // Tom's session gone, Gina signs in on the same browser: nothing is shared with her.
  await context.clearCookies();
  await signInAs(context, info, 'gina');
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('today.title') })).toBeVisible();
  await expect(page.getByText(t('today.empty'), { exact: true })).toBeVisible();
  await expect(page.getByText(n.apiary)).toHaveCount(0);
  await vos.check('Gina: noch nichts freigegeben');
});
