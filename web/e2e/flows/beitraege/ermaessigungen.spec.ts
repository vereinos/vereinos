import { expect, test } from '../../src/check.ts';
import { expectHelp, member, openMenuEntry, pickMember, signIn, slot, t } from './steps.ts';

// Reductions: a kind of its own per project (50 % with proof), assigned
// to a member of its own (the first four of the register) from 2027, an
// overlapping second assignment is refused (409 overlap), deleting the
// kind while the member has it too (409 in_use); after removing the
// assignment it goes. 2027 lies after the years of the flow sollstellung.
test('Ermäßigungen', async ({ page, vos }, info) => {
  const name = `Schüler ${info.project.name}`;
  const m = member(slot(info));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.reductions');
  await expect(page.getByRole('heading', { level: 1, name: t('reductions.title') })).toBeVisible();
  await expectHelp(page, 'ermaessigungen');
  await vos.check('Ermäßigungen');

  await page.getByRole('button', { name: t('reductions.create'), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('reductions.createTitle') });
  await create.getByLabel(t('reductions.field.name'), { exact: true }).fill(name);
  await create.getByLabel(t('reductions.field.kind'), { exact: true }).selectOption('PERCENT');
  await create.getByLabel(t('reductions.field.percent'), { exact: true }).fill('50');
  await create.getByLabel(t('reductions.field.needsProof'), { exact: true }).check();
  await vos.check('Ermäßigung anlegen');
  const created = page.waitForResponse((r) => r.url().endsWith('/api/reductions') && r.request().method() === 'POST');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  const id = ((await (await created).json()) as { id: string }).id;
  await expect(create).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name, exact: true })).toBeVisible();

  // Assign it to the member of this project, found by name.
  const assign = async (from: string) => {
    await page.getByRole('button', { name: t('reductions.assign'), exact: true }).click();
    const dialog = page.getByRole('dialog', { name: t('reductions.assignTitle') });
    await pickMember(dialog, t('reductions.field.member'), m);
    await dialog.getByLabel(t('reductions.field.reduction'), { exact: true }).selectOption({ label: name });
    await dialog.getByLabel(t('reductions.field.from'), { exact: true }).fill(from);
    await dialog.getByLabel(t('reductions.field.proof'), { exact: true }).fill('2026-12-01');
    return dialog;
  };
  let dialog = await assign('2027-01-01');
  await vos.check('Ermäßigung zuordnen');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await page.getByLabel(t('member.searchList'), { exact: true }).fill(m.family);
  await expect(page.getByRole('heading', { level: 3, name: m.name, exact: true })).toBeVisible();
  await expect(page.getByText(t('reductions.proofOn', { day: '01.12.2026' }), { exact: true })).toBeVisible();
  await vos.check('Zuordnung gefunden');

  // A second one at the same time: 409 overlap, explained in the dialog.
  vos.expectAnswer('/api/member-reductions', 409);
  dialog = await assign('2027-06-01');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog.getByText(t('error.overlap'), { exact: true })).toBeVisible();
  await vos.check('Zuordnung überschneidet sich');
  await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(dialog).toBeHidden();

  // Deleting the kind while the member has it: 409 in_use.
  vos.expectAnswer(`/api/reductions/${id}`, 409);
  await page.getByRole('button', { name: t('reductions.deleteLabel', { name }), exact: true }).click();
  let remove = page.getByRole('dialog', { name: t('reductions.deleteTitle', { name }) });
  await remove.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(remove.getByText(t('error.inUse'), { exact: true })).toBeVisible();
  await vos.check('Ermäßigung noch vergeben');
  await remove.getByRole('button', { name: t('action.cancel'), exact: true }).click();

  // Remove the assignment, then the kind goes.
  await page.getByRole('button', { name: t('reductions.removeAssignedLabel', { name: m.name }), exact: true }).click();
  const unassign = page.getByRole('dialog', { name: t('reductions.removeTitle', { name: m.name }) });
  await unassign.getByRole('button', { name: t('action.remove'), exact: true }).click();
  await expect(unassign).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name: m.name, exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: t('reductions.deleteLabel', { name }), exact: true }).click();
  remove = page.getByRole('dialog', { name: t('reductions.deleteTitle', { name }) });
  await remove.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(remove).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name, exact: true })).toHaveCount(0);
});
