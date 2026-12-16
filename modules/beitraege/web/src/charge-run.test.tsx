import { describe, expect, it, vi } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, controls, flush, queryButton, renderApp, until } from './test/helpers';
import type { Preview } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');

function preview(count: number, total: number): Preview {
  return {
    period: '2027',
    count,
    total_cents: total,
    departments: [
      { department_id: 'dep-haupt', count: count - 2, total_cents: total - 24000 },
      { department_id: 'dep-tennis', count: 2, total_cents: 24000 },
    ],
    hints: [
      { code: 'fee_type_without_rate', count: 1, members: ['m-clara'], fee_type_ids: ['ft-jug'] },
      { code: 'member_without_payer_row', count: 2, members: ['m-bernd', 'm-anna'] },
      { code: 'proof_missing_or_old', count: 1, members: ['m-gone'] },
      { code: 'held_skipped', count: 1, members: ['m-held'] },
    ],
  };
}

async function openPreview(server: FakeServer) {
  const app = await renderApp({ path: '/charge-run?period=2027' });
  await click(button(app.container, 'Vorschau anzeigen'));
  await until(() => app.text().includes('2. Vorschau für 2027'));
  expect(server.callsTo('POST', '/api/charge-runs/preview').at(-1)?.body).toEqual({ period: '2027' });
  return app;
}

describe('charge run', () => {
  it('shows count, sum, sums per department and hints with names, then sends what the preview showed', async () => {
    const server = new FakeServer();
    server.previews = [preview(412, 2468000)];
    const app = await openPreview(server);
    const text = plain(app.text());
    expect(text).toContain('Posten412');
    expect(text).toContain('Summe24.680,00 €');
    expect(text).toContain('Hauptverein410 Posten, 24.440,00 €');
    expect(text).toContain('Tennis2 Posten, 240,00 €');
    expect(text).toContain('1 Mitglied hat eine Beitragsart ohne Satz und bekommt keinen Posten.');
    expect(text).toContain('Beitragsarten: Jugend');
    expect(text).toContain('Bei 2 Mitgliedern ist noch kein Zahler eingetragen.Anna Ahorn, Bernd Birke');
    expect(text).toContain('gelöschtes Mitglied');
    expect(server.callsTo('POST', '/api/charge-runs')).toHaveLength(0);
    // Hints that can be resolved elsewhere link there.
    const links = [...app.container.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toContainEqual(['Zu den Beitragssätzen', '/rates?period=2027']);
    expect(links).toContainEqual(['Zu den Zahlern', '/payers?period=2027']);

    await click(button(app.container, 'Anlegen …'));
    expect(plain(app.text())).toContain('Sollstellung für 2027 anlegen: 412 Posten, 24.680,00 €. Angelegte Posten lassen sich nicht löschen, danach nur noch stornieren oder korrigieren.');
    // Nothing is sent before the confirmation.
    expect(server.callsTo('POST', '/api/charge-runs')).toHaveLength(0);
    await click(button(app.container, 'Anlegen'));
    await until(() => app.path() === '/?period=2027');
    expect(server.callsTo('POST', '/api/charge-runs').map((c) => c.body)).toEqual([{ period: '2027', expect: { count: 412, total_cents: 2468000 } }]);
    await until(() => app.text().includes('412 Posten angelegt.'));
  });

  it('cancelling the confirmation sends nothing', async () => {
    const server = new FakeServer();
    server.previews = [preview(3, 36000)];
    const app = await openPreview(server);
    await click(button(app.container, 'Anlegen …'));
    await click(button(app.container, 'Abbrechen'));
    expect(controls(app.container)).not.toContain('Anlegen');
    expect(server.callsTo('POST', '/api/charge-runs')).toHaveLength(0);
  });

  it('on 409 preview_changed says so, loads a new preview and runs only after a new confirmation', async () => {
    const server = new FakeServer();
    server.previews = [preview(412, 2468000), preview(413, 2480000)];
    server.failNext('POST', /^\/api\/charge-runs$/, 409, 'preview_changed');
    const scrolled = vi.fn();
    Element.prototype.scrollIntoView = scrolled;
    const app = await openPreview(server);
    expect(scrolled).not.toHaveBeenCalled();
    await click(button(app.container, 'Anlegen …'));
    await click(button(app.container, 'Anlegen'));
    await until(() => app.text().includes('Seit der Vorschau hat sich etwas geändert'));
    await until(() => plain(app.text()).includes('Summe24.800,00 €'));
    expect(server.callsTo('POST', '/api/charge-runs/preview')).toHaveLength(2);
    expect(app.path()).toBe('/charge-run?period=2027');
    // The dialog is closed; nothing runs again by itself.
    expect(controls(app.container)).not.toContain('Anlegen');
    for (let i = 0; i < 3; i++) await flush();
    expect(server.callsTo('POST', '/api/charge-runs')).toHaveLength(1);

    // On a phone the new preview may lie below: it scrolls into view.
    expect(scrolled.mock.contexts.at(-1)).toBe(app.container.querySelector('section[aria-labelledby="run-preview"]'));
    expect(scrolled).toHaveBeenCalledTimes(1);

    await click(button(app.container, 'Anlegen …'));
    expect(plain(app.text())).toContain('Sollstellung für 2027 anlegen: 413 Posten, 24.800,00 €.');
    await click(button(app.container, 'Anlegen'));
    await until(() => app.path() === '/?period=2027');
    expect(server.callsTo('POST', '/api/charge-runs').map((c) => c.body)).toEqual([
      { period: '2027', expect: { count: 412, total_cents: 2468000 } },
      { period: '2027', expect: { count: 413, total_cents: 2480000 } },
    ]);
    delete (Element.prototype as { scrollIntoView?: unknown }).scrollIntoView;
  });

  it.each([
    ['preview', /^\/api\/charge-runs\/preview$/, 409, 'pseudonyms_unresolved', 'Zu viele Mitglieder mit Posten fehlen gerade'],
    ['preview', /^\/api\/charge-runs\/preview$/, 503, 'core_unavailable', 'Der Verein ist gerade nicht erreichbar'],
    ['preview', /^\/api\/charge-runs\/preview$/, 400, 'invalid', 'Diesen Zeitraum kann die Sollstellung nicht anlegen'],
    ['run', /^\/api\/charge-runs$/, 409, 'pseudonyms_unresolved', 'Zu viele Mitglieder mit Posten fehlen gerade'],
    ['run', /^\/api\/charge-runs$/, 503, 'core_unavailable', 'Der Verein ist gerade nicht erreichbar'],
  ] as const)('%s: %d %s has its own text', async (step, path, status, code, text) => {
    const server = new FakeServer();
    server.previews = [preview(2, 24000)];
    if (step === 'preview') {
      server.failNext('POST', path, status, code);
      const app = await renderApp({ path: '/charge-run?period=2027' });
      await click(button(app.container, 'Vorschau anzeigen'));
      await until(() => app.text().includes(text));
      expect(queryButton(app.container, 'Anlegen …')).toBeUndefined();
      return;
    }
    const app = await openPreview(server);
    server.failNext('POST', path, status, code);
    await click(button(app.container, 'Anlegen …'));
    await click(button(app.container, 'Anlegen'));
    await until(() => app.text().includes(text));
    expect(app.path()).toBe('/charge-run?period=2027');
    expect(server.callsTo('POST', '/api/charge-runs/preview')).toHaveLength(1);
  });

  it('a preview without charges offers nothing to create', async () => {
    const server = new FakeServer();
    server.previews = [{ period: '2027', count: 0, total_cents: 0, departments: [], hints: [] }];
    const app = await openPreview(server);
    expect(app.text()).toContain('Für diesen Zeitraum gibt es nichts anzulegen');
    expect(queryButton(app.container, 'Anlegen …')).toBeUndefined();
  });
});
