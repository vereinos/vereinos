import { vi, describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { fill } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, flush, renderApp, type, until } from './test/helpers';
import { RIGHT_READ, RIGHT_SETUP } from './types';

const de = createI18n('de').t;
const en = createI18n('en').t;
const CORE = 'TSV Muster e. V.';
const NAME = 'Name des Vereins';

/** The texts tied to a field with aria-describedby: hints and errors. */
function describedBy(el: HTMLElement): string[] {
  return (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .filter(Boolean)
    .map((id) => document.getElementById(id)?.textContent ?? '');
}

async function wizard() {
  const app = await renderApp({ path: '/setup?step=1' });
  await until(() => app.container.querySelector('h1')?.textContent === 'Vereinsdaten');
  return app;
}

async function settingsPage(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: '/settings', language });
  await eventually(() => field(app.container, language === 'de' ? NAME : 'Name of the club'));
  await until(() => !app.text().includes(language === 'de' ? 'Wird geladen' : 'Loading'));
  return app;
}

/** Fills every required field but the name. */
async function fillRest(root: HTMLElement) {
  await type(field(root, 'Straße und Hausnummer'), 'Sportweg 1');
  await type(field(root, 'Postleitzahl'), '09111');
  await type(field(root, 'Ort'), 'Chemnitz');
  await type(field(root, 'Finanzamt'), 'Chemnitz-Süd');
}

/** A few rounds for an answer that could still change the page. */
async function settle() {
  for (let i = 0; i < 5; i++) await flush();
}

describe('name of the club from the core, setup wizard', () => {
  it('fills the empty name, says so at the field, and "Weiter" saves it', async () => {
    const server = new FakeServer();
    server.coreClub = CORE;
    const app = await wizard();
    const name = await eventually(() => {
      const el = field(app.container, NAME);
      expect(el.value).toBe(CORE);
      return el;
    });
    expect(describedBy(name)).toEqual([de('setup.club.prefilled')]);
    expect(describedBy(name)[0]).toMatch(/Gespeichert wird er mit „Weiter“\.$/);
    expect(en('setup.club.prefilled')).toMatch(/It is saved with “Next”\.$/);
    expect(server.callsTo('PUT', '/api/settings')).toEqual([]);
    await fillRest(app.container);
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mitgliedsbeitrag');
    expect(server.callsTo('PUT', '/api/settings').map((c) => (c.body as { club_name: string }).club_name)).toEqual([CORE]);
  });

  it('fills the name also when the answer comes after the page', async () => {
    const server = new FakeServer();
    server.coreClub = CORE;
    const release = server.holdOnly('GET', /^\/api\/settings\/core-club$/);
    const app = await wizard();
    await settle();
    expect(field(app.container, NAME).value).toBe('');
    release();
    await eventually(() => expect(field(app.container, NAME).value).toBe(CORE));
  });

  it('keeps what was typed before the answer came', async () => {
    const server = new FakeServer();
    server.coreClub = CORE;
    const release = server.holdOnly('GET', /^\/api\/settings\/core-club$/);
    const app = await wizard();
    await type(field(app.container, NAME), 'Mein Verein');
    release();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('Mein Verein');
    expect(describedBy(name)).toEqual([]);
  });

  it('never fills a saved name, not even when the field is emptied', async () => {
    const server = new FakeServer();
    fill(server);
    server.coreClub = 'TSV Musterstadt e. V.';
    const app = await wizard();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('TSV Musterstadt e. V.');
    await type(name, '');
    await settle();
    expect(field(app.container, NAME).value).toBe('');
    expect(describedBy(field(app.container, NAME))).toEqual([]);
  });

  it.each([
    ['no name', (s: FakeServer) => void (s.coreClub = null)],
    ['an error', (s: FakeServer) => s.failNext('GET', /^\/api\/settings\/core-club$/, 503, 'core_unavailable')],
    [
      'no network',
      () => {
        const real = globalThis.fetch;
        vi.stubGlobal('fetch', (input: string, init?: RequestInit) =>
          input.startsWith('/api/settings/core-club') ? Promise.reject(new TypeError('Failed to fetch')) : real(input, init),
        );
      },
    ],
    ['a hanging answer', (s: FakeServer) => void s.holdOnly('GET', /^\/api\/settings\/core-club$/)],
  ])('with %s leaves the field empty without hint or error and still works', async (_, set) => {
    const server = new FakeServer();
    set(server);
    const app = await wizard();
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('');
    expect(describedBy(name)).toEqual([]);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    await type(name, 'TSV Musterstadt e. V.');
    await fillRest(app.container);
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mitgliedsbeitrag');
    expect(server.callsTo('PUT', '/api/settings')).toHaveLength(1);
  });
});

describe('name of the club from the core, settings', () => {
  it('a saved name other than the core name gets a hint with it; the field stays', async () => {
    const server = new FakeServer();
    fill(server);
    server.coreClub = CORE;
    const app = await settingsPage();
    const name = await eventually(() => {
      const el = field(app.container, NAME);
      expect(describedBy(el)).toEqual([de('settings.club.coreNameDiffers', { name: CORE })]);
      return el;
    });
    expect(name.value).toBe('TSV Musterstadt e. V.');
    expect(app.text()).toContain('In der Vereinsverwaltung heißt der Verein „TSV Muster e. V.“.');
    await click(button(app.container, 'Speichern'));
    await until(() => app.text().includes('Vereinsdaten gespeichert.'));
    expect(server.callsTo('PUT', '/api/settings')[0]!.body).toMatchObject({ club_name: 'TSV Musterstadt e. V.' });
  });

  it('the hint comes late into a polite live region that is there before the answer', async () => {
    const server = new FakeServer();
    fill(server);
    server.coreClub = CORE;
    const release = server.holdOnly('GET', /^\/api\/settings\/core-club$/);
    const app = await settingsPage();
    const region = () => field(app.container, NAME).parentElement!.querySelector<HTMLElement>('[aria-live="polite"]');
    expect(region()).not.toBeNull();
    expect(region()!.textContent).toBe('');
    const before = region();
    release();
    await eventually(() => expect(region()!.textContent).toBe(de('settings.club.coreNameDiffers', { name: CORE })));
    expect(region()).toBe(before);
    expect(region()!.classList).toContain('break-words');
    expect(describedBy(field(app.container, NAME))).toEqual([region()!.textContent]);
    expect(region()!.textContent).toContain('Passt der Name hier zum Freistellungsbescheid, ist nichts zu tun.');
  });

  it('in English too', async () => {
    const server = new FakeServer();
    fill(server);
    server.coreClub = CORE;
    const app = await settingsPage('en');
    await eventually(() => expect(describedBy(field(app.container, 'Name of the club'))).toEqual([en('settings.club.coreNameDiffers', { name: CORE })]));
    expect(app.text()).toContain('The club settings call the club “TSV Muster e. V.”.');
    expect(app.text()).toContain('If the name here matches the tax exemption notice, there is nothing to do.');
  });

  it.each([
    ['the same name after trimming', '  TSV Musterstadt e. V. '],
    ['the same name in another spelling', 'tsv Musterstadt e.V.'],
    ['no name at the core', null],
  ])('%s gives no hint', async (_, core) => {
    const server = new FakeServer();
    fill(server);
    server.coreClub = core;
    const app = await settingsPage();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    expect(describedBy(field(app.container, NAME))).toEqual([]);
  });

  it('nothing is saved yet: no hint and no name filled in', async () => {
    const server = new FakeServer();
    server.coreClub = CORE;
    const app = await settingsPage();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('');
    expect(describedBy(name)).toEqual([]);
  });

  it('without spenden.einrichten the core is not asked', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    fill(server);
    server.coreClub = CORE;
    const app = await settingsPage();
    await settle();
    expect(server.callsTo('GET', '/api/settings/core-club')).toEqual([]);
    expect(describedBy(field(app.container, NAME))).toEqual([]);
    expect(server.rights).not.toContain(RIGHT_SETUP);
  });
});
