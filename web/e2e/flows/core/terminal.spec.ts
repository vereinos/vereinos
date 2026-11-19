import type { WebSocketRoute } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The web terminal (/verwaltung/terminal). The core of --core runs without
// vos-supervisor, so the real way ends at "not available" (503
// supervisor_off of the check). The second part plays the core: page.route
// answers the check with 204 and page.routeWebSocket takes the WebSocket,
// sends output, takes input and a size, asks for a confirmation of an
// action of the shell (21e) and ends with idle. The real CSP of
// the core page applies throughout; xterm must not break it (style shim).
const t = texts('app');
/** The lazy chunk of the terminal page (script and stylesheet). */
const CHUNK = /\/assets\/admin-terminal-[^/]+\.(js|css)$/;

test('Terminal', async ({ page, vos }) => {
  const chunks: string[] = [];
  page.on('request', (r) => {
    if (CHUNK.test(new URL(r.url()).pathname)) chunks.push(r.url());
  });

  await page.goto('/verwaltung');
  const tile = page.getByRole('link', { name: startsWith(t('nav.terminal')) });
  await expect(tile).toBeVisible();
  expect(chunks, 'xterm loads on another page').toEqual([]);
  await tile.click();
  await expect(page).toHaveURL(/\/verwaltung\/terminal$/);
  await expect(page.getByRole('heading', { level: 1, name: t('admin.terminal.title') })).toBeVisible();
  await expect(page.getByText(t('admin.terminal.warning'))).toBeVisible();
  await desktopView(page, 'terminal');
  expect(chunks.length, 'the terminal chunk').toBeGreaterThan(0);
  await vos.check('Einstieg');

  // The real core has no supervisor: 503 supervisor_off is the answer
  // this step wants.
  vos.expectAnswer('/api/v1/terminal/check', 503);
  await page.getByRole('button', { name: t('admin.terminal.open') }).click();
  await expect(page.getByRole('status').filter({ hasText: t('admin.terminal.unavailable') })).toBeVisible();
  await expect(page.getByRole('link', { name: t('admin.terminal.toAdmin') })).toBeVisible();
  await vos.check('Nicht verfügbar');

  // From here on the test plays the core.
  await page.route('**/api/v1/terminal/check', (route) => route.fulfill({ status: 204, headers: { 'Cache-Control': 'no-store' } }));
  const input: string[] = [];
  const sizes: { rows: number; cols: number }[] = [];
  let server: WebSocketRoute | undefined;
  await page.routeWebSocket('**/api/v1/terminal', (ws) => {
    server = ws;
    ws.onMessage((m) => {
      if (typeof m === 'string') sizes.push(JSON.parse(m) as { rows: number; cols: number });
      else input.push(m.toString('utf8'));
    });
    ws.send(Buffer.from('Willkommen im Testterminal\r\n$ '));
  });
  await page.reload();
  await page.getByRole('button', { name: t('admin.terminal.open') }).click();
  const terminal = page.getByRole('group', { name: t('admin.terminal.label') });
  await expect(terminal.locator('.xterm-rows')).toContainText('Willkommen im Testterminal');
  await expect.poll(() => sizes.length).toBeGreaterThan(0);
  const size = sizes.at(-1)!;
  expect(size.rows).toBeGreaterThan(0);
  expect(size.cols).toBeGreaterThan(0);

  await page.keyboard.type('ls');
  await page.keyboard.press('Tab');
  await expect.poll(() => input.join('')).toBe('ls\t');
  server!.send(Buffer.from('ls\r\nmitglieder.csv\r\n$ '));
  await expect(terminal.locator('.xterm-rows')).toContainText('mitglieder.csv');
  await vos.check('Verbunden');

  // Esc goes to the shell, the Tab right after it leaves the terminal.
  await page.keyboard.press('Escape');
  await page.keyboard.press('Tab');
  await expect(page.getByRole('button', { name: t('admin.terminal.stop') })).toBeFocused();
  await expect.poll(() => input.join('')).toBe('ls\t\x1b');

  const srToggle = page.getByRole('checkbox', { name: t('admin.terminal.screenReader') });
  await srToggle.check();
  await expect(terminal.locator('.xterm-accessibility')).toBeAttached();
  await vos.check('Bildschirmleser-Modus');

  // The skip link comes right after the switch, shows with the focus and
  // jumps past the terminal to "Beenden".
  await expect(srToggle).toBeFocused();
  await page.keyboard.press('Tab');
  const skip = page.getByRole('link', { name: t('admin.terminal.skip') });
  await expect(skip).toBeFocused();
  expect((await skip.boundingBox())?.height).toBeGreaterThanOrEqual(48);
  await vos.check('Sprunglink');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: t('admin.terminal.stop') })).toBeFocused();
  await expect.poll(() => input.join('')).toBe('ls\t\x1b');

  // The shell asks for an action (21e): the core sends confirm over the
  // WebSocket, the page asks in a dialog; "Bestätigen" goes to the route
  // the test plays, then confirm_closed closes the dialog.
  const id = '0123456789abcdef0123456789abcdef';
  const confirmed: unknown[] = [];
  await page.route(`**/api/v1/terminal/confirmations/${id}`, (route) => {
    confirmed.push({ method: route.request().method(), body: route.request().postDataJSON() as unknown });
    return route.fulfill({ status: 202, contentType: 'application/json', json: { job: { id: 'f'.repeat(32) } } });
  });
  const expires = new Date(Date.now() + 2 * 60_000).toISOString().replace(/\.\d+Z$/, 'Z');
  server!.send(JSON.stringify({ type: 'confirm', id, action: 'stop', module: 'imkerei', all: false, expires_at: expires }));
  const dialog = page.getByRole('alertdialog', { name: t('admin.terminal.confirm.title') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText(t('admin.terminal.confirm.action.stop', { module: 'imkerei' }))).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('admin.terminal.confirm.reject') })).toBeFocused();
  await vos.check('Bestätigung');

  // "Bestätigen" is held for a moment after the dialog opens.
  const confirmButton = dialog.getByRole('button', { name: t('admin.terminal.confirm.confirm') });
  await expect(confirmButton).not.toHaveAttribute('aria-disabled', 'true');
  await confirmButton.click();
  await expect.poll(() => confirmed).toEqual([{ method: 'POST', body: { action: 'stop', module: 'imkerei', all: false } }]);
  server!.send(JSON.stringify({ type: 'confirm_closed', id, state: 'confirmed' }));
  await expect(dialog).toBeHidden();
  await expect(page.getByText(t('admin.terminal.confirm.outcome.confirmed'))).toBeVisible();

  // A second request, rejected: the status of the page is emptied when it
  // opens and says the outcome once the dialog is closed.
  const id2 = 'fedcba9876543210fedcba9876543210';
  const rejected: string[] = [];
  await page.route(`**/api/v1/terminal/confirmations/${id2}`, (route) => {
    rejected.push(route.request().method());
    return route.fulfill({ status: 204 });
  });
  server!.send(JSON.stringify({ type: 'confirm', id: id2, action: 'backup', module: '', all: true, expires_at: expires }));
  await expect(dialog).toBeVisible();
  const outcome = page.locator('[data-terminal-confirm-outcome]');
  await expect(outcome).toHaveAttribute('role', 'status');
  await expect(outcome).toBeEmpty();
  await dialog.getByRole('button', { name: t('admin.terminal.confirm.reject') }).click();
  await expect(dialog).toBeHidden();
  expect(rejected).toEqual(['DELETE']);
  await expect(page.getByRole('status').filter({ hasText: t('admin.terminal.confirm.outcome.rejected') })).toBeVisible();
  await vos.check('Ergebnis');

  // A transport with the club structure (3b-ii): every reach has a box,
  // "Bestätigen" waits for all of them and sends exactly the numbers.
  const id3 = '00112233445566778899aabbccddeeff';
  const transported: unknown[] = [];
  await page.route(`**/api/v1/terminal/confirmations/${id3}`, (route) => {
    transported.push(route.request().postDataJSON() as unknown);
    return route.fulfill({ status: 202, contentType: 'application/json', json: { job: null } });
  });
  const LONG = `abteilung-${'x'.repeat(54)}`;
  const base = { department: '', fee_type: '', group: '', parent: '', group_kind: '', role: '', name: '', rule: null, sensitive: [] as string[] };
  server!.send(
    JSON.stringify({
      type: 'confirm',
      id: id3,
      action: 'transport',
      module: '',
      all: false,
      expires_at: expires,
      plan_id: 'ab'.repeat(32),
      with_departments: true,
      steps: [],
      roles: [],
      structure: [
        { ...base, kind: 'department_create', department: LONG, name: `Abteilung ${'z'.repeat(60)}` },
        { ...base, kind: 'group_create', group: 'fb-alle', name: 'Fußball alle', group_kind: 'rule', rule: [{ department: LONG, subtree: true, fee_type: '' }] },
        { ...base, kind: 'role_group_bind', role: 'jugendleitung', group: 'fb-alle', sensitive: ['core.roles.write'], reach: 3, confirm: 'jugendleitung@fb-alle' },
        { ...base, kind: 'group_update', group: 'aktive', reach: 0, confirm: 'group:aktive' },
      ],
    }),
  );
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('heading', { name: t('admin.terminal.confirm.transport.structureTitle') })).toBeVisible();
  const transportConfirm = dialog.getByRole('button', { name: t('admin.terminal.confirm.confirm') });
  await expect(transportConfirm).toHaveAttribute('aria-disabled', 'true');
  await vos.check('Bestätigung mit Vereinsstruktur');
  await dialog.getByRole('checkbox', { name: t('transport.structure.reach_other', { count: 3 }) }).check();
  await dialog.getByRole('checkbox', { name: t('transport.structure.reachNone') }).check();
  await expect(transportConfirm).not.toHaveAttribute('aria-disabled', 'true');
  await transportConfirm.click();
  await expect
    .poll(() => transported)
    .toEqual([
      {
        action: 'transport',
        module: '',
        all: false,
        plan_id: 'ab'.repeat(32),
        confirm_structure: true,
        confirm_reach: { 'jugendleitung@fb-alle': 3, 'group:aktive': 0 },
      },
    ]);
  server!.send(JSON.stringify({ type: 'confirm_closed', id: id3, state: 'confirmed' }));
  await expect(dialog).toBeHidden();

  server!.send(JSON.stringify({ type: 'end', reason: 'idle' }));
  await server!.close({ code: 1000 });
  await expect(page.getByRole('status').filter({ hasText: t('admin.terminal.end.idle') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('admin.terminal.reconnect') })).toBeVisible();
  await vos.check('Beendet');
});
