import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { renderToString } from 'react-dom/server';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, render, stubApi, unmountAll } from '@/test/render';
import { createI18n } from '@/i18n';
import { ADDRESS_POLL_MS, ADDRESS_WAIT_MS, toModule } from '@/lib/modules';
import { ModuleInstallFinish } from './module-install-finish';

const ADDRESS = 'GET /api/v1/modules/kasse/address';
const KASSE_URL = 'https://kasse-abcdefgh.verein.example/';
const WIZARD_URL = 'https://kasse-abcdefgh.verein.example/einrichten';

const kasse = toModule({
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: KASSE_URL,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
  setup: { state: 'unknown', url: WIZARD_URL, allowed: true },
});

type Answer = () => Response;
const address = (state: string, tls = 'acme'): Answer => () => jsonResponse({ tls, state });

/** The address answers in turn; the last one repeats. */
function stub(answers: Answer[]) {
  let n = 0;
  return stubApi({
    routes: {
      [ADDRESS]: () => answers[Math.min(n++, answers.length - 1)]!(),
    },
  });
}

const handlers = { onOpened: vi.fn(), onLater: vi.fn(), onNotNow: vi.fn() };

const finishOf = (wait: boolean, lang: 'de' | 'en' = 'de', domainAllowed = true) => (
  <I18nextProvider i18n={createI18n(lang)}>
    <MemoryRouter>
      <ModuleInstallFinish
        id="kasse"
        addressWait={wait}
        domainAllowed={domainAllowed}
        name="Vereinskasse"
        module={kasse}
        roles={null}
        entry={{ roles: [], opened: false }}
        holders={{}}
        roleName={(r) => r}
        {...handlers}
      />
    </MemoryRouter>
  </I18nextProvider>
);

async function show(wait: boolean, lang: 'de' | 'en' = 'de', domainAllowed = true) {
  await render(finishOf(wait, lang, domainAllowed));
  await flush();
  return document.querySelector<HTMLElement>('[data-finish]')!;
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  await flush();
}

const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const heading = (finish: HTMLElement) => norm(finish.querySelector('h3')?.textContent);
const live = (finish: HTMLElement) => finish.querySelector<HTMLElement>('[aria-live="polite"][data-address-status]')!;
const open = (finish: HTMLElement) => finish.querySelector<HTMLElement>('[data-next-open]')!;
const setupNow = (finish: HTMLElement) => finish.querySelector<HTMLElement>('[data-setup-now] a, [data-setup-now] button')!;
const asked = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c === ADDRESS).length;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
});

afterEach(() => {
  unmountAll();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/** Both buttons are blocked: focusable, without href, described by the visible note. */
function expectBlocked(finish: HTMLElement) {
  const note = finish.querySelector<HTMLElement>('[data-address-locked]');
  expect(note).not.toBeNull();
  for (const el of [open(finish), setupNow(finish)]) {
    expect(el.tagName).toBe('BUTTON');
    expect(el.getAttribute('aria-disabled')).toBe('true');
    expect(el.hasAttribute('href')).toBe(false);
    expect(el.getAttribute('aria-describedby')).toBe(note!.id);
    expect(el.tabIndex).toBe(0);
    expect(el.className).toContain('cursor-not-allowed');
  }
  // Nothing in the finish leads to the page of the module yet.
  expect(finish.querySelector(`a[href^="${KASSE_URL}"]`)).toBeNull();
}

describe('the finish while the page of the module waits for its certificate', () => {
  it('says the module runs, blocks settings and "Open" and opens nothing on a click', async () => {
    const mock = stub([address('waiting')]);
    const finish = await show(true);
    expect(heading(finish)).toBe('Vereinskasse läuft.');
    expect(finish.getAttribute('data-address')).toBe('waiting');
    expect(norm(live(finish).textContent)).toBe(
      'Das Modul läuft. Seine Seite ist in bis zu 5 Minuten erreichbar. Bis dahin kann dein Browser eine Fehlermeldung zeigen. Das ist normal.',
    );
    expect(live(finish).getAttribute('aria-atomic')).toBe('true');
    expectBlocked(finish);
    expect(norm(finish.querySelector('[data-address-locked]')?.textContent)).toBe('Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.');
    // The setup wizard needs as long as the page.
    expect(norm(finish.querySelector('[data-setup-now] p')?.textContent)).toContain('bis zu 5 Minuten dauern');
    expect(norm(finish.querySelector('[data-setup-now] p')?.textContent)).not.toContain('ein paar Sekunden');

    const windowOpen = vi.spyOn(window, 'open').mockReturnValue(null);
    const anchorClicks: string[] = [];
    const listen = (e: MouseEvent) => {
      const a = (e.target as Element).closest('a');
      if (a) anchorClicks.push(a.href);
    };
    document.addEventListener('click', listen, true);
    await click(open(finish));
    await click(setupNow(finish));
    document.removeEventListener('click', listen, true);
    expect(windowOpen).not.toHaveBeenCalled();
    expect(anchorClicks).toEqual([]);
    expect(handlers.onOpened).not.toHaveBeenCalled();
    // "Later" and "Not now" stay.
    expect(finish.querySelector('[data-finish-later]')).not.toBeNull();
    expect(finish.querySelector('[data-finish-not-now]')).not.toBeNull();
    expect(asked(mock)).toBe(1);
  });

  it('frees the buttons once the address is ready, announces it and stops asking', async () => {
    const mock = stub([address('waiting'), address('pending-is-not-a-state'), address('waiting'), address('ready')]);
    const finish = await show(true);
    expect(asked(mock)).toBe(1);
    await advance(ADDRESS_POLL_MS - 1);
    expect(asked(mock)).toBe(1);
    await advance(1);
    // An answer it does not know changes nothing.
    expect(asked(mock)).toBe(2);
    expect(finish.getAttribute('data-address')).toBe('waiting');
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(3);
    expectBlocked(finish);
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(4);
    expect(heading(finish)).toBe('Vereinskasse ist bereit.');
    expect(norm(live(finish).textContent)).toBe('Die Seite von Vereinskasse ist jetzt erreichbar.');
    expect(finish.querySelector('[data-address-locked]')).toBeNull();
    const link = open(finish);
    expect(link.tagName).toBe('A');
    expect(link.getAttribute('href')).toBe(KASSE_URL);
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.hasAttribute('aria-disabled')).toBe(false);
    expect(setupNow(finish).getAttribute('href')).toBe(WIZARD_URL);
    // The focus stays where it was: on the heading.
    expect(document.activeElement).toBe(finish.querySelector('h3'));
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(4);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('says the address could not be set up when it is paused and keeps the buttons blocked', async () => {
    stub([address('paused')]);
    const finish = await show(true);
    expect(heading(finish)).toBe('Vereinskasse läuft.');
    expect(norm(live(finish).textContent)).toContain('konnte nicht eingerichtet werden');
    expect(finish.querySelector('[data-address-domain]')?.getAttribute('href')).toBe('/verwaltung/verein/domain');
    expectBlocked(finish);
    expect(norm(finish.querySelector('[data-address-locked]')?.textContent)).toBe('Die Seite ist noch nicht erreichbar.');
    // No server commands.
    expect(finish.textContent).not.toContain('vos-core');
  });

  it('stops after ten minutes, says it takes longer than expected and checks again on request', async () => {
    const mock = stub([address('waiting')]);
    const finish = await show(true);
    await advance(ADDRESS_WAIT_MS - 1);
    const before = asked(mock);
    expect(before).toBe(ADDRESS_WAIT_MS / ADDRESS_POLL_MS);
    expect(finish.querySelector('[data-address-retry]')).toBeNull();
    await advance(1);
    expect(norm(live(finish).textContent)).toContain('dauert länger als erwartet');
    expect(norm(live(finish).textContent)).toContain('Das Modul läuft trotzdem, du kannst später noch einmal nachsehen.');
    expect(finish.querySelector('[data-address-domain]')?.getAttribute('href')).toBe('/verwaltung/verein/domain');
    expectBlocked(finish);
    expect(vi.getTimerCount()).toBe(0);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(before);

    // "Check again": a new round; the button goes, the focus moves to the heading.
    finish.querySelector<HTMLElement>('[data-address-retry]')!.focus();
    await click(finish.querySelector('[data-address-retry]'));
    await flush();
    expect(document.activeElement).toBe(finish.querySelector('h3'));
    expect(asked(mock)).toBe(before + 1);
    expect(finish.querySelector('[data-address-retry]')).toBeNull();
    expect(norm(live(finish).textContent)).toContain('in bis zu 5 Minuten erreichbar');
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(before + 2);
  });

  it('names the administration instead of the domain page without core.system.read', async () => {
    stub([address('paused')]);
    const finish = await show(true, 'de', false);
    expect(finish.querySelector('[data-address-domain]')).toBeNull();
    expect(norm(finish.querySelector('[data-address-ask-admin]')?.textContent)).toBe('Frage deine Administration, sie sieht dort den Grund.');
  });

  it('hands the focus to the heading when the domain link goes with "ready"', async () => {
    stub([address('paused'), address('ready')]);
    const finish = await show(true);
    finish.querySelector<HTMLElement>('[data-address-domain]')!.focus();
    await advance(ADDRESS_POLL_MS);
    expect(finish.querySelector('[data-address-domain]')).toBeNull();
    expect(document.activeElement).toBe(finish.querySelector('h3'));
  });

  it('fills the live region only after mounting, so the first state is announced', async () => {
    stub([address('waiting')]);
    // The first render, before any effect: the region is there and empty.
    const first = document.createElement('div');
    first.innerHTML = renderToString(finishOf(true));
    expect(first.querySelector('[aria-live="polite"][data-address-status]')?.textContent).toBe('');
    const finish = await show(true);
    expect(norm(live(finish).textContent)).toContain('in bis zu 5 Minuten erreichbar');
  });

  it('ends asking when the finish closes, without a timer left', async () => {
    const mock = stub([address('waiting')]);
    await show(true);
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(2);
    unmountAll();
    expect(vi.getTimerCount()).toBe(0);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(2);
  });

  it.each([
    [
      'the network fails',
      () => {
        throw new TypeError('offline');
      },
    ],
    ['the core fails', () => jsonResponse({ error: 'internal' }, 500)],
  ] as [string, Answer][])('keeps asking without a change when %s', async (_, failure) => {
    const mock = stub([address('waiting'), failure, address('ready')]);
    const finish = await show(true);
    await advance(ADDRESS_POLL_MS);
    expect(asked(mock)).toBe(2);
    expect(finish.getAttribute('data-address')).toBe('waiting');
    await advance(ADDRESS_POLL_MS);
    expect(finish.getAttribute('data-address')).toBe('ready');
  });

  it.each([
    [403, 'forbidden'],
    [404, 'not_found'],
  ])('frees the buttons on %i, there is nothing to wait for', async (status, error) => {
    const mock = stub([() => jsonResponse({ error }, status)]);
    const finish = await show(true);
    expect(finish.getAttribute('data-address')).toBe('ready');
    expect(open(finish).getAttribute('href')).toBe(KASSE_URL);
    await advance(ADDRESS_WAIT_MS);
    expect(asked(mock)).toBe(1);
  });

  it('shows the finish as before without tls "acme": free buttons, no waiting, no request', async () => {
    const mock = stub([address('ready', 'off')]);
    const finish = await show(false);
    expect(heading(finish)).toBe('Vereinskasse ist bereit.');
    expect(live(finish).textContent).toBe('');
    expect(finish.querySelector('[data-address-locked]')).toBeNull();
    expect(open(finish).getAttribute('href')).toBe(KASSE_URL);
    expect(setupNow(finish).getAttribute('href')).toBe(WIZARD_URL);
    expect(norm(finish.querySelector('[data-setup-now] p')?.textContent)).toContain('ein paar Sekunden');
    expect(asked(mock)).toBe(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('speaks English as well', async () => {
    stub([address('waiting')]);
    const finish = await show(true, 'en');
    expect(heading(finish)).toBe('Vereinskasse is running.');
    expect(norm(finish.querySelector('[data-address-locked]')?.textContent)).toBe('The page is still being set up, this takes up to 5 minutes.');
  });
});
