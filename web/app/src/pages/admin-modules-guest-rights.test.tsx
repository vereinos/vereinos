import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { newGuestRights, toCatalog } from '@/lib/modules';
import de from '@/locales/de.json';
import en from '@/locales/en.json';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const SHA = 'b'.repeat(64);
const IMAGE = 'codeberg.org/oerm/vereinos-imkerei';

const NAMES = { 'imkerei.helfen': { de: 'Freigegebenen Völkern helfen', en: 'Help with shared hives' } };

const entry = (over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.8',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read', 'core.helpers.read'],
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
  guest_rights: ['imkerei.helfen', 'imkerei.ohne-name'],
  guest_right_names: NAMES,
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

const previous = (guestRights: string[]) => ({
  version: '2026.11.7',
  image: IMAGE,
  egress: false,
  ingress_path: '/',
  permissions: ['core.members.read', 'core.helpers.read'],
  guest_rights: guestRights,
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

describe('guest rights when adding a module', () => {
  it('shows the section "Gäste" with the names of the rights and the text of core.helpers.read', async () => {
    const dialog = await openAdd('de', [entry()]);
    expect(items(dialog.querySelector('[data-permissions]'), 'li')).toEqual([
      'Mitglieder lesen',
      'Helfer der Nutzer sehen: wer mit wem zusammenarbeitet, auch Gäste',
    ]);
    const section = dialog.querySelector('[data-guest-rights]')!;
    expect(section.querySelector('h4')?.textContent).toBe('Gäste');
    expect(section.getAttribute('aria-labelledby')).toBe(section.querySelector('h4')?.id);
    expect(norm(section.querySelector('p')?.textContent)).toBe(
      'Gastgeber können Gästen diese Rechte geben, nur an Dingen, die sie selbst freigeben.',
    );
    // A named right shows its name, one without a name "Another right"; the IDs stand under "Details".
    expect(items(section, '[data-guest-right]')).toEqual(['Freigegebenen Völkern helfen', 'Ein weiteres Recht (unter „Details“)']);
    expect(dialog.querySelector('[data-wizard-ids="rights"]')?.textContent).toContain('imkerei.helfen');
  });

  it('says the same in English', async () => {
    const dialog = await openAdd('en', [entry()]);
    expect(items(dialog.querySelector('[data-permissions]'), 'li')[1]).toBe(
      'See the helpers of its users: who works with whom, guests included',
    );
    const section = dialog.querySelector('[data-guest-rights]')!;
    expect(section.querySelector('h4')?.textContent).toBe('Guests');
    expect(norm(section.querySelector('p')?.textContent)).toBe('Hosts can give guests these rights, only on things they share themselves.');
    expect(items(section, '[data-guest-right]')[0]).toBe('Help with shared hives');
  });

  it('has no section without guest rights, nor from an older core', async () => {
    const older = entry({ id: 'kasse', name: { en: 'Till' } }) as Record<string, unknown>;
    delete older.guest_rights;
    delete older.guest_right_names;
    const dialog = await openAdd('de', [entry({ guest_rights: [], guest_right_names: {} }), older]);
    expect(main().querySelectorAll('[data-catalog]')).toHaveLength(2);
    expect(main().querySelector('[data-guest-rights]')).toBeNull();
    expect(dialog.querySelector('[data-guest-rights]')).toBeNull();
  });
});

describe('guest rights when updating a module', () => {
  it('lists new guest rights one by one under provides', async () => {
    const dialog = await openUpdate(
      'de',
      entry({ installed: true, installed_version: '2026.11.7', update_available: true, consent: ['provides'], previous: previous(['imkerei.ohne-name']) }),
    );
    const change = dialog.querySelector('[data-change="provides"]')!;
    expect(norm(change.textContent)).toContain('Ändert, was es VereinOS anbietet');
    expect(norm(change.textContent)).toContain('Neue Gast-Rechte:');
    expect(norm(change.textContent)).toContain('Gastgeber können Gästen diese Rechte geben');
    expect(items(change, '[data-guest-right]')).toEqual(['Freigegebenen Völkern helfen']);
    const ids = change.querySelector<HTMLDetailsElement>('details[data-guest-right-ids="new"]')!;
    expect(ids.open).toBe(false);
    expect(ids.textContent).toContain('imkerei.helfen');
    // The install section is not part of the update.
    expect(dialog.querySelector('[data-guest-rights]')).toBeNull();
  });

  it('names no guest rights when none are new', async () => {
    const dialog = await openUpdate(
      'en',
      entry({
        installed: true,
        installed_version: '2026.11.7',
        update_available: true,
        consent: ['provides'],
        previous: previous(['imkerei.helfen', 'imkerei.ohne-name']),
      }),
    );
    const change = dialog.querySelector('[data-change="provides"]')!;
    expect(change.querySelector('[data-guest-right]')).toBeNull();
    expect(norm(change.textContent)).not.toContain('New guest rights');
  });
});

describe('guest rights in the catalog', () => {
  it('reads them, takes none from an older core and refuses malformed ones', () => {
    const [m] = toCatalog({ modules: [entry({ installed: true, installed_version: '2026.11.7', previous: previous(['imkerei.helfen']) })] });
    expect(m!.guestRights).toEqual(['imkerei.helfen', 'imkerei.ohne-name']);
    expect(m!.guestRightNames).toEqual(NAMES);
    expect(m!.previous!.guestRights).toEqual(['imkerei.helfen']);
    expect(newGuestRights(m!)).toEqual(['imkerei.ohne-name']);

    const older = entry({ installed: true, installed_version: '2026.11.7', previous: previous([]) }) as Record<string, unknown>;
    delete older.guest_rights;
    delete older.guest_right_names;
    delete (older.previous as Record<string, unknown>).guest_rights;
    const [o] = toCatalog({ modules: [older] });
    expect(o!.guestRights).toEqual([]);
    expect(o!.guestRightNames).toEqual({});
    expect(o!.previous!.guestRights).toEqual([]);

    expect(() => toCatalog({ modules: [entry({ guest_rights: 'imkerei.helfen' })] })).toThrow();
    expect(() => toCatalog({ modules: [entry({ guest_right_names: { 'imkerei.helfen': 'x' } })] })).toThrow();
  });

  it('has every text in de and en', () => {
    for (const l of [de, en]) {
      expect(l.modules.permissions.core_helpers_read).toBeTruthy();
      expect(l.modules.guestRights.title).toBeTruthy();
      expect(l.modules.guestRights.intro).toBeTruthy();
      expect(l.modules.update.guestRights).toBeTruthy();
    }
  });
});
