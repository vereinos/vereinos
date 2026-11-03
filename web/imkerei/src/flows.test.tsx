import { describe, expect, it } from 'vitest';
import { apiary, box, FakeServer, hive, inspection, EMPTY_OBSERVATIONS, UUID_V4 } from './test/fake-server';
import { button, click, field, renderApp, submit, type } from './test/helpers';

describe('apiaries', () => {
  it('starts empty with "Ersten Stand anlegen", without "Später"', async () => {
    new FakeServer().install();
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Noch keine Stände');
    expect(app.text()).not.toMatch(/Später|Jetzt nicht/);
    await click(button(app.container, 'Ersten Stand anlegen'));
    expect(app.path()).toBe('/apiaries/create');
  });

  it('created apiary shows in the list', async () => {
    const server = new FakeServer().install();
    const app = await renderApp({ path: '/apiaries/create' });
    await type(field(app.container, 'Name'), 'Obstwiese');
    await type(field(app.container, 'Ort'), 'Dresden');
    await type(field(app.container, 'Breitengrad'), '51,05');
    await type(field<HTMLSelectElement>(app.container, 'Art der Durchsicht'), 'subjective');
    await submit(app.container, 'Anlegen');
    expect(server.lastBody('POST', '/api/apiaries')).toEqual({
      name: 'Obstwiese',
      location: 'Dresden',
      latitude: 51.05,
      longitude: null,
      settings: { inspectionType: 'subjective' },
    });
    expect(app.path()).toBe('/apiaries/a1');
    await click(button(app.container, 'Stände'));
    expect(app.path()).toBe('/apiaries');
    expect(app.text()).toContain('Obstwiese');
    expect(app.text()).toContain('Eigentümer');
  });

  it('checks the fields before sending', async () => {
    const server = new FakeServer().install();
    const app = await renderApp({ path: '/apiaries/create' });
    await type(field(app.container, 'Breitengrad'), '91');
    await submit(app.container, 'Anlegen');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('Bitte ausfüllen.');
    expect(app.text()).toContain('Bitte eine Zahl im gültigen Bereich');
    const name = field(app.container, 'Name');
    expect(name.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(name.getAttribute('aria-describedby')!)?.textContent).toBe('Bitte ausfüllen.');
  });

  it('shows shared apiaries with their role', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary(), apiary({ id: 'a2', name: 'Bei Bernd', role: 'VIEWER', isShared: true })];
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Garten am Bach');
    expect(app.text()).toContain('Bei Bernd');
    expect(app.text()).toContain('Geteilt · Ansehen');
  });

  it('deletes after a confirmation that names hives and inspections, focus on cancel', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/apiaries/a1' });
    await click(button(app.container, 'Löschen'));
    const dialog = app.container.querySelector('dialog')!;
    expect(dialog.open).toBe(true);
    expect(dialog.textContent).toContain('mit allen seinen Völkern und deren Durchsichten');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Abbrechen'));
    expect(server.sent).toEqual([]);
    await click(button(app.container, 'Löschen'));
    await click(button(dialog, 'Löschen'));
    expect(server.calls()).toContain('DELETE /api/apiaries/a1');
    expect(app.path()).toBe('/apiaries');
    expect(app.text()).toContain('Noch keine Stände');
  });
});

describe('hives', () => {
  it('created hive shows on the apiary', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('An diesem Stand gibt es noch keine Völker.');
    await click(button(app.container, 'Volk anlegen'));
    expect(app.path()).toBe('/hives/create?apiaryId=a1');
    await type(field(app.container, 'Name'), 'Volk Linde');
    await type(field(app.container, 'Aufgestellt am'), '2026-04-15');
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'sanftmütig');
    await submit(app.container, 'Anlegen');
    expect(server.lastBody('POST', '/api/hives')).toEqual({
      name: 'Volk Linde',
      apiaryId: 'a1',
      status: 'ACTIVE',
      installationDate: '2026-04-15T00:00:00.000Z',
      notes: 'sanftmütig',
      positionRow: null,
      positionCol: null,
    });
    expect(app.path()).toBe('/hives/h1');
    await click(button(app.container, 'Garten am Bach'));
    expect(app.text()).toContain('Volk Linde');
    expect(app.text()).toContain('Aktiv');
  });

  it('edit sends neither settings nor boxes', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive({ boxes: [box()] })];
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('1 Zarge, 10 Rähmchen');
    await click(button(app.container, 'Bearbeiten'));
    expect(app.path()).toBe('/hives/h1/edit');
    await type(field(app.container, 'Name'), 'Volk 1a');
    await type(field<HTMLSelectElement>(app.container, 'Status'), 'INACTIVE');
    await submit(app.container, 'Speichern');
    const body = server.lastBody('PATCH', '/api/hives/h1');
    expect(body).not.toHaveProperty('settings');
    expect(body).not.toHaveProperty('boxes');
    expect(body).toMatchObject({ name: 'Volk 1a', status: 'INACTIVE' });
    expect(app.path()).toBe('/hives/h1');
    expect(app.text()).toContain('Volk 1a');
  });

  it('archives with DELETE after a confirmation', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Archivieren'));
    await click(button(app.container.querySelector('dialog[open]')!, 'Archivieren'));
    expect(server.calls()).toContain('DELETE /api/hives/h1');
    expect(app.path()).toBe('/apiaries/a1');
    expect(app.text()).toContain('An diesem Stand gibt es noch keine Völker.');
  });

  it('shows the score, translated warnings and the inspections of the hive', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [
      hive({
        hiveScore: { overallScore: 8, populationScore: 7.5, storesScore: null, queenScore: 6, warnings: [], confidence: 1 },
        lastInspectionWarnings: ['swarm_preparation', 'something_new'],
      }),
    ];
    server.inspections = [inspection()];
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('8 von 10');
    expect(app.text()).toContain('7,5 von 10');
    expect(app.text()).toContain('Nicht bewertet');
    expect(app.text()).toContain('Schwarmvorbereitung erkannt');
    expect(app.text()).toContain('Hinweis aus der letzten Durchsicht');
    expect(app.text()).not.toContain('something_new');
    expect(server.calls()).toContain('GET /api/inspections?hiveId=h1');
    expect(app.text()).toContain('Abgeschlossen');
  });
});

describe('inspections', () => {
  it('recorded inspection shows observations, notes and the score of the answer', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Durchsicht erfassen'));
    expect(app.path()).toBe('/hives/h1/inspections/create');
    await type(field(app.container, 'Datum'), '2026-10-25');
    await type(field(app.container, 'Uhrzeit'), '');
    await type(field<HTMLSelectElement>(app.container, 'Königin gesehen'), 'yes');
    await type(field(app.container, 'Stärke'), '16');
    await type(field(app.container, 'Rähmchen gesamt'), '20');
    await type(field(app.container, 'Eier'), '3');
    await type(field<HTMLSelectElement>(app.container, 'Brutbild'), 'solid');
    await type(field<HTMLSelectElement>(app.container, 'Umweiselungszellen'), 'yes');
    await click(field(app.container, 'Ruhig'));
    await click(field(app.container, 'Braucht Honigraum'));
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'Weiselzelle gefunden');
    await submit(app.container, 'Speichern');

    const body = server.lastBody('POST', '/api/inspections');
    expect(body).not.toHaveProperty('actions');
    expect(body).toMatchObject({ hiveId: 'h1', isAllDay: true, status: 'COMPLETED', notes: 'Weiselzelle gefunden' });
    // The ID comes from the browser (lib/save.ts), so a repeat stores it once.
    expect(body.id).toMatch(UUID_V4);
    expect(body.observations).toEqual({
      ...EMPTY_OBSERVATIONS,
      queenSeen: true,
      strength: 16,
      totalFrames: 20,
      eggsFrames: 3,
      broodPattern: 'solid',
      supersedureCells: true,
      additionalObservations: ['calm'],
      reminderObservations: ['needs_super'],
    });

    expect(app.path()).toBe(`/inspections/${String(body.id)}`);
    const text = app.text();
    expect(text).toContain('Königin gesehen');
    expect(text).toContain('Ja');
    expect(text).toContain('Geschlossen');
    expect(text).toContain('Ruhig');
    expect(text).toContain('Braucht Honigraum');
    expect(text).toContain('Weiselzelle gefunden');
    // The score comes from the server (the fake: strength / 2).
    expect(text).toContain('8 von 10');
    expect(text).toContain('Stille Umweiselung erkannt');
    expect(text).toContain('Volk 1');
    expect(text).toContain('Garten am Bach');
  });

  // A lost answer (status 0) queues the command offline (inspection-offline.test.tsx).
  it('sends the same id again after a failed answer, a new one after a change', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'erst');
    server.fail['POST /api/inspections'] = 503;
    await submit(app.container, 'Speichern');
    expect(app.container.querySelector('[role="alert"]')).not.toBeNull();
    await submit(app.container, 'Speichern');
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'anders');
    await submit(app.container, 'Speichern');
    const ids = server.sent.map((s) => s.body?.id);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
    delete server.fail['POST /api/inspections'];
    await submit(app.container, 'Speichern');
    expect(server.sent[3]!.body?.id).toBe(ids[2]);
    expect(app.path()).toBe(`/inspections/${String(ids[2])}`);
  });

  it('subjective apiaries rate from 0 to 10', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ settings: { inspectionType: 'subjective' } })];
    server.hives = [hive({ inspectionType: 'subjective' })];
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    expect(app.text()).not.toContain('Brutnest-Zählung');
    await type(field(app.container, 'Honigvorräte'), '11');
    await submit(app.container, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('Bitte eine ganze Zahl von 0 bis 10 angeben.');
    await type(field(app.container, 'Honigvorräte'), '7');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('POST', '/api/inspections').observations).toMatchObject({ honeyStores: 7 });
  });

  it('edit sends no actions, and the actions stay to read', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.inspections = [
      inspection({
        notes: 'alt',
        observations: { ...EMPTY_OBSERVATIONS, strength: 10, totalFrames: 18 },
        actions: [
          {
            id: 'x1',
            date: '2026-10-25T12:00:00.000Z',
            type: 'FEEDING',
            notes: 'Futter für den Winter',
            details: { type: 'FEEDING', amount: 2, unit: 'l', feedType: 'Sirup 3:2' },
          },
          { id: 'x2', date: '2026-10-25T12:00:00.000Z', type: 'NOTE', details: { type: 'NOTE', content: 'Wabe gebrochen' } },
        ],
      }),
    ];
    const app = await renderApp({ path: '/inspections/i1' });
    expect(app.text()).toContain('Fütterung');
    expect(app.text()).toContain('2 L Sirup 3:2');
    expect(app.text()).toContain('Futter für den Winter');
    expect(app.text()).toContain('Wabe gebrochen');
    expect(app.container.querySelectorAll('section li input, section li button')).toHaveLength(0);

    await click(button(app.container, 'Bearbeiten'));
    expect(app.path()).toBe('/inspections/i1/edit');
    expect(field(app.container, 'Stärke').value).toBe('10');
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('alt');
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'neu');
    await submit(app.container, 'Speichern');
    const body = server.lastBody('PATCH', '/api/inspections/i1');
    expect(body).not.toHaveProperty('actions');
    expect(body).toMatchObject({ notes: 'neu' });
    expect(body.observations).toMatchObject({ strength: 10, totalFrames: 18 });
    expect(app.path()).toBe('/inspections/i1');
    expect(app.text()).toContain('neu');
    expect(app.text()).toContain('Wabe gebrochen');
  });

  it('deletes without revertFrames after a confirmation', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.inspections = [inspection()];
    const app = await renderApp({ path: '/inspections/i1' });
    await click(button(app.container, 'Löschen'));
    const dialog = app.container.querySelector('dialog')!;
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Löschen'));
    // With ifUpdatedAt and the id of the command (2g-ii-c-ii-b-iii).
    const del = server.calls().find((c) => c.startsWith('DELETE /api/inspections/i1?'))!;
    const q = new URLSearchParams(del.slice(del.indexOf('?') + 1));
    expect(q.get('revertFrames')).toBe('false');
    expect(q.get('ifUpdatedAt')).toBe('2026-10-25T12:00:00.000Z');
    expect(q.get('commandId')).toMatch(/^[0-9a-f-]{36}$/);
    expect(app.path()).toBe('/hives/h1');
    expect(app.text()).toContain('Für dieses Volk gibt es noch keine Durchsicht.');
  });

  it('does not load the deleted inspection again, but the list of the hive', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.inspections = [inspection()];
    // From the hive to the inspection, so the list of the hive is cached.
    const app = await renderApp({ path: '/hives/h1' });
    await click(app.container.querySelector('a[href="/inspections/i1"]'));
    expect(app.path()).toBe('/inspections/i1');
    await click(button(app.container, 'Löschen'));
    await click(button(app.container.querySelector('dialog')!, 'Löschen'));

    const calls = server.calls();
    const deleted = calls.findIndex((c) => c.startsWith('DELETE /api/inspections/i1?'));
    expect(deleted).toBeGreaterThan(-1);
    const after = calls.slice(deleted + 1);
    expect(after).not.toContain('GET /api/inspections/i1');
    expect(after).toContain('GET /api/inspections?hiveId=h1');
    expect(app.path()).toBe('/hives/h1');
    expect(app.text()).toContain('Für dieses Volk gibt es noch keine Durchsicht.');
  });
});
