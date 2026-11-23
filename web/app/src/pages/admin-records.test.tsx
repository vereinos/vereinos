import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { RECORDS_PATH, downloadUrl, missingOf, recordsLang } from '@/lib/records';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

const API = '/api/v1/privacy/records';
const CONTROLLER_API = '/api/v1/privacy/controller';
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
const v2 = (r: ReturnType<typeof record>, categories: string[], transfers: unknown[]) => ({
  ...r,
  recipient_categories: categories,
  third_country_transfers: transfers,
});
const transfer = (country: string, safeguard: string, details: string) => ({
  country,
  recipient: text('Kartendienst'),
  safeguard,
  details: text(details),
});
const REGISTER = {
  generated_at: '2026-11-04T09:30:00Z',
  lang: 'de',
  controller: {
    club_name: 'Imkerverein Musterstadt',
    address: '',
    representation: '',
    contact: '',
    dpo_appointed: null,
    dpo_contact: '',
    missing: ['address', 'representation', 'contact', 'dpo'],
  },
  core: {
    contract: 'vos-records.v2',
    module: 'core',
    toms: [],
    records: [
      v2(record('members', 'Mitgliederverwaltung'), ['internal'], []),
      v2(record('backups', 'Wiederherstellung'), [], [transfer('US', 'adequacy', 'Datenschutzrahmen')]),
    ],
  },
  modules: [
    { id: 'chat', name: 'Chat', status: 'unreachable', toms: [], records: [] },
    { id: 'imkerei', name: 'Imkerei', status: 'ok', contract: 'vos-records.v1', toms: [], records: [record('stock_book', 'Bestandsbuch')] },
    {
      id: 'karte',
      name: 'Karte',
      status: 'ok',
      contract: 'vos-records.v2',
      toms: [text('Karte erst nach Klick')],
      records: [
        v2(
          record('tiles', 'Kartenkacheln'),
          ['internal', 'core', 'processor', 'third_party', 'authority', 'robots'],
          [
            transfer('CH', 'scc', '<b>Klauseln</b>'),
            transfer('GB', 'bcr', 'Konzernregeln'),
            transfer('XK', 'derogation', 'Ausnahme'),
            transfer('ZZ', 'other', 'Unbekannt'),
          ],
        ),
        v2(record('views', 'Aufrufe'), [], []),
      ],
    },
  ],
  toms: [{ de: 'Verschlüsselte Übertragung', en: 'Encrypted transfer' }],
};

const main = (c: HTMLElement) => c.querySelector('main')!;
const button = (root: Element, text: string) => [...root.querySelectorAll('button')].find((b) => b.textContent === text) ?? null;

async function type(el: Element | null, value: string) {
  if (!(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement)) throw new Error('field not found');
  await act(async () => {
    const proto = el instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

describe('record of processing activities page', () => {
  it('lists the kinds of module mail below the purpose, one item per module', async () => {
    const mail = {
      ...v2(record('mail_module', 'Mails von Modulen'), ['core'], []),
      purpose_items: [text('Beiträge: Zahlungserinnerung'), text('Imkerei: keine angemeldete Mailart')],
    };
    const register = { ...REGISTER, core: { ...REGISTER.core, records: [...REGISTER.core.records, mail] } };
    stubApi({ rights: rightsOnly('core.privacy.manage'), routes: { [`GET ${API}`]: () => jsonResponse(register) } });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    const purpose = page.querySelector('[data-record="mail_module"] [data-purpose] dd')!;
    expect(purpose.firstChild?.textContent).toBe('Mails von Modulen (de)');
    const lists = purpose.querySelectorAll('ul');
    expect(lists).toHaveLength(1);
    expect([...lists[0]!.querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Beiträge: Zahlungserinnerung (de)',
      'Imkerei: keine angemeldete Mailart (de)',
    ]);
    // Without items no list.
    expect(page.querySelector('[data-record="members"] [data-purpose] ul')).toBeNull();
  });

  it('shows the core and the modules, warns about the missing one and links the downloads', async () => {
    const mock = stubApi({ rights: rightsOnly('core.privacy.manage'), routes: { [`GET ${API}`]: () => jsonResponse(REGISTER) } });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    expect(app.container.querySelector('h1')?.textContent).toBe('Verarbeitungsverzeichnis');
    expect(calls(mock)).toContain(`GET ${API}?lang=de`);
    expect(page.querySelector('[data-detail="club"]')?.textContent).toBe('Imkerverein Musterstadt');
    const note = page.querySelector('[data-controller-missing]')!;
    expect([...note.querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Anschrift',
      'Vertretung',
      'Kontakt',
      'Ob ein Datenschutzbeauftragter benannt ist',
    ]);
    // Plus while something is missing, pencil once everything is there.
    expect(button(page, 'Angaben ergänzen')?.querySelector('svg.lucide-plus')).not.toBeNull();
    // Missing details are blank lines on paper only.
    expect([...page.querySelectorAll('[data-blank]')].map((b) => b.getAttribute('data-blank'))).toEqual([
      'address',
      'representation',
      'contact',
      'dpo',
    ]);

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
    // The core is in v2: its rows, but neither a note on v1 nor measures of a module.
    expect(core.querySelector('[data-records-v1]')).toBeNull();
    expect(core.querySelector('[data-module-toms]')).toBeNull();
    expect(core.querySelector('[data-record="members"] [data-field="recipientCategories"] li')?.textContent).toBe('Berechtigte Personen im Verein');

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
    expect(main(app.container).querySelector('[data-detail="club"]')?.textContent).toBe('Imkerverein Musterstadt');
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

  for (const language of SOURCE_LANGUAGES) {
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

describe('details of vos-records.v2', () => {
  const field = (root: Element, record: string, name: string) => {
    const el = root.querySelector(`[data-record="${record}"] [data-field="${name}"]`);
    if (!el) throw new Error(`${record}: no field ${name}`);
    return el;
  };
  const transferRows = (el: Element | null) =>
    [...(el?.querySelectorAll('dt, dd') ?? [])].map((n) => n.textContent);

  it('shows categories, transfers and measures of a module in v2, and notes a module in v1', async () => {
    stubApi({ rights: rightsOnly('core.privacy.manage'), routes: { [`GET ${API}`]: () => jsonResponse(REGISTER) } });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    const karte = page.querySelector('[data-module="karte"]')!;
    expect(karte.querySelector('[data-records-v1]')).toBeNull();
    const cats = field(karte, 'tiles', 'recipientCategories');
    expect(cats.querySelector('dt')?.textContent).toBe('Empfängerkategorien');
    expect([...cats.querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Berechtigte Personen im Verein',
      'Kern von VereinOS',
      'Auftragsverarbeiter',
      'Dritte in eigener Verantwortung',
      'Behörden',
      'robots',
    ]);
    // The rows of v2 follow the recipients.
    const labels = [...karte.querySelectorAll('[data-record="tiles"] > dl > div > dt')].map((dt) => dt.textContent);
    expect(labels.slice(4, 7)).toEqual(['Empfänger', 'Empfängerkategorien', 'Drittlandübermittlung']);
    const transfers = field(karte, 'tiles', 'transfers');
    expect(transferRows(transfers.querySelector('[data-transfer="CH"]'))).toEqual([
      'Land',
      'Schweiz',
      'Empfänger',
      'Kartendienst (de)',
      'Garantie',
      'Standardvertragsklauseln (Art. 46 Abs. 2 lit. c DSGVO)',
      'Details',
      '<b>Klauseln</b> (de)',
    ]);
    expect(transfers.querySelector('b')).toBeNull();
    expect(transferRows(transfers.querySelector('[data-transfer="GB"]'))[5]).toBe('Verbindliche interne Datenschutzvorschriften (Art. 47 DSGVO)');
    expect(transferRows(transfers.querySelector('[data-transfer="XK"]'))[5]).toBe('Ausnahme für bestimmte Fälle (Art. 49 DSGVO)');
    // An unknown safeguard stays as it came.
    expect(transferRows(transfers.querySelector('[data-transfer="ZZ"]'))[5]).toBe('other');
    // Empty arrays say so.
    expect(field(karte, 'views', 'recipientCategories').querySelector('dd')?.textContent).toBe('Keine');
    expect(field(karte, 'views', 'transfers').querySelector('dd')?.textContent).toBe('Keine');
    const toms = karte.querySelector('[data-module-toms]')!;
    expect(toms.querySelector('h3')?.textContent).toBe('Maßnahmen des Moduls');
    expect(toms.querySelector('li')?.textContent).toBe('Karte erst nach Klick (de)');
    // The core gives its transfer with the name of the country.
    const core = page.querySelector('[data-module="core"]')!;
    expect(transferRows(field(core, 'backups', 'transfers').querySelector('[data-transfer="US"]')).slice(0, 2)).toEqual(['Land', 'Vereinigte Staaten']);
    expect(transferRows(field(core, 'backups', 'transfers').querySelector('[data-transfer="US"]'))[5]).toBe('Angemessenheitsbeschluss (Art. 45 DSGVO)');

    const imkerei = page.querySelector('[data-module="imkerei"]')!;
    const note = imkerei.querySelector('[data-records-v1]')!;
    expect(note.getAttribute('role')).toBe('note');
    expect(note.textContent).toContain('Angaben fehlen');
    expect(note.className).toContain('bg-surface-container-high');
    expect(note.className).not.toContain('error');
    // The note comes right after the heading.
    expect(imkerei.querySelector('h2')?.nextElementSibling).toBe(note);
    expect(imkerei.querySelector('[data-field]')).toBeNull();
    expect(imkerei.querySelector('[data-module-toms]')).toBeNull();
    // Everything shows in print too.
    for (const el of [note, cats, transfers, toms]) expect(el.closest('.print\\:hidden')).toBeNull();
  });

  it('says when a module in v2 has no measures of its own, in English', async () => {
    const karte = { ...REGISTER.modules[2], toms: [] };
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: { [`GET ${API}`]: () => jsonResponse({ ...REGISTER, lang: 'en', modules: [karte] }) },
    });
    const app = await renderApp({ path: RECORDS_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await flush();
    const page = main(app.container);
    expect(page.querySelector('[data-module-toms] p')?.textContent).toBe('None of its own; the technical and organisational measures of the core apply.');
    const transfers = page.querySelector('[data-record="tiles"] [data-field="transfers"]')!;
    expect(transfers.querySelector('dt')?.textContent).toBe('Transfers to third countries');
    expect(transferRows(transfers.querySelector('[data-transfer="CH"]')).slice(0, 2)).toEqual(['Country', 'Switzerland']);
    expect(page.querySelector('[data-record="views"] [data-field="transfers"] dd')?.textContent).toBe('None');
  });
});

describe('details of the controller', () => {
  it('saves the details from the dialog, shows them and drops the note', async () => {
    let stored = REGISTER.controller;
    const puts: unknown[] = [];
    const mock = stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse({ ...REGISTER, controller: stored }),
        [`PUT ${CONTROLLER_API}`]: (init) => {
          const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
          puts.push(body);
          const saved = { ...body, address: String(body.address).trim() };
          stored = { ...stored, ...saved, missing: [] };
          return jsonResponse(saved);
        },
      },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    const open = button(page, 'Angaben ergänzen');
    // A real click focuses the button; jsdom's does not.
    open?.focus();
    await click(open);
    const dialog = page.querySelector('dialog')!;
    expect(dialog.open).toBe(true);
    expect(dialog.querySelector(`a[href="/verwaltung/verein"]`)).not.toBeNull();
    await type(dialog.querySelector('textarea[name="address"]'), ' Lindenweg 1\n09111 Chemnitz ');
    await type(dialog.querySelector('textarea[name="representation"]'), 'Erika Muster (Vorsitzende)');
    await type(dialog.querySelector('input[name="contact"]'), 'vorstand@example.org');
    const [appointed] = [...dialog.querySelectorAll<HTMLInputElement>('input[name="dpo_appointed"]')];
    await click(appointed ?? null);

    // Designated without a contact: the field says so, nothing is sent.
    await click(button(dialog, 'Speichern'));
    const dpo = dialog.querySelector<HTMLTextAreaElement>('textarea[name="dpo_contact"]')!;
    expect(dpo.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(dpo.getAttribute('aria-describedby')!)?.textContent).toBe('Bitte ausfüllen.');
    expect(puts).toEqual([]);

    await type(dpo, 'Dr. Daten, dsb@example.org');
    await click(button(dialog, 'Speichern'));
    await flush();
    await flush();
    expect(puts).toEqual([
      {
        address: ' Lindenweg 1\n09111 Chemnitz ',
        representation: 'Erika Muster (Vorsitzende)',
        contact: 'vorstand@example.org',
        dpo_appointed: true,
        dpo_contact: 'Dr. Daten, dsb@example.org',
      },
    ]);
    expect(dialog.open).toBe(false);
    expect(page.querySelector('[data-detail="address"]')?.textContent).toBe('Lindenweg 1\n09111 Chemnitz');
    expect(page.querySelector('[data-detail="representation"]')?.textContent).toBe('Erika Muster (Vorsitzende)');
    expect(page.querySelector('[data-detail="contact"]')?.textContent).toBe('vorstand@example.org');
    expect(page.querySelector('[data-detail="dpo"]')?.textContent).toBe('Dr. Daten, dsb@example.org');
    expect(page.querySelector('[data-controller-missing]')).toBeNull();
    expect(page.querySelector('[data-blank]')).toBeNull();
    // Same button, new label: the focus came back to it.
    expect(open?.textContent).toBe('Angaben bearbeiten');
    expect(open?.querySelector('svg.lucide-pencil')).not.toBeNull();
    expect(document.activeElement).toBe(open);
    // The register was loaded anew after saving.
    expect(calls(mock).filter((c) => c.startsWith(`GET ${API}`))).toHaveLength(2);
  });

  it('shows the field errors of the core without the input and keeps the note on cancel', async () => {
    let puts = 0;
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(REGISTER),
        [`PUT ${CONTROLLER_API}`]: () => {
          puts++;
          return jsonResponse({ error: 'invalid', fields: { address: 'too_long', contact: 'invalid_chars' } }, 400);
        },
      },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    await click(button(page, 'Angaben ergänzen'));
    const dialog = page.querySelector('dialog')!;
    await type(dialog.querySelector('textarea[name="address"]'), 'x'.repeat(301));
    await click(button(dialog, 'Speichern'));
    await flush();
    expect(puts).toBe(1);
    const address = dialog.querySelector('textarea[name="address"]')!;
    const contact = dialog.querySelector('input[name="contact"]')!;
    expect(document.getElementById(address.getAttribute('aria-describedby')!)?.textContent).toBe('Der Text ist zu lang. Bitte kürze ihn.');
    expect(document.getElementById(contact.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Der Text enthält Zeichen, die nicht erlaubt sind, etwa unsichtbare Sonderzeichen aus kopiertem Text. Bitte entferne sie oder tippe den Text neu ein.',
    );
    expect(document.activeElement).toBe(address);
    expect(dialog.textContent).toContain('Bitte prüfe die markierten Felder.');

    await click(button(dialog, 'Abbrechen'));
    expect(dialog.open).toBe(false);
    expect(page.querySelector('[data-controller-missing]')).not.toBeNull();
    expect(page.querySelector('[data-detail="address"]')).toBeNull();
  });

  it.each([
    {
      name: 'marks the officer choice for an error about it',
      fields: { dpo_appointed: 'required' },
      marked: true,
      message: 'Bitte prüfe die markierten Felder.',
    },
    {
      name: 'does not point at marked fields for an unknown field',
      fields: { something_new: 'required' },
      marked: false,
      message: 'Die Angaben wurden nicht angenommen. Bitte prüfe deine Eingaben und versuche es erneut.',
    },
  ])('$name', async ({ fields, marked, message }) => {
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(REGISTER),
        [`PUT ${CONTROLLER_API}`]: () => jsonResponse({ error: 'invalid', fields }, 400),
      },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const page = main(app.container);
    await click(button(page, 'Angaben ergänzen'));
    const dialog = page.querySelector('dialog')!;
    await click(button(dialog, 'Speichern'));
    await flush();
    expect(dialog.textContent).toContain(message);
    const radios = [...dialog.querySelectorAll<HTMLInputElement>('input[name="dpo_appointed"]')];
    const fieldset = dialog.querySelector('fieldset')!;
    if (marked) {
      expect(radios.map((r) => r.getAttribute('aria-invalid'))).toEqual(['true', 'true']);
      expect(document.getElementById(fieldset.getAttribute('aria-describedby')!)?.textContent).toBe('Bitte ausfüllen.');
      expect(document.activeElement).toBe(radios[0]);
      // Choosing clears the error.
      await click(radios[1] ?? null);
      expect(radios[0]?.hasAttribute('aria-invalid')).toBe(false);
      expect(fieldset.hasAttribute('aria-describedby')).toBe(false);
    } else {
      expect(dialog.querySelector('[aria-invalid="true"]')).toBeNull();
      expect(fieldset.hasAttribute('aria-describedby')).toBe(false);
    }
  });

  it('shows stored details, keeps their lines and says when no officer is designated', async () => {
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse({
            ...REGISTER,
            controller: {
              ...REGISTER.controller,
              address: 'Lindenweg 1\n09111 Chemnitz',
              representation: 'Erika Muster',
              contact: 'vorstand@example.org',
              dpo_appointed: false,
              missing: [],
            },
          }),
      },
    });
    const app = await renderApp({ path: RECORDS_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await flush();
    const page = main(app.container);
    const address = page.querySelector('[data-detail="address"]')!;
    expect(address.textContent).toBe('Lindenweg 1\n09111 Chemnitz');
    expect(address.className).toContain('whitespace-pre-line');
    expect(page.querySelector('[data-detail="dpo"]')?.textContent).toBe('No data protection officer designated');
    expect(page.querySelector('[data-controller-missing]')).toBeNull();
    await click(button(page, 'Edit details'));
    const dialog = page.querySelector('dialog')!;
    const radios = [...dialog.querySelectorAll<HTMLInputElement>('input[name="dpo_appointed"]')];
    expect(radios.map((r) => r.checked)).toEqual([false, true]);
    expect(dialog.querySelector('textarea[name="dpo_contact"]')).toBeNull();
    expect(dialog.querySelector<HTMLTextAreaElement>('textarea[name="address"]')?.value).toBe('Lindenweg 1\n09111 Chemnitz');
  });

  it('links the club settings when the club has no name', async () => {
    stubApi({
      rights: rightsOnly('core.privacy.manage'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse({ ...REGISTER, controller: { ...REGISTER.controller, club_name: '', missing: ['club_name', ...REGISTER.controller.missing] } }),
      },
    });
    const app = await renderApp({ path: RECORDS_PATH });
    await flush();
    await flush();
    const note = main(app.container).querySelector('[data-controller-missing]')!;
    expect(note.querySelector('li')?.textContent).toBe('Name des Vereins');
    expect(note.querySelector('a[href="/verwaltung/verein"]')).not.toBeNull();
    expect(main(app.container).querySelector('[data-blank="club"]')).not.toBeNull();
  });
});

describe('records helpers', () => {
  it('maps page languages to the languages of the register', () => {
    expect(recordsLang('en')).toBe('en');
    expect(recordsLang('de')).toBe('de');
    expect(recordsLang('fr')).toBe('de');
    expect(downloadUrl('json', 'en')).toBe(`${API}/download?format=json&lang=en`);
  });

  it('names what the head lacks in the order of the core', () => {
    const none = { address: '', representation: '', contact: '', dpoAppointed: null, dpoContact: '' };
    expect(missingOf(' ', none)).toEqual(['club_name', 'address', 'representation', 'contact', 'dpo']);
    expect(missingOf('TSV', { ...none, address: 'a', representation: 'r', contact: 'c', dpoAppointed: false })).toEqual([]);
    expect(missingOf('TSV', { ...none, contact: ' ', dpoAppointed: true, dpoContact: 'd' })).toEqual(['address', 'representation', 'contact']);
  });
});
