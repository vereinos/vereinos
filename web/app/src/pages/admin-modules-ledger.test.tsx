import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { ledgerChanges, toCatalog } from '@/lib/modules';
import de from '@/locales/de.json';
import en from '@/locales/en.json';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const SHA = 'b'.repeat(64);
const IMAGE = 'codeberg.org/oerm/vereinos-imkerei';

const SALE = { kind: 'honey.sale', name: { de: 'Honigverkauf', en: 'Honey sale' }, personal: false };
const SPONSOR = { kind: 'sponsorship.hive', name: { de: 'Volkspatenschaft', en: 'Hive sponsorship' }, personal: true };
const FEE = { kind: 'fees.collection', name: { de: 'Beitragseinzug', en: 'Fee collection' }, personal: false };

const entry = (over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.8',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: SHA,
  installed_version: '',
  update_available: false,
  consent: [],
  image: IMAGE,
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
  guest_rights: [],
  guest_right_names: {},
  ledger: [SALE, SPONSOR],
  ...over,
});

const INSTALLED = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.7',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
  update: '',
};

const previous = (ledger: unknown[]) => ({
  version: '2026.11.7',
  image: IMAGE,
  egress: false,
  ingress_path: '/',
  permissions: ['core.members.read'],
  guest_rights: [],
  ledger,
});

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);
/** The texts of the innermost elements of el, separated by spaces, as they show on separate lines. */
const leaves = (el: Element) =>
  norm(
    [el, ...el.querySelectorAll('*')]
      .filter((e) => e.children.length === 0)
      .map((e) => e.textContent)
      .join(' '),
  );
const items = (el: Element | null | undefined, sel: string) => [...(el?.querySelectorAll(sel) ?? [])].map(leaves);

async function openAdd(language: 'de' | 'en', modules: unknown[]) {
  stubApi({
    routes: {
      [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [] }),
      [JOBS]: () => jsonResponse({ jobs: [] }),
      [CATALOG]: () => jsonResponse({ modules }),
    },
  });
  await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language } });
  await flush();
  await click(main().querySelector('[data-add]'));
  await flush();
  return openDialog()!;
}

async function openUpdate(language: 'de' | 'en', offer: unknown) {
  stubApi({
    routes: {
      [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] }),
      [JOBS]: () => jsonResponse({ jobs: [] }),
      [CATALOG]: () => jsonResponse({ modules: [offer] }),
    },
  });
  await renderApp({ path: PATH, settings: { scheme: 'system', language } });
  await flush();
  await click(main().querySelector('article[data-module="imkerei"] [data-update]'));
  await flush();
  return openDialog()!;
}

describe('booking suggestions when adding a module', () => {
  it('shows the section with the names of the kinds, the kinds and what personal means', async () => {
    const dialog = await openAdd('de', [entry()]);
    const section = dialog.querySelector('[data-ledger]')!;
    expect(section.querySelector('h4')?.textContent).toBe('Buchungsvorschläge für die Kasse');
    expect(section.getAttribute('aria-labelledby')).toBe(section.querySelector('h4')?.id);
    const intro = norm(section.querySelector('p')?.textContent);
    expect(intro).toMatch(/^Imkerei bietet der Vereinskasse Buchungsvorschläge/);
    expect(intro).toContain('ohne Namen und Kontodaten');
    expect(intro).toContain('Prüfprotokoll');
    expect(items(section, '[data-ledger-kind]')).toEqual([
      'Honigverkauf honey.sale',
      'Volkspatenschaft sponsorship.hive Personenbezogen: bezieht sich auf einzelne Personen. Ohne Namen, aber Beträge einzelner Vorgänge lassen sich ablesen.',
    ]);
    expect(section.querySelectorAll('[data-ledger-personal]')).toHaveLength(1);
    // After the guests, before the button of the first step.
    const install = dialog.querySelector('[data-wizard-next]')!;
    expect(section.compareDocumentPosition(install) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('says the same in English', async () => {
    const dialog = await openAdd('en', [entry()]);
    const section = dialog.querySelector('[data-ledger]')!;
    expect(section.querySelector('h4')?.textContent).toBe('Booking suggestions for the cash book');
    expect(norm(section.querySelector('p')?.textContent)).toMatch(/^Beekeeping offers the club's cash book booking suggestions/);
    expect(items(section, '[data-ledger-kind]')[1]).toContain('Hive sponsorship sponsorship.hive Personal data: refers to individual people.');
  });

  it('has no section without kinds, nor from an older core', async () => {
    const older = entry({ id: 'kasse', name: { en: 'Till' } }) as Record<string, unknown>;
    delete older.ledger;
    const dialog = await openAdd('de', [entry({ ledger: [] }), older]);
    expect(main().querySelectorAll('[data-catalog]')).toHaveLength(2);
    expect(main().querySelector('[data-ledger]')).toBeNull();
    expect(dialog.querySelector('[data-ledger]')).toBeNull();
  });
});

describe('booking suggestions when updating a module', () => {
  const offer = (before: unknown[], ledger: unknown[], language: 'de' | 'en' = 'de') =>
    openUpdate(
      language,
      entry({ installed: true, installed_version: '2026.11.7', update_available: true, consent: ['provides'], ledger, previous: previous(before) }),
    );

  it('lists new kinds and kinds that become personal under provides, not unchanged or dropped ones', async () => {
    const dialog = await offer([{ ...SPONSOR, personal: false }, FEE, SALE], [SALE, SPONSOR, { ...FEE, kind: 'fees.return' }]);
    const change = dialog.querySelector('[data-change="provides"]')!;
    expect(norm(change.textContent)).toContain('Buchungsvorschläge für die Kasse).');
    expect(norm(change.textContent)).toContain('Neue oder neu personenbezogene Buchungsvorschläge für die Kasse:');
    expect(items(change, '[data-ledger-kind]').map((i) => i.split(' ')[1])).toEqual(['sponsorship.hive', 'fees.return']);
    expect(change.querySelectorAll('[data-ledger-personal]')).toHaveLength(1);
    // The install section is not part of the update.
    expect(dialog.querySelector('[data-ledger]')).toBeNull();
  });

  it('names no kinds when none is new or becomes personal', async () => {
    const dialog = await offer([SALE, SPONSOR, FEE], [{ ...SPONSOR, personal: false }, SALE], 'en');
    const change = dialog.querySelector('[data-change="provides"]')!;
    expect(change.querySelector('[data-ledger-changes]')).toBeNull();
    expect(norm(change.textContent)).toContain('booking suggestions for the cash book).');
  });
});

describe('booking suggestions in the catalog', () => {
  it('reads them, takes none from an older core and refuses malformed ones', () => {
    const [m] = toCatalog({ modules: [entry({ installed: true, installed_version: '2026.11.7', previous: previous([SALE]) })] });
    expect(m!.ledger).toEqual([SALE, SPONSOR]);
    expect(m!.previous!.ledger).toEqual([SALE]);
    expect(ledgerChanges(m!)).toEqual([SPONSOR]);
    expect(ledgerChanges({ ledger: [SALE], previous: null })).toEqual([SALE]);

    const older = entry({ installed: true, installed_version: '2026.11.7', previous: previous([]) }) as Record<string, unknown>;
    delete older.ledger;
    delete (older.previous as Record<string, unknown>).ledger;
    const [o] = toCatalog({ modules: [older] });
    expect(o!.ledger).toEqual([]);
    expect(o!.previous!.ledger).toEqual([]);

    expect(() => toCatalog({ modules: [entry({ ledger: 'honey.sale' })] })).toThrow();
    expect(() => toCatalog({ modules: [entry({ ledger: [{ ...SALE, personal: 'no' }] })] })).toThrow();
    expect(() => toCatalog({ modules: [entry({ ledger: [{ ...SALE, name: 'Honig' }] })] })).toThrow();
  });

  it('has every text in de and en', () => {
    for (const l of [de, en]) {
      expect(l.modules.ledger.title).toBeTruthy();
      expect(l.modules.ledger.intro).toContain('{{module}}');
      expect(l.modules.ledger.personal).toBeTruthy();
      expect(l.modules.update.ledger).toBeTruthy();
    }
  });
});
