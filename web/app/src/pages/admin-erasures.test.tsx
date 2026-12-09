import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { ERASURES_PATH, retainedIds } from '@/lib/erasures';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

const API = '/api/v1/erasures';
const PROTOCOL = {
  open: [
    {
      id: 'e-1',
      target_type: 'account',
      target_id: 'acc-7',
      reason: 'request',
      created_at: '2026-11-04T08:00:00Z',
      parts: [
        { part: 'chat', state: 'failing', attempts: 3, last_error: 'status_5xx', next_attempt_at: '2026-11-04T09:00:00Z' },
        { part: 'kalender', state: 'waiting', attempts: 0, last_error: null, next_attempt_at: '2026-11-04T08:00:00Z' },
        { part: 'core', state: 'due', attempts: 0, last_error: null, next_attempt_at: '2026-11-04T08:00:00Z' },
      ],
    },
  ],
  open_total: 1,
  history: [
    { seq: 12, action: 'erasure.part', at: '2026-11-04T08:00:01Z', target: { type: 'account', id: 'acc-7' }, details: { part: 'imkerei', result: 'erased', retained: 'medicine_record_holds,stock_book' } },
    { seq: 11, action: 'erasure.start', at: '2026-11-04T08:00:00Z', target: { type: 'account', id: 'acc-7' }, details: { reason: 'request', modules: '3' } },
    { seq: 10, action: 'erasure.retry', at: '2026-11-04T07:00:00Z', target: null, details: { parts: '2' } },
  ],
};

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${container.textContent}`);
  return b as HTMLElement;
}
const main = (c: HTMLElement) => c.querySelector('main')!;

describe('erasure protocol page', () => {
  it('shows the open parts with their state and the history with the retained ids', async () => {
    stubApi({ rights: rightsOnly('core.accounts.manage'), routes: { [`GET ${API}`]: () => jsonResponse(PROTOCOL) } });
    const app = await renderApp({ path: ERASURES_PATH });
    await flush();
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Löschprotokoll');
    const card = main(app.container).querySelector('[data-erasure="e-1"]')!;
    expect(card.querySelector('h3')?.textContent).toBe('Zugang acc-7');
    expect(card.textContent).toContain('auf Antrag');
    expect(card.querySelector('[data-part="chat"]')?.textContent).toContain('gescheitert (Fehler im Modul), 3 Versuche');
    expect(card.querySelector('[data-part="kalender"]')?.textContent).toContain('wartet auf das entfernte Modul');
    expect(card.querySelector('[data-part="core"]')?.textContent).toContain('Kern');
    expect(main(app.container).textContent).toContain('Zu den Modulen');
    const retained = main(app.container).querySelector('[data-retained]');
    expect(retained?.textContent).toBe('Gesetzlich aufbewahrt: medicine_record_holds, stock_book');
    expect(main(app.container).textContent).toContain('Löschung begonnen (auf Antrag), 3 Module');
    expect(main(app.container).textContent).toContain('Erneut versucht: 2 Teile');
  });

  it('retries, then reloads; a second retry within a minute shows the notice', async () => {
    let retries = 0;
    const mock = stubApi({
      rights: rightsOnly('core.accounts.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(PROTOCOL),
        [`POST ${API}/retry`]: () => (++retries === 1 ? jsonResponse({ parts: 2 }) : jsonResponse({ error: 'too_soon' }, 429)),
      },
    });
    const app = await renderApp({ path: ERASURES_PATH });
    await flush();
    await flush();
    await click(button(main(app.container), 'Jetzt erneut versuchen'));
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === `POST ${API}/retry`)).toHaveLength(1);
    expect(calls(mock).filter((c) => c.startsWith(`GET ${API}`))).toHaveLength(2);
    expect(main(app.container).querySelector('[aria-live="polite"]')?.textContent).toBe('2 offene Teile werden jetzt versucht.');

    await click(button(main(app.container), 'Jetzt erneut versuchen'));
    await flush();
    expect(main(app.container).querySelector('[aria-live="assertive"]')?.textContent).toContain('Warte eine Minute');
  });

  it('says when nothing is open', async () => {
    stubApi({ rights: rightsOnly('core.accounts.manage'), routes: { [`GET ${API}`]: () => jsonResponse({ open: [], open_total: 0, history: [] }) } });
    const app = await renderApp({ path: ERASURES_PATH });
    await flush();
    await flush();
    expect(main(app.container).textContent).toContain('Keine offenen Löschungen');
    expect(main(app.container).textContent).toContain('Noch keine Einträge');
  });

  it('is forbidden without core.accounts.manage', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read', 'core.privacy.manage') });
    const app = await renderApp({ path: ERASURES_PATH });
    await flush();
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  it('is a tile on the start page of the administration with core.accounts.manage', async () => {
    stubApi({ rights: rightsOnly('core.accounts.manage') });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await flush();
    expect(main(app.container).querySelector(`a[href="${ERASURES_PATH}"]`)?.textContent).toContain('Löschungen');
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      stubApi({ rights: rightsOnly('core.accounts.manage'), routes: { [`GET ${API}`]: () => jsonResponse(PROTOCOL) } });
      await renderApp({
        path: ERASURES_PATH,
        settings: { scheme: 'system', language },
        i18nOptions: {
          fallbackLng: false,
          parseMissingKeyHandler: (key: string) => {
            missing.push(key);
            return key;
          },
        },
      });
      await flush();
      await flush();
      expect(missing).toEqual([]);
    });
  }
});

describe('retainedIds', () => {
  it('joins retained and its continuations', () => {
    expect(retainedIds({ retained: '' })).toEqual([]);
    expect(retainedIds({ retained: 'a,b', retained_2: 'c', part: 'x' })).toEqual(['a', 'b', 'c']);
  });
});
