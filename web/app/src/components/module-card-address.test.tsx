import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, render, stubApi, unmountAll } from '@/test/render';
import { createI18n } from '@/i18n';
import { ADDRESS_POLL_MS, ADDRESS_WAIT_MS, toModule, type ModuleInfo } from '@/lib/modules';
import { ADDRESS_FRESH_MS, freshUntil } from '@/lib/use-module-address';
import { ADDRESS_ANNOUNCE_MS, ADDRESS_USUAL_MS, ModuleCard } from './module-card';

const ADDRESS = 'GET /api/v1/modules/kasse/address';
const KASSE_URL = 'https://kasse-abcdefgh.verein.example/';
const SETTINGS_URL = 'https://kasse-abcdefgh.verein.example/einstellungen';

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const ago = (ms: number) => new Date(Date.now() - ms).toISOString();

const kasse = (installedAgo: number, extra: Record<string, unknown> = {}) =>
  toModule({
    id: 'kasse',
    name: { de: 'Vereinskasse', en: 'Till' },
    version: '2026.12.0',
    managed: true,
    installed_at: ago(installedAgo),
    state: 'running',
    sign_in: true,
    url: KASSE_URL,
    disturbed: false,
    resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
    setup: { state: 'done', url: SETTINGS_URL, allowed: true },
    ...extra,
  });

type Answer = () => Response;
const address = (state: string): Answer => () => jsonResponse({ tls: 'acme', state });

/** The address answers in turn; the last one repeats. */
function stub(answers: Answer[]) {
  let n = 0;
  return stubApi({
    routes: {
      [ADDRESS]: () => answers[Math.min(n++, answers.length - 1)]!(),
    },
  });
}

const cardOf = (m: ModuleInfo, addressWait: boolean, domainAllowed: boolean) => (
  <ModuleCard
    module={m}
    job={null}
    menu={[]}
    error=""
    offer={null}
    updateLock={null}
    noSurface={false}
    askAddress={false}
    addressWait={addressWait}
    domainAllowed={domainAllowed}
  />
);

async function show(modules: ModuleInfo[], addressWait = true, lang: 'de' | 'en' = 'de', domainAllowed = true) {
  await render(
    <I18nextProvider i18n={createI18n(lang)}>
      <MemoryRouter>
        {modules.map((m, i) => (
          <div key={i}>{cardOf(m, addressWait, domainAllowed)}</div>
        ))}
      </MemoryRouter>
    </I18nextProvider>,
  );
  await flush();
  return document.querySelector<HTMLElement>('article[data-module]')!;
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  await flush();
}

const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const open = (card: HTMLElement) => card.querySelector<HTMLElement>('[data-open]')!;
const settings = (card: HTMLElement) => card.querySelector<HTMLElement>('[data-setup]')!;
const live = (card: HTMLElement) => card.querySelector<HTMLElement>('[aria-live="polite"][data-address-status]')!;
const asked = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c.endsWith('/address')).length;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
});

afterEach(() => {
  unmountAll();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/** "Open" and "Settings" are blocked: focusable buttons without href, described by the visible note. */
function expectBlocked(card: HTMLElement, note: string) {
  const el = card.querySelector<HTMLElement>('[data-address-locked]');
  expect(el).not.toBeNull();
  expect(norm(el!.textContent)).toBe(note);
  for (const b of [open(card), settings(card)]) {
    expect(b.tagName).toBe('BUTTON');
    expect(b.getAttribute('aria-disabled')).toBe('true');
    expect(b.hasAttribute('href')).toBe(false);
    expect(b.getAttribute('aria-describedby')?.split(' ')).toContain(el!.id);
    expect(b.tabIndex).toBe(0);
  }
  expect(card.querySelector(`a[href^="${KASSE_URL}"]`)).toBeNull();
}

function expectFree(card: HTMLElement) {
  expect(card.querySelector('[data-address-locked]')).toBeNull();
  expect(open(card).tagName).toBe('A');
  expect(open(card).getAttribute('href')).toBe(KASSE_URL);
  expect(open(card).hasAttribute('aria-disabled')).toBe(false);
  expect(settings(card).getAttribute('href')).toBe(SETTINGS_URL);
}

describe('"Open" on the card while the page of a new module waits for its certificate', () => {
  it('blocks "Open" and "Settings" with the reason and the help, and a click opens nothing', async () => {
    const mock = stub([address('waiting')]);
    const card = await show([kasse(MINUTE)]);
    expectBlocked(card, 'Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.');
    expect(card.querySelector('a[href="/hilfe/domain#modulseite"]')).not.toBeNull();
    expect(live(card).textContent).toBe('');

    const windowOpen = vi.spyOn(window, 'open').mockReturnValue(null);
    const anchorClicks: string[] = [];
    const listen = (e: MouseEvent) => {
      const a = (e.target as Element).closest('a');
      if (a) anchorClicks.push(a.href);
    };
    document.addEventListener('click', listen, true);
    await click(open(card));
    await click(settings(card));
    document.removeEventListener('click', listen, true);
    expect(windowOpen).not.toHaveBeenCalled();
    expect(anchorClicks).toEqual([]);
    expect(asked(mock)).toBe(1);
  });

  it('turns the buttons into links once the address is ready, announces it and stops asking', async () => {
    const mock = stub([address('waiting'), address('ready')]);
    const card = await show([kasse(MINUTE)]);
    await advance(ADDRESS_POLL_MS - 1);
    expect(asked(mock)).toBe(1);
    expectBlocked(card, 'Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.');
    await advance(1);
    expect(asked(mock)).toBe(2);
    expectFree(card);
    expect(norm(live(card).textContent)).toBe('Die Seite von Vereinskasse ist jetzt erreichbar.');
    expect(live(card).getAttribute('aria-atomic')).toBe('true');
    // The focus is not moved anywhere.
    expect(document.activeElement).toBe(document.body);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(2);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('leaves no timer behind when the card goes', async () => {
    const mock = stub([address('waiting')]);
    await show([kasse(MINUTE)]);
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(2);
    unmountAll();
    expect(vi.getTimerCount()).toBe(0);
    await advance(ADDRESS_FRESH_MS);
    expect(asked(mock)).toBe(2);
  });

  it('frees the buttons on 403, there is nothing this account could wait for', async () => {
    const mock = stub([() => jsonResponse({ error: 'forbidden' }, 403)]);
    const card = await show([kasse(MINUTE)]);
    expectFree(card);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(1);
  });

  it('frees the buttons when the fresh window ends without "ready", without saying the page works', async () => {
    const mock = stub([address('waiting')]);
    const card = await show([kasse(ADDRESS_FRESH_MS - MINUTE)]);
    expectBlocked(card, 'Die Seite ist noch nicht erreichbar.');
    await advance(MINUTE);
    expectFree(card);
    expect(norm(live(card).textContent)).toBe(
      'Öffnen ist jetzt wieder möglich. Falls die Seite nicht lädt, warte kurz oder schau in der Hilfe nach.',
    );
    expect(live(card).getAttribute('data-address-status')).toBe('expired');
    expect(card.textContent).not.toContain('erreichbar.');
    expect(card.querySelector('a[href="/hilfe/domain#modulseite"]')).not.toBeNull();
    const before = asked(mock);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(before);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('keeps the buttons blocked after ten minutes of asking, until the fresh window ends', async () => {
    const mock = stub([address('waiting')]);
    const card = await show([kasse(MINUTE)]);
    await advance(ADDRESS_WAIT_MS);
    const before = asked(mock);
    expectBlocked(card, 'Die Seite ist noch nicht erreichbar.');
    expect(live(card).textContent).toBe('');
    // Date.now runs on while the test sets up: keep a second to spare.
    await advance(ADDRESS_FRESH_MS - MINUTE - ADDRESS_WAIT_MS - SECOND);
    expectBlocked(card, 'Die Seite ist noch nicht erreichbar.');
    expect(asked(mock)).toBe(before);
    await advance(SECOND);
    expectFree(card);
    expect(live(card).getAttribute('data-address-status')).toBe('expired');
  });

  it('stops promising "up to 5 minutes" once they have passed', async () => {
    stub([address('waiting')]);
    const card = await show([kasse(MINUTE)]);
    await advance(ADDRESS_USUAL_MS - MINUTE - SECOND);
    expectBlocked(card, 'Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.');
    await advance(SECOND);
    expectBlocked(card, 'Die Seite ist noch nicht erreichbar.');
    expect(card.querySelector('[data-address-locked="slow"]')).not.toBeNull();
  });

  it('keeps the buttons blocked when the address is paused and points to the domain page', async () => {
    stub([address('paused')]);
    const card = await show([kasse(MINUTE)]);
    expectBlocked(
      card,
      'Das Modul läuft, aber seine Adresse konnte nicht eingerichtet werden. Unter „Domain und Zertifikate“ steht, woran es liegt und was zu tun ist.',
    );
    expect(card.querySelector('[data-address-domain]')?.getAttribute('href')).toBe('/verwaltung/verein/domain');
    expect(card.textContent).not.toContain('vos-core');
  });

  it('tells an account without core.system.read to ask the administration when paused', async () => {
    stub([address('paused')]);
    const card = await show([kasse(MINUTE)], true, 'de', false);
    expect(card.querySelector('[data-address-domain]')).toBeNull();
    expect(norm(card.querySelector('[data-address-ask-admin]')?.textContent)).toBe('Frage deine Administration, sie sieht dort den Grund.');
  });

  it('never says "can be reached" when a paused address runs out of its window', async () => {
    stub([address('paused')]);
    const card = await show([kasse(ADDRESS_FRESH_MS - MINUTE)]);
    await advance(MINUTE);
    expectFree(card);
    expect(live(card).getAttribute('data-address-status')).toBe('expired');
    expect(card.textContent).not.toContain('erreichbar.');
    expect(card.querySelector('[data-address-domain]')?.getAttribute('href')).toBe('/verwaltung/verein/domain');
  });

  it('announces once when several cards turn ready together, and empties the region after a while', async () => {
    let state = 'waiting';
    const mock = stubApi({
      routes: {
        'GET /api/v1/modules/kasse/address': () => jsonResponse({ tls: 'acme', state }),
        'GET /api/v1/modules/chat/address': () => jsonResponse({ tls: 'acme', state }),
      },
    });
    await show([kasse(MINUTE), kasse(MINUTE, { id: 'chat' })]);
    expect(asked(mock)).toBe(2);
    state = 'ready';
    await advance(ADDRESS_POLL_MS);
    const cards = [...document.querySelectorAll<HTMLElement>('article[data-module]')];
    cards.forEach(expectFree);
    const said = cards.map((c) => norm(live(c).textContent)).filter(Boolean);
    expect(said).toHaveLength(1);
    await advance(ADDRESS_ANNOUNCE_MS);
    expect(cards.map((c) => live(c).textContent)).toEqual(['', '']);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('leaves settings on another address free', async () => {
    stub([address('waiting')]);
    const card = await show([kasse(MINUTE, { setup: { state: 'done', url: 'https://einstellungen.verein.example/kasse', allowed: true } })]);
    expect(open(card).getAttribute('aria-disabled')).toBe('true');
    expect(settings(card).tagName).toBe('A');
  });

  it('counts an install time in the future as fresh (clock skew)', async () => {
    const mock = stub([address('waiting')]);
    const card = await show([kasse(-MINUTE)]);
    expect(open(card).getAttribute('aria-disabled')).toBe('true');
    expect(asked(mock)).toBe(1);
  });

  it('speaks English as well', async () => {
    stub([address('waiting')]);
    const card = await show([kasse(MINUTE)], true, 'en');
    expect(norm(card.querySelector('[data-address-locked]')?.textContent)).toBe('The page is still being set up, this takes up to 5 minutes.');
  });

  it.each([
    ['added more than 15 minutes ago', kasse(ADDRESS_FRESH_MS + MINUTE), true],
    ['without an address', kasse(MINUTE, { url: undefined }), true],
    ['without address_wait (tls "off", or no catalog without core.modules.manage)', kasse(MINUTE), false],
  ] as [string, ModuleInfo, boolean][])('does not ask and leaves the buttons free for a module %s', async (_, m, wait) => {
    const mock = stub([address('waiting')]);
    const card = await show([m], wait);
    expect(asked(mock)).toBe(0);
    expect(card.querySelector('[data-address-locked]')).toBeNull();
    expect(card.querySelector('[data-open][aria-disabled]')).toBeNull();
    expect(settings(card).tagName).toBe('A');
    expect(vi.getTimerCount()).toBe(0);
  });

  it('asks nothing for a list of five old modules', async () => {
    const mock = stub([address('waiting')]);
    await show([1, 2, 3, 4, 5].map((h) => kasse(h * 60 * MINUTE, { id: `alt${h}` })));
    expect(document.querySelectorAll('article[data-module]')).toHaveLength(5);
    expect(asked(mock)).toBe(0);
    expect(document.querySelector('[data-address-locked]')).toBeNull();
  });
});

describe('freshUntil', () => {
  const now = Date.parse('2026-12-21T10:00:00Z');
  it.each([
    ['just added', { url: KASSE_URL, installedAt: '2026-12-21T09:59:00Z' }, true, now + ADDRESS_FRESH_MS - MINUTE],
    ['at the edge', { url: KASSE_URL, installedAt: '2026-12-21T09:45:00Z' }, true, null],
    ['in the future', { url: KASSE_URL, installedAt: '2026-12-21T10:05:00Z' }, true, now + 5 * MINUTE + ADDRESS_FRESH_MS],
    ['without address_wait', { url: KASSE_URL, installedAt: '2026-12-21T09:59:00Z' }, false, null],
    ['without url', { url: null, installedAt: '2026-12-21T09:59:00Z' }, true, null],
    ['without install time', { url: KASSE_URL, installedAt: null }, true, null],
    ['with a broken install time', { url: KASSE_URL, installedAt: 'gestern' }, true, null],
  ] as [string, Pick<ModuleInfo, 'url' | 'installedAt'>, boolean, number | null][])('%s', (_, m, wait, want) => {
    expect(freshUntil(m, wait, now)).toBe(want);
  });
});
