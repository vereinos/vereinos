import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN, api, GROUPS, ROLE } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// Roles through groups (docs/rollen.md, "Rollen über Gruppen"): the
// section "Groups" of the role editor with connecting and the highlighted
// confirmation of the reach, the roles of a group with the lock on a
// phone, and where the roles of an account come from. The flow plays the
// bindings with page.route on top of the real core: binding for real
// would change what the other flows and the four projects read.
const t = texts('app');

interface ApiGroup {
  id: string;
  name: string;
}

async function groupIds(page: Page): Promise<{ manual: string; rule: string }> {
  const { groups } = (await api(page, 'GET', '/api/v1/groups')) as { groups: ApiGroup[] };
  const id = (name: string) => {
    const g = groups.find((x) => x.name === name);
    if (!g) throw new Error(`group ${name} missing from the set-up`);
    return g.id;
  };
  return { manual: id(GROUPS.manual), rule: id(GROUPS.rule) };
}

test('Rollen-Editor: Gruppen', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  const ids = await groupIds(page);
  const bindings = `/api/v1/roles/${ROLE.id}/groups`;
  await page.route(`**${bindings}`, (route) => route.fulfill({ json: { groups: [{ group_id: ids.manual, kind: 'manual', reach: 2 }] } }));
  // The core asks to confirm the reach of the rule group; nothing is bound.
  vos.expectAnswer(`${bindings}/${ids.rule}`, 409);
  await page.route(`**${bindings}/*`, (route) => route.fulfill({ status: 409, json: { error: 'confirmation_required', reach: 7, rights: ['core.roles.write'] } }));

  await page.goto(`/verwaltung/rollen/${ROLE.id}`);
  await expect(page.getByRole('heading', { level: 1, name: t('roles.editor.editTitle', { name: ROLE.name }) })).toBeVisible();
  await desktopView(page, 'roles', { played: true });
  await page.getByRole('button', { name: t('roles.editor.next') }).click();
  const section = page.locator('[data-role-groups]');
  const header = section.locator('h3 button');
  await expect(header).toHaveAttribute('aria-expanded', 'false');
  await expect(header).toContainText(t('roles.groups.count_one', { count: 1 }));
  await header.click();
  const bound = section.locator(`[data-role-group="${ids.manual}"]`);
  await expect(bound.getByRole('link', { name: GROUPS.manual })).toHaveAttribute('href', `/verwaltung/gruppen/${ids.manual}`);
  await expect(bound.getByText(t('roles.groups.reach_other', { count: 2 }))).toBeVisible();
  await vos.check('Bereich Gruppen');

  await section.getByRole('button', { name: t('roles.groups.add') }).click();
  const add = page.getByRole('dialog', { name: t('roles.groups.addTitle') });
  await add.getByLabel(t('roles.groups.choose'), { exact: true }).selectOption({ label: t('roles.groups.option.rule', { name: GROUPS.rule }) });
  await vos.check('Gruppe hinzufügen');
  await add.getByRole('button', { name: t('roles.groups.bind') }).click();

  const reach = page.getByRole('alertdialog', { name: t('roles.reach.title') });
  await expect(reach.getByText(t('roles.reach.count_other', { count: 7 }))).toBeVisible();
  await expect(reach.getByRole('button', { name: t('roles.reach.cancel') })).toBeFocused();
  await expect(reach.locator('[data-reach-rights]')).toHaveText(t('roles.reach.rights', { rights: t('roles.rightShort.core_roles_write') }));
  await expect(reach.getByRole('button', { name: t('roles.reach.confirm_other', { count: 7 }) })).toBeVisible();
  await vos.check('Reichweite bestätigen');
  await reach.getByRole('button', { name: t('roles.reach.cancel') }).click();
  await expect(reach).toBeHidden();
  await add.getByRole('button', { name: t('departments.dialog.cancel') }).click();

  await bound.getByRole('button', { name: t('roles.groups.unbind') }).click();
  const unbind = page.getByRole('alertdialog', { name: t('roles.groups.unbindTitle') });
  await expect(unbind.getByRole('button', { name: t('departments.dialog.cancel') })).toBeFocused();
  await vos.check('Gruppe trennen');
  await unbind.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await page.getByRole('button', { name: t('roles.editor.cancel') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();
});

test('Gruppe mit Rolle', async ({ page, vos }) => {
  await page.goto('/verwaltung/gruppen');
  const ids = await groupIds(page);
  await page.route(`**/api/v1/groups/${ids.manual}`, async (route) => {
    const res = await route.fetch();
    route.fulfill({ response: res, json: { ...(await res.json()), role_ids: [ROLE.id] } });
  });
  await page.goto(`/verwaltung/gruppen/${ids.manual}`);
  await expect(page.getByRole('heading', { level: 1, name: GROUPS.manual })).toBeVisible();
  const roles = page.locator('[data-group-roles]');
  await expect(roles.getByRole('heading', { level: 2, name: t('groups.roles.title') })).toBeVisible();
  await expect(roles.getByRole('link', { name: ROLE.name })).toHaveAttribute('href', `/verwaltung/rollen/${ROLE.id}`);
  const addMember = page.getByRole('button', { name: t('groups.addMember') });
  if (onPhone()) {
    // Members and delete move rights: behind the notice; renaming stays.
    await expect(addMember).toHaveCount(0);
    await vos.check('Gruppe mit Rolle auf dem Handy');
  }
  await desktopView(page, 'groups', { played: true });
  await expect(addMember).toBeVisible();
  await vos.check('Gruppe mit Rolle');
});

test('Herkunft der Rollen', async ({ page, vos }) => {
  await page.goto('/verwaltung/konten');
  const ids = await groupIds(page);
  const role = await api(page, 'GET', `/api/v1/roles/${ROLE.id}`);
  // The administrator holds admin directly and, played, the test role through the group by hand.
  await page.route(
    (url) => url.pathname === '/api/v1/roles' && url.searchParams.has('principal'),
    async (route) => {
      const res = await route.fetch();
      const body = (await res.json()) as { roles: Record<string, unknown>[] };
      route.fulfill({ response: res, json: { roles: [...body.roles, { ...(role as object), origins: [`group:${ids.manual}`] }] } });
    },
  );
  await page.reload();
  const origins = page.locator('[data-role-origins]').filter({ hasText: t('roles.origins.title', { name: ADMIN }) });
  const toggle = origins.getByRole('button', { name: t('roles.origins.title', { name: ADMIN }) });
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await vos.check('Konten mit Herkunft zugeklappt');
  await toggle.click();
  await expect(origins.locator('[data-origin-role="admin"] [data-origin="direct"]')).toHaveText(t('roles.origins.direct'));
  await expect(origins.locator(`[data-origin-role="${ROLE.id}"]`).getByRole('link', { name: GROUPS.manual })).toBeVisible();
  await vos.check('Konten mit Herkunft');
});
