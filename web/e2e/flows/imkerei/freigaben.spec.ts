import type { Locator } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { createApiary, names, signIn, t } from './steps.ts';

const BERND = 'Bernd Bienenfreund';
// The helper directory of the test core: Anna (the test person) is the host of Bernd and the
// guest Tom; Gina is a guest of Clara and must never show to Anna.
const TOM = 'Tom Gartenfreund';
const GINA = 'Gina Gast';
const CLARA = 'Clara Wabenfee';

/** The ids an element points at with aria-describedby, as their texts. */
async function describedBy(el: Locator): Promise<string> {
  return el.evaluate((e) =>
    (e.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .filter(Boolean)
      .map((id) => document.getElementById(id)?.textContent ?? '')
      .join(' '),
  );
}

// Browser check of imkerei-freigaben-ui-3096 and gastkonten-5: apiary → "Helfer hinzufügen"
// → "Meine Helfer" with Bernd and the guest Tom (marked "Gast", explained once below the list),
// "Weitere Mitglieder" with Clara,
// never Gina (a guest of Clara) → Bernd Bienenfreund as "Ansehen"
// → role "Bearbeiten" → network off: the buttons are off and say why →
// network on → "Entfernen" (dialog: focus on "Abbrechen", Escape closes)
// → removed, the list is empty. Leaving needs a second person signed in;
// the test core has one, so only vitest checks it.
test('Freigaben', async ({ page, vos }, info) => {
  const n = names(info, 'Freigaben');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);

  const section = page.getByRole('region', { name: t('sharing.title') });
  await expect(section.getByText(t('sharing.empty'))).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  await vos.check('Stand ohne Helfer');

  // Add Bernd as "Ansehen".
  await section.getByRole('button', { name: t('sharing.add'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('sharing.addTitle') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel(t('sharing.search'), { exact: true })).toBeFocused();
  await expect(dialog.getByRole('radio', { name: BERND })).toBeVisible();
  const mine = dialog.getByRole('group', { name: t('sharing.myHelpers') });
  const others = dialog.getByRole('group', { name: t('sharing.otherMembers') });
  await expect(mine.getByRole('radio', { name: BERND })).toBeVisible();
  await expect(mine.getByRole('radio', { name: TOM })).toBeVisible();
  await expect(mine.locator('label', { hasText: TOM }).getByText(t('sharing.guest'), { exact: true })).toBeVisible();
  await expect(others.getByRole('radio', { name: CLARA })).toBeVisible();
  await expect(others.getByRole('radio', { name: BERND })).toHaveCount(0);
  await expect(dialog.getByText(GINA)).toHaveCount(0);
  await expect(dialog.getByText(t('sharing.noHelpers'))).toHaveCount(0);
  await expect(dialog.getByText(t('sharing.guestHint'), { exact: true })).toHaveCount(1);
  await mine.getByRole('radio', { name: TOM }).check();
  await expect(mine.getByRole('radio', { name: TOM })).toBeChecked();
  await vos.check('Dialog mit eigenen Helfern');
  await dialog.getByLabel(t('sharing.search'), { exact: true }).fill('bern');
  await expect(dialog.getByText(t('sharing.guestHint'), { exact: true })).toHaveCount(0);
  await dialog.getByRole('radio', { name: BERND }).check();
  await expect(dialog.getByRole('radio', { name: t('sharing.role.VIEWER'), exact: true })).toBeChecked();
  await vos.check('Dialog Helfer hinzufügen');
  await dialog.getByRole('button', { name: t('sharing.addConfirm'), exact: true }).click();
  await expect(dialog).toBeHidden();
  const role = section.getByLabel(t('sharing.roleOf', { name: BERND }), { exact: true });
  await expect(role).toHaveValue('VIEWER');
  await expect(section.getByRole('status')).toHaveText(t('sharing.added', { name: BERND }));

  // Role "Bearbeiten", saved at once.
  await role.selectOption('EDITOR');
  await expect(section.getByRole('status')).toHaveText(
    t('sharing.roleSaved', { name: BERND, role: t('sharing.role.EDITOR') }),
  );
  await page.reload();
  await expect(role).toHaveValue('EDITOR');
  await section.scrollIntoViewIfNeeded();
  await vos.check('Helfer mit Rolle Bearbeiten');

  // Without network: everything off, with the reason.
  const add = section.getByRole('button', { name: t('sharing.add'), exact: true });
  const remove = section.getByRole('button', { name: t('sharing.removeOne', { name: BERND }), exact: true });
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  for (const el of [add, role, remove]) {
    await expect(el).toBeDisabled();
    expect(await describedBy(el)).toBe(t('sharing.offline'));
  }
  await section.scrollIntoViewIfNeeded();
  await vos.check('Ohne Netz: Freigaben aus');
  await vos.offline(false);
  await expect(remove).toBeEnabled();

  // Remove: focus on "Abbrechen", Escape closes; then confirmed.
  await remove.click();
  const confirm = page.getByRole('dialog', { name: t('sharing.removeTitle', { name: BERND }) });
  await expect(confirm).toBeVisible();
  await expect(confirm.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Dialog Freigabe entfernen');
  await page.keyboard.press('Escape');
  await expect(confirm).toBeHidden();
  await expect(section.getByText(BERND)).toBeVisible();
  await remove.click();
  await confirm.getByRole('button', { name: t('sharing.remove'), exact: true }).click();
  await expect(confirm).toBeHidden();
  await expect(section.getByText(t('sharing.empty'))).toBeVisible();
  await expect(section.getByRole('status')).toHaveText(t('sharing.removed', { name: BERND }));
  await vos.check('Helfer entfernt');
});
