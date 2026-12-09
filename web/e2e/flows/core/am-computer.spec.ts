import { expect, test } from '../../src/check.ts';
import { pace, ROLE } from '../../src/core.ts';
import { onPhone } from '../../src/desktop.ts';
import { startsWith, texts } from '../../src/i18n.ts';

// Critical administration only on a computer (docs/nur-am-computer.md), on
// the roles page: on a phone the notice instead of the buttons, the
// question before the exception, then the buttons; on a computer no
// notice. The exception goes to the real core and stays in this tab.
const t = texts('app');

test('Nur am Computer', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();
  const notice = page.getByRole('region', { name: t('desktopOnly.title') });
  const create = page.getByRole('link', { name: t('roles.functions.create') });

  if (!onPhone()) {
    await expect(create).toBeVisible();
    await expect(notice).toHaveCount(0);
    await vos.check('Am Computer ohne Hinweis');
    return;
  }

  await expect(notice).toBeVisible();
  await expect(notice.getByText(t('desktopOnly.text'))).toBeVisible();
  await expect(notice.getByRole('link', { name: startsWith(t('desktopOnly.help')) })).toHaveAttribute('href', '/hilfe/am-computer');
  await expect(create).toHaveCount(0);
  // The roles stay readable, without buttons.
  await expect(page.getByRole('region', { name: ROLE.name, exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('roles.functions.editLabel', { role: ROLE.name }) })).toHaveCount(0);
  await vos.check('Hinweis auf dem Handy');

  await notice.getByRole('button', { name: t('desktopOnly.open') }).click();
  const ask = page.getByRole('alertdialog', { name: t('desktopOnly.confirm.title') });
  await expect(ask.getByText(t('desktopOnly.confirm.text'))).toBeVisible();
  await expect(ask.getByRole('button', { name: t('departments.dialog.cancel') })).toBeFocused();
  await vos.check('Rückfrage');

  const answers: number[] = [];
  page.on('response', (r) => {
    if (new URL(r.url()).pathname === '/api/v1/auth/desktop-view') answers.push(r.status());
  });
  await pace(1);
  await ask.getByRole('button', { name: t('desktopOnly.confirm.submit') }).click();
  await expect(page.getByRole('alertdialog')).toHaveCount(0);
  await expect.poll(() => answers).toEqual([204]);
  await expect(notice).toHaveCount(0);
  await expect(create).toBeVisible();
  await expect(page.getByRole('button', { name: t('roles.functions.editLabel', { role: ROLE.name }) })).toBeVisible();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeFocused();
  await vos.check('Freigeschaltet');

  // Only this tab and this area: a reload keeps it, the accounts are still locked.
  await page.reload();
  await expect(create).toBeVisible();
  await page.goto('/verwaltung/konten');
  await expect(page.getByRole('region', { name: t('desktopOnly.title') })).toBeVisible();
});
