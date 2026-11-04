import { describe, expect, it, vi } from 'vitest';
import { LANGUAGES } from '@/i18n';
import { RECORDS_PATH, downloadUrl, recordsLang } from '@/lib/records';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

const API = '/api/v1/privacy/records';
const text = (s: string) => ({ de: `${s} (de)`, en: `${s} (en)` });
const record = (id: string, purpose: string) => ({
  id,
  storage: id,
  purpose: text(purpose),
  data_categories: text('Datenarten'),
  data_subjects: text('Mitglieder'),
  legal_basis: text('Art. 6'),
  retention: text('Frist'),
  retention_days: null,
  recipients: text('Niemand'),
});
const REGISTER = {
  generated_at: '2026-11-04T09:30:00Z',
  lang: 'de',
  controller: { club_name: 'Imkerverein Musterstadt' },
  core: { contract: 'vos-records.v1', module: 'core', records: [record('members', 'Mitgliederverwaltung'), record('backups', 'Wiederherstellung')] },
  modules: [
    { id: 'chat', name: 'Chat', status: 'unreachable', records: [] },
    { id: 'imkerei', name: 'Imkerei', status: 'ok', records: [record('stock_book', 'Bestandsbuch')] },
  ],
  toms: [{ de: 'Verschlüsselte Übertragung', en: 'Encrypted transfer' }],
};

const main = (c: HTMLElement) => c.querySelector('main')!;

describe('record of processing activities page', () => {
  it('shows the core and the modules, warns about the missing one and links the downloads', async () => {
    const mock = stubApi({ rights: rightsOnly('core.privacy.manage'), routes: { [`GET ${API}`]: () => jsonResponse(REGISTER) } });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    expect(app.container.querySelector('h1')?.textContent).toBe('Verarbeitungsverzeichnis');
    expect(calls(mock)).toContain(`GET ${API}?lang=de`);
    expect(page.querySelector('[data-club]')?.textContent).toBe('Imkerverein Musterstadt');
    expect(page.textContent).toContain('Angaben zum Verantwortlichen ergänzen');

    const core = page.querySelector('[data-module="core"]')!;
    expect(core.querySelector('h2')?.textContent).toBe('Kern');
    expect(core.querySelector('[data-record="members"]')?.textContent).toContain('Mitgliederverwaltung (de)');
    expect(core.querySelector('[data-record="backups"]')).not.toBeNull();
    const imkerei = page.querySelector('[data-module="imkerei"]')!;
    expect(imkerei.querySelector('h2')?.textContent).toBe('Imkerei');
    expect(imkerei.querySelector('[data-record="stock_book"]')?.textContent).toContain('Bestandsbuch (de)');
    expect(page.textContent).not.toContain('(en)');

    const warning = page.querySelector('[data-missing]')!;
    expect(warning.textContent).toContain('1 Modul fehlt im Verzeichnis');
    expect(warning.querySelector('li')?.textContent).toBe('Chat: nicht erreichbar');
    const help = [...warning.querySelectorAll('a')].find((a) => a.textContent?.startsWith('Hilfe bei fehlenden Modulen'));
    expect(help?.getAttribute('href')).toBe('/hilfe/verarbeitungsverzeichnis#fehlende-module');
    // The page names the zone of its time; the downloads are in UTC.
    const zone = new Intl.DateTimeFormat('de', { timeZoneName: 'short' })
      .formatToParts(new Date(REGISTER.generated_at))
      .find((p) => p.type === 'timeZoneName')?.value;
    expect(zone).toBeTruthy();
    expect(page.querySelector('time')?.textContent).toContain(zone);
    expect(page.querySelector('[data-module="chat"]')?.textContent).toContain('Beitrag fehlt (nicht erreichbar)');
    expect(page.textContent).toContain('Verschlüsselte Übertragung');

    const links = [...page.querySelectorAll('a[download]')].map((a) => a.getAttribute('href'));
    expect(links).toEqual([`${API}/download?format=md&lang=de`, `${API}/download?format=json&lang=de`]);
  });

  it('asks in English and links English files on an English page', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: { [`GET ${API}`]: () => jsonResponse({ ...REGISTER, lang: 'en' }) },
    });
    const app = await renderApp({ path: RECORDS_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await flush();
    const page = main(app.container);
    expect(calls(mock)).toContain(`GET ${API}?lang=en`);
    expect(page.querySelector('[data-record="stock_book"]')?.textContent).toContain('Bestandsbuch (en)');
    expect(page.querySelector('[data-missing] li')?.textContent).toBe('Chat: not reachable');
    const links = [...page.querySelectorAll('a[download]')].map((a) => a.getAttribute('href'));
    expect(links).toEqual([`${API}/download?format=md&lang=en`, `${API}/download?format=json&lang=en`]);
  });

  it('has no warning when every module answered, and prints', async () => {
    const print = vi.fn();
    vi.stubGlobal('print', print);
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: { [`GET ${API}`]: () => jsonResponse({ ...REGISTER, modules: [REGISTER.modules[1]] }) },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    expect(main(app.container).querySelector('[data-missing]')).toBeNull();
    const button = [...main(app.container).querySelectorAll('button')].find((b) => b.textContent === 'Drucken');
    await click(button ?? null);
    expect(print).toHaveBeenCalledOnce();
  });

  it('offers to try again when loading fails', async () => {
    let n = 0;
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: { [`GET ${API}`]: () => (++n === 1 ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(REGISTER)) },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    expect(main(app.container).querySelector('[role="alert"]')?.textContent).toBe('Das Verzeichnis ließ sich nicht laden.');
    await click([...main(app.container).querySelectorAll('button')].find((b) => b.textContent === 'Erneut versuchen') ?? null);
    await flush();
    await flush();
    expect(main(app.container).querySelector('[data-club]')?.textContent).toBe('Imkerverein Musterstadt');
  });

  it('is forbidden without core.privacy.manage', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read', 'core.accounts.manage') });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  it('is a tile on the start page of the administration with core.privacy.manage', async () => {
    stubApi({ rights: rightsOnly('core.privacy.manage') });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await flush();
    expect(main(app.container).querySelector(`a[href="${RECORDS_PATH}"]`)?.textContent).toContain('Verarbeitungsverzeichnis');
  });

  for (const language of LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      stubApi({ rights: rightsOnly('core.privacy.manage'), routes: { [`GET ${API}`]: () => jsonResponse(REGISTER) } });
      await renderApp({
        path: RECORDS_PATH,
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

describe('records helpers', () => {
  it('maps page languages to the languages of the register', () => {
    expect(recordsLang('en')).toBe('en');
    expect(recordsLang('de')).toBe('de');
    expect(recordsLang('fr')).toBe('de');
    expect(downloadUrl('json', 'en')).toBe(`${API}/download?format=json&lang=en`);
  });
});
