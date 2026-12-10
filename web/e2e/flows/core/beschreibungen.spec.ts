import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { expectPaper } from './print.ts';

// Long descriptions show two lines and "Mehr anzeigen" (spec
// beschreibungen-einklappen): measured at the real width, not guessed from
// the length. The flow narrows and widens the window of every project, and
// plays a role with four rights with page.route, so nothing is saved.
const t = texts('app');

const ROLE = {
  id: 'e2e-beschreibungen',
  name: 'Beschreibungen Testrolle',
  rights: ['core.members.read', 'core.members.write', 'core.calendar.manage', 'core.groups.read'],
  builtin: false,
  created_at: '2026-12-10T09:00:00Z',
  updated_at: '2026-12-10T09:00:00Z',
};

const PHONE = { width: 360, height: 780 };
const DESKTOP = { width: 1280, height: 800 };

/** The content element of the description that holds text. */
const description = (page: Page, text: string) => page.locator('[data-expandable]').filter({ hasText: text });

/** The button of a description, found through its aria-controls. */
async function toggleOf(content: Locator): Promise<Locator> {
  const id = await content.getAttribute('id');
  if (!id) throw new Error('description without id');
  return content.page().locator(`button[aria-controls="${id}"]`);
}

/** Height and line height of an element, and whether its content is cut off. */
const box = (content: Locator) =>
  content.evaluate((el) => ({
    height: el.getBoundingClientRect().height,
    line: parseFloat(getComputedStyle(el).lineHeight),
    cut: el.scrollHeight - el.clientHeight > 1,
  }));

/** Plays the role with four rights on top of the real roles of the core. */
async function playRole(page: Page): Promise<void> {
  await page.route(
    (url) => url.pathname === '/api/v1/roles' && url.search === '',
    async (route) => {
      const response = await route.fetch();
      const body = (await response.json()) as { roles: unknown[] };
      await route.fulfill({ response, json: { ...body, roles: [...body.roles, ROLE] } });
    },
  );
  await page.route(`**/api/v1/roles/${ROLE.id}/principals`, (route) => route.fulfill({ json: { principals: [] } }));
  await page.route(`**/api/v1/roles/${ROLE.id}/groups`, (route) => route.fulfill({ json: { groups: [] } }));
}

test('Beschreibungen einklappen', async ({ page, vos }) => {
  await page.setViewportSize(PHONE);
  await playRole(page);
  await page.goto('/verwaltung/rollen');
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();

  // The introduction (170 characters) needs more than two lines at 360 px.
  const intro = description(page, t('roles.functions.intro'));
  const introToggle = await toggleOf(intro);
  await expect(introToggle).toHaveText(t('description.more'));
  await expect(introToggle).toHaveAttribute('aria-expanded', 'false');
  // Several buttons say the same: the text each opens describes it.
  await expect(introToggle).toHaveAttribute('aria-describedby', (await intro.getAttribute('id'))!);
  const folded = await box(intro);
  expect(folded.cut).toBe(true);
  expect(Math.abs(folded.height - 2 * folded.line)).toBeLessThanOrEqual(2);
  const target = await introToggle.boundingBox();
  expect(target?.height).toBeGreaterThanOrEqual(48);
  await vos.check('Beschreibung eingeklappt');

  await introToggle.click();
  await expect(introToggle).toHaveAttribute('aria-expanded', 'true');
  await expect(introToggle).toHaveText(t('description.less'));
  const open = await box(intro);
  expect(open.cut).toBe(false);
  expect(open.height).toBeGreaterThan(2 * open.line + 2);
  await vos.check('Beschreibung ausgeklappt');

  // The keyboard switches it once per key, not twice.
  await introToggle.focus();
  await page.keyboard.press('Enter');
  await expect(introToggle).toHaveAttribute('aria-expanded', 'false');
  await page.keyboard.press(' ');
  await expect(introToggle).toHaveAttribute('aria-expanded', 'true');
  await expect(introToggle).toBeFocused();

  // The rights of a template are what a click on it creates: never folded.
  await expect(page.locator('[data-template] li[data-right]').first()).toBeVisible();
  await expect(page.locator('[data-template] div[data-expandable]')).toHaveCount(0);

  // A short text keeps its one line and has no button.
  const short = page.locator('[data-template="kassenpruefer"] [data-expandable]');
  await expect(short).toHaveText(t('roles.templates.kassenpruefer.for'));
  expect((await box(short)).height).toBeLessThanOrEqual((await box(short)).line + 1);
  await expect(await toggleOf(short)).toHaveCount(0);

  // The introduction of the templates (106 characters) needs three lines at
  // 360 px and one at 1280 px: wider, its button goes, and the text is whole.
  const templates = description(page, t('roles.templates.intro'));
  const templatesToggle = await toggleOf(templates);
  await expect(templatesToggle).toBeVisible();
  await page.setViewportSize(DESKTOP);
  await expect(templatesToggle).toHaveCount(0);
  const wide = await box(templates);
  expect(wide.cut).toBe(false);
  expect(wide.height).toBeLessThanOrEqual(2 * wide.line + 1);
  await page.setViewportSize(PHONE);
  await expect(templatesToggle).toBeVisible();

  // A card with four rights shows the first and "Mehr anzeigen"; open, every right is in view.
  const card = page.getByRole('region', { name: ROLE.name, exact: true });
  const list = card.locator('[data-role-can] [data-expandable]');
  const listToggle = await toggleOf(list);
  await listToggle.scrollIntoViewIfNeeded();
  await expect(listToggle).toHaveText(t('description.moreRights'));
  expect((await box(list)).cut).toBe(true);
  await vos.check('Rechte eingeklappt');
  await listToggle.click();
  await expect(listToggle).toHaveText(t('description.lessRights'));
  expect((await box(list)).cut).toBe(false);
  const rights = card.locator('li[data-right]');
  await expect(rights).toHaveCount(ROLE.rights.length);
  for (const right of await rights.all()) {
    await right.scrollIntoViewIfNeeded();
    await expect(right).toBeInViewport();
  }
  await vos.check('Rechte ausgeklappt');

  // On paper everything is whole and no button shows: fold the list again first.
  await listToggle.click();
  await expect(listToggle).toHaveAttribute('aria-expanded', 'false');
  await page.emulateMedia({ media: 'print' });
  try {
    for (const b of await page.locator('[data-expandable] + button').all()) await expect(b).toBeHidden();
    expect((await box(list)).cut).toBe(false);
  } finally {
    await page.emulateMedia({ media: null });
  }
});

test('Beschreibungen auf Papier', async ({ page, vos }) => {
  await page.setViewportSize(PHONE);
  await page.route(
    (url) => url.pathname === '/api/v1/roles' && url.searchParams.get('holders') === '1',
    (route) =>
      route.fulfill({
        json: { roles: [ROLE], holders: [{ principal: 'e2e-beschreibungen-anna', role: ROLE.id, origins: ['direct'] }], scoped: [] },
      }),
  );
  await page.route('**/api/v1/accounts', (route) =>
    route.fulfill({
      json: {
        accounts: [
          {
            id: 'e2e-beschreibungen-anna',
            display_name: 'Anna Beschreibung',
            created_at: '2026-10-01T08:00:00Z',
            member_id: null,
            status: 'active',
            disabled_at: null,
            disabled_reason: null,
            locked_roles: [],
            kind: 'regular',
          },
        ],
      },
    }),
  );
  await page.goto('/verwaltung/wer-darf-was');
  await expect(page.getByRole('heading', { level: 1, name: t('whoMayWhat.title') })).toBeVisible();
  await page.locator('[data-overview-list]').getByRole('button', { name: ROLE.name }).first().click();
  const panel = page.locator(`[data-overview-panel="${ROLE.id}"]`);
  const list = panel.locator('[data-expandable]');
  const toggle = await toggleOf(list);
  await expect(toggle).toHaveText(t('description.moreRights'));
  expect((await box(list)).cut).toBe(true);
  await vos.check('Wer darf was? mit eingeklappten Rechten');

  await expectPaper(page, page.locator('[data-overview-table] table'), async () => {
    for (const b of await page.locator('[data-expandable] + button').all()) await expect(b).toBeHidden();
    const cut = await page.locator('[data-expandable]').evaluateAll((els) => els.filter((el) => el.scrollHeight !== el.clientHeight).length);
    expect(cut).toBe(0);
  });
  await expect(toggle).toBeVisible();
});
