import { describe, expect, it } from 'vitest';
import { EXPORT_PATH } from '@/lib/club-export';
import {
  calls,
  click,
  expectForbidden,
  flush,
  jsonResponse,
  renderApp,
  rightsOnly,
  settingsButton,
  stubApi,
} from '@/test/render';

const KINDS = '/api/v1/club-export/kinds';
const RECORDS_RIGHT = 'imkerei.nachweise.drucken';

const calendar = {
  key: 'calendar',
  path: 'calendar',
  columns: ['start', 'end', 'title'],
  preselected: ['start', 'end', 'title'],
  formats: ['xlsx', 'csv', 'json', 'ics'],
  status: false,
  lang: true,
};

const records = {
  key: 'imkerei.medicine_records',
  path: 'imkerei.medicine_records',
  columns: ['entry_type', 'date', 'product', 'supplier', 'administered_by'],
  preselected: ['entry_type', 'date', 'product'],
  formats: ['xlsx', 'csv', 'json'],
  status: false,
  lang: false,
  module: 'imkerei',
  module_name: { de: 'Imkerei', en: 'Beekeeping' },
  name: { de: 'Bestandsbuch (Tierarzneimittel)', en: 'Veterinary medicine record' },
  column_names: {
    entry_type: { de: 'Art', en: 'Entry type' },
    date: { de: 'Datum', en: 'Date' },
    product: { de: 'Mittel', en: 'Product' },
    supplier: { de: 'Lieferant', en: 'Supplier' },
    administered_by: { de: 'Angewendet von', en: 'Administered by' },
  },
  personal: ['supplier', 'administered_by'],
};

/** Stubs the API for an account with rights; GET /kinds answers kinds. */
function stub(rights: string[], kinds: () => Response) {
  return stubApi({
    rights: rightsOnly(...rights),
    routes: { [`GET ${KINDS}`]: kinds, 'GET /api/v1/club-export/wizard': () => jsonResponse(null) },
  });
}

const kindsCalls = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c === `GET ${KINDS}`).length;

async function menuEntries(c: HTMLElement) {
  await click(settingsButton(c));
  const menu = c.querySelector<HTMLElement>('[role="dialog"]')!;
  return [...menu.querySelectorAll('a')].map((a) => a.textContent ?? '');
}

describe('export access', () => {
  it('asks the core nothing for an account with core rights only', async () => {
    for (const rights of [['core.accounts.read'], ['core.members.read'], []]) {
      const mock = stub(rights, () => jsonResponse({ kinds: [calendar], wizard: false }));
      const app = await renderApp({ path: '/verwaltung' });
      await flush();
      await menuEntries(app.container);
      expect(kindsCalls(mock)).toBe(0);
    }
  });

  it('opens route, menu entry and tile with a module right when the core says wizard', async () => {
    const mock = stub([RECORDS_RIGHT], () => jsonResponse({ kinds: [calendar, records], wizard: true }));
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Verwaltung');
    const tiles = [...app.container.querySelectorAll<HTMLAnchorElement>('main ul a')];
    expect(tiles.map((a) => a.getAttribute('href'))).toEqual([EXPORT_PATH]);
    expect([...app.container.querySelectorAll('nav li')].map((li) => li.textContent)).toEqual(['Übersicht']);
    expect(await menuEntries(app.container)).toContain('Verwaltung');
    // Once for the access, not per component.
    expect(kindsCalls(mock)).toBe(1);

    await click(tiles[0]!);
    await flush();
    const kinds = [...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-export-kind"]')].map((i) => i.value);
    expect(kinds).toEqual(['calendar', 'imkerei.medicine_records']);
    const option = app.container.querySelector('input[value="imkerei.medicine_records"]')!.closest('label')!;
    expect(option.textContent).toBe('Bestandsbuch (Tierarzneimittel)Aus dem Modul Imkerei');
  });

  it.each([
    ['wizard: false', () => jsonResponse({ kinds: [calendar], wizard: false })],
    ['an error', () => jsonResponse({ error: 'internal' }, 500)],
    ['an answer without wizard', () => jsonResponse({ kinds: [calendar] })],
  ])('keeps everything closed with a module right and %s', async (_, kinds) => {
    for (const path of [EXPORT_PATH, '/verwaltung']) {
      stub([RECORDS_RIGHT], kinds);
      const app = await renderApp({ path });
      await flush();
      expectForbidden(app.container);
      expect(await menuEntries(app.container)).not.toContain('Verwaltung');
    }
  });
});
