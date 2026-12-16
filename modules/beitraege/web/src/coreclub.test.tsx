import { describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { CREDITOR_NAME_MAX } from './lib/setup';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, flush, queryButton, renderApp, type, until } from './test/helpers';
import { RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP, type Creditor } from './types';

const de = createI18n('de').t;
const en = createI18n('en').t;
const CORE = 'Sportfreunde Köln e. V.';
const NAME = 'Name des Vereins';
const NAME_HINT = de('setup.creditor.nameHint', { max: CREDITOR_NAME_MAX });
const CORE_PATH = /^\/api\/settings\/core-club$/;
const SAVED: Creditor = {
  name: 'TSV Beispielstadt e. V.',
  address: 'Am Sportplatz 1\n09111 Beispielstadt',
  creditor_id: 'DE98ZZZ09999999999',
  iban: 'DE02 •••• 2051',
  changed_at: '2026-11-01T10:00:00.000Z',
};

function setupServer(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_MANAGE, RIGHT_SETUP];
  return server;
}

/** The texts tied to a field with aria-describedby: hints and errors. */
function describedBy(el: HTMLElement): string[] {
  return (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .filter(Boolean)
    .map((id) => document.getElementById(id)?.textContent ?? '');
}

async function creditorStep(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: '/einrichten?step=3', language });
  await until(() => app.container.querySelector('h1')?.textContent === (language === 'de' ? 'Gläubiger' : 'Creditor'));
  return app;
}

/** The polite live region at the name field. */
function nameRegion(root: HTMLElement): HTMLElement | null {
  return field(root, NAME).parentElement!.querySelector<HTMLElement>('[aria-live="polite"]');
}

/** The polite live region under the saved name. */
function differsRegion(root: HTMLElement): HTMLElement | null {
  return root.querySelector<HTMLElement>('section [aria-live="polite"]');
}

/** Fills every field of the creditor but the name. */
async function fillRest(root: HTMLElement) {
  await type(field<HTMLTextAreaElement>(root, 'Anschrift'), 'Am Sportplatz 1\n09111 Beispielstadt');
  await type(field(root, 'Gläubiger-ID'), 'DE98ZZZ09999999999');
  await type(field(root, 'IBAN des Vereinskontos'), 'DE02 1203 0000 0000 2020 51');
}

/** A few rounds for an answer that could still change the page. */
async function settle() {
  for (let i = 0; i < 5; i++) await flush();
}

describe('creditor name from the core, no creditor saved', () => {
  it('fills the empty name, says so at the field, and "Weiter" saves it', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep();
    const name = await eventually(() => {
      const el = field(app.container, NAME);
      expect(el.value).toBe(CORE);
      return el;
    });
    expect(describedBy(name)).toEqual([de('setup.creditor.prefilled')]);
    expect(server.callsTo('PUT', '/api/settings/creditor')).toEqual([]);
    await fillRest(app.container);
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(server.callsTo('PUT', '/api/settings/creditor').map((c) => (c.body as { name: string }).name)).toEqual([CORE]);
  });

  it('fills the name also when the answer comes after the page', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const release = server.holdOnly('GET', CORE_PATH);
    const app = await creditorStep();
    await settle();
    expect(field(app.container, NAME).value).toBe('');
    release();
    await eventually(() => expect(field(app.container, NAME).value).toBe(CORE));
  });

  it('the hint comes late into a polite live region that is there before the answer', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const release = server.holdOnly('GET', CORE_PATH);
    const app = await creditorStep();
    await settle();
    const before = nameRegion(app.container);
    expect(before).not.toBeNull();
    expect(before!.classList).toContain('break-words');
    expect(before!.textContent).toBe(NAME_HINT);
    release();
    await eventually(() => expect(nameRegion(app.container)!.textContent).toBe(de('setup.creditor.prefilled')));
    expect(nameRegion(app.container)).toBe(before);
    expect(field(app.container, NAME).getAttribute('aria-describedby')).toBe(before!.id);
  });

  it.each([
    ['de', 'Name des Vereins', '„Weiter“', 'Anschrift, Gläubiger-ID und IBAN'],
    ['en', 'Name of the club', '“Next”', 'address, creditor identifier and IBAN'],
  ] as const)('the short hint in %s names the button that saves and what goes with it', async (language, label, next, rest) => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep(language);
    const name = await eventually(() => {
      const el = field(app.container, label);
      expect(el.value).toBe(CORE);
      return el;
    });
    const [hint] = describedBy(name);
    expect(hint).toBe((language === 'de' ? de : en)('setup.creditor.prefilled'));
    expect(hint).toContain(next);
    expect(hint).toContain(rest);
  });

  it('keeps what was typed before the answer came', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const release = server.holdOnly('GET', CORE_PATH);
    const app = await creditorStep();
    await type(field(app.container, NAME), 'Mein Verein');
    release();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('Mein Verein');
    expect(describedBy(name)).toEqual([NAME_HINT]);
  });

  it('does not fill the name again once it was emptied', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep();
    await eventually(() => expect(field(app.container, NAME).value).toBe(CORE));
    await type(field(app.container, NAME), '');
    await settle();
    expect(field(app.container, NAME).value).toBe('');
    expect(describedBy(field(app.container, NAME))).toEqual([NAME_HINT]);
  });

  it('a name only taken from the core keeps the step optional', async () => {
    const server = setupServer();
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep();
    await eventually(() => expect(field(app.container, NAME).value).toBe(CORE));
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(server.callsTo('PUT', '/api/settings/creditor')).toEqual([]);
  });

  it.each([
    ['a name that does not fit', (s: FakeServer) => void (s.coreClub = { name: 'Verein ★', fits: false })],
    ['no name', (s: FakeServer) => void (s.coreClub = { name: null, fits: false })],
    ['an error', (s: FakeServer) => s.failNext('GET', CORE_PATH, 503, 'core_unavailable')],
    [
      'no network',
      () => {
        const real = globalThis.fetch;
        vi.stubGlobal('fetch', (input: string, init?: RequestInit) =>
          input.startsWith('/api/settings/core-club') ? Promise.reject(new TypeError('Failed to fetch')) : real(input, init),
        );
      },
    ],
    ['a hanging answer', (s: FakeServer) => void s.holdOnly('GET', CORE_PATH)],
  ])('with %s leaves the field empty without hint or error and still works', async (_, set) => {
    const server = setupServer();
    set(server);
    const app = await creditorStep();
    await settle();
    const name = field(app.container, NAME);
    expect(name.value).toBe('');
    expect(describedBy(name)).toEqual([NAME_HINT]);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    await type(name, 'TSV Beispielstadt e. V.');
    await fillRest(app.container);
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Mandatsreferenz');
    expect(server.callsTo('PUT', '/api/settings/creditor')).toHaveLength(1);
  });
});

describe('creditor name from the core, creditor saved', () => {
  it('a different name that fits gets a hint and "Namen übernehmen", which opens the form and sends nothing', async () => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep();
    await eventually(() => expect(app.text()).toContain('In der Vereinsverwaltung heißt der Verein „Sportfreunde Köln e. V.“.'));
    expect(app.text()).not.toContain(de('setup.creditor.coreNameUnfit', { max: CREDITOR_NAME_MAX }));
    const take = button(app.container, 'Namen übernehmen');
    expect(describedBy(take)).toEqual([`${de('setup.creditor.coreNameDiffers', { name: CORE })} ${de('setup.creditor.takeOverHint')}`]);
    const calls = server.calls.length;
    await click(take);
    expect(server.calls.length).toBe(calls);
    const name = field(app.container, NAME);
    expect(name.value).toBe(CORE);
    expect(describedBy(name)).toEqual([de('setup.creditor.takenOver')]);
    expect(field<HTMLTextAreaElement>(app.container, 'Anschrift').value).toBe(SAVED.address);
    expect(field(app.container, 'Gläubiger-ID').value).toBe(SAVED.creditor_id);
    expect(field(app.container, 'IBAN des Vereinskontos').value).toBe('');
    // Kept: the saved creditor stays as it was.
    await click(button(app.container, 'Gespeicherten Gläubiger behalten'));
    expect(app.text()).toContain(SAVED.name);
    expect(server.callsTo('PUT', '/api/settings/creditor')).toEqual([]);
  });

  it('a different name that does not fit gets the hint with the reason and no button', async () => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = { name: 'Verein ★', fits: false };
    const app = await creditorStep();
    await eventually(() => expect(app.text()).toContain('In der Vereinsverwaltung heißt der Verein „Verein ★“.'));
    expect(app.text()).toContain(de('setup.creditor.coreNameUnfit', { max: CREDITOR_NAME_MAX }));
    expect(app.text()).toContain(`länger als ${CREDITOR_NAME_MAX} Zeichen`);
    expect(app.text()).toContain('„Ändern“');
    expect(app.text()).not.toContain(de('setup.creditor.takeOverHint'));
    expect(queryButton(app.container, 'Namen übernehmen')).toBeUndefined();
  });

  it.each([
    ['fits', { name: CORE, fits: true }],
    ['does not fit', { name: 'Verein ★', fits: false }],
  ])('a name that %s comes late into a polite live region that is there before the answer', async (_, core) => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = core;
    const release = server.holdOnly('GET', CORE_PATH);
    const app = await creditorStep();
    await settle();
    const before = differsRegion(app.container);
    expect(before).not.toBeNull();
    expect(before!.textContent).toBe('');
    expect(before!.classList).toContain('empty:sr-only');
    expect(before!.classList).toContain('break-words');
    release();
    const differs = de('setup.creditor.coreNameDiffers', { name: core.name });
    await eventually(() => expect(differsRegion(app.container)!.textContent).toContain(differs));
    expect(differsRegion(app.container)).toBe(before);
    if (core.fits) {
      expect(before!.textContent).toBe(`${differs} ${de('setup.creditor.takeOverHint')}`);
      expect(button(app.container, 'Namen übernehmen').getAttribute('aria-describedby')).toBe(before!.id);
    } else {
      expect(before!.textContent).toBe(`${differs} ${de('setup.creditor.coreNameUnfit', { max: CREDITOR_NAME_MAX })}`);
      expect(queryButton(app.container, 'Namen übernehmen')).toBeUndefined();
    }
  });

  it('the reason in English names the limit and "Change"', async () => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = { name: 'Verein ★', fits: false };
    const app = await creditorStep('en');
    const unfit = en('setup.creditor.coreNameUnfit', { max: CREDITOR_NAME_MAX });
    await eventually(() => expect(app.text()).toContain(unfit));
    expect(unfit).toContain(`longer than ${CREDITOR_NAME_MAX} characters`);
    expect(unfit).toContain('“Change”');
    expect(queryButton(app.container, en('setup.creditor.takeOver'))).toBeUndefined();
  });

  it('in English too', async () => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep('en');
    await eventually(() => expect(app.text()).toContain('The club settings call the club “Sportfreunde Köln e. V.”.'));
    expect(button(app.container, en('setup.creditor.takeOver'))).toBeDefined();
  });

  it.each([
    ['the same name after trimming', { name: SAVED.name, fits: true }, { ...SAVED, name: ` ${SAVED.name}  ` }],
    ['no name at the core', { name: null, fits: false }, SAVED],
  ])('%s gives no hint', async (_, core, saved) => {
    const server = setupServer();
    server.settings.creditor = structuredClone(saved);
    server.coreClub = core;
    const app = await creditorStep();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    expect(app.text()).not.toContain('In der Vereinsverwaltung heißt der Verein');
    expect(differsRegion(app.container)?.textContent).toBe('');
    expect(queryButton(app.container, 'Namen übernehmen')).toBeUndefined();
  });

  it('never fills the name, not even when the field is emptied', async () => {
    const server = setupServer();
    server.settings.creditor = structuredClone(SAVED);
    server.coreClub = { name: CORE, fits: true };
    const app = await creditorStep();
    await until(() => server.callsTo('GET', '/api/settings/core-club').length === 1);
    await settle();
    await click(button(app.container, 'Ändern'));
    const name = field(app.container, NAME);
    expect(name.value).toBe(SAVED.name);
    await type(name, '');
    await settle();
    expect(field(app.container, NAME).value).toBe('');
    expect(describedBy(field(app.container, NAME))).toEqual([NAME_HINT]);
  });
});
