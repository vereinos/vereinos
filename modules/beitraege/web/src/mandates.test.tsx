import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HOLDER_NAME_MAX } from './lib/limits';
import { fillCollect, IBAN, IBAN2 } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_COLLECT, RIGHT_READ, RIGHT_SETUP } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');

function dialog(root: ParentNode = document): HTMLElement {
  const d = root.querySelector<HTMLElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function collector(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_COLLECT];
  fillCollect(server);
  return server;
}

/** Adds a member in a member list of the open dialog: search field, then the select, then "Hinzufügen". */
async function addMember(d: HTMLElement, name: string) {
  const select = [...d.querySelectorAll('select')].at(-1)!;
  const option = [...select.options].find((o) => o.textContent?.startsWith(name));
  if (!option) throw new Error(`no option ${name}`);
  await type(select, option.value);
  await click(button(d, 'Hinzufügen'));
}

/** Fills the dialog "Mandat anlegen" with good values for Clara (no member as holder). */
async function fillCreate(d: HTMLElement, iban = IBAN2) {
  await click(d.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1]!);
  await type(field(d, 'Name des Kontoinhabers'), 'Clara Ceder');
  await type(field(d, 'IBAN'), iban);
  await type(field(d, 'Unterschrieben am'), '2026-11-20');
  await addMember(d, 'Clara Ceder');
}

describe('mandates list', () => {
  for (const wide of [false, true]) {
    it(`shows the active mandates with masked IBAN only, all with the filter (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = collector();
      const app = await renderApp({ path: '/mandates' });
      await until(() => app.text().includes('TSV-1'));
      const text = plain(app.text());
      expect(text).toContain('DE89 •••• 3000');
      expect(text).toContain('Anna Ahorn');
      expect(text).toContain('gültig bis 30.11.2029');
      expect(text).not.toContain('TSV-0');
      expect(text).not.toContain(IBAN);
      expect(app.container.querySelector('[role="status"]')?.textContent).toBe('1 Mandat');
      await type(field(app.container, 'Zeigen'), 'all');
      await until(() => app.text().includes('TSV-0'));
      expect(plain(app.text())).toContain('beendet am 01.02.2026');
      expect(app.path()).toBe('/mandates?status=all');
      expect(server.callsTo('POST', /iban/)).toHaveLength(0);
    });
  }

  it('shows the day of signature in the table only from 1024 px, in the cards always', async () => {
    setWide(true);
    collector();
    let app = await renderApp({ path: '/mandates' });
    await until(() => app.text().includes('TSV-1'));
    const head = [...app.container.querySelectorAll('th')].find((e) => e.textContent === 'Unterschrieben')!;
    expect(head.className.split(' ')).toEqual(expect.arrayContaining(['hidden', 'lg:table-cell']));
    const column = [...head.parentElement!.children].indexOf(head);
    const cell = app.container.querySelector('tbody tr')!.children[column]!;
    expect(cell.textContent).toBe('01.10.2026');
    expect(cell.className.split(' ')).toEqual(expect.arrayContaining(['hidden', 'lg:table-cell']));
    expect([...app.container.querySelectorAll('th, td')].filter((e) => e.className.includes('hidden'))).toHaveLength(2);

    setWide(false);
    app = await renderApp({ path: '/mandates' });
    await until(() => app.container.querySelector('dl') !== null);
    const term = [...app.container.querySelectorAll('dt')].find((e) => e.textContent === 'Unterschrieben')!;
    expect(term).toBeDefined();
    expect(term.className).not.toContain('hidden');
    expect(term.nextElementSibling!.className).not.toContain('hidden');
  });

  it('says that the prefix is missing, with the way to step 4 of the wizard', async () => {
    const server = collector();
    server.rights.push(RIGHT_SETUP);
    server.settings.mandate_prefix = null;
    const app = await renderApp({ path: '/mandates' });
    await until(() => app.text().includes('Kürzel der Mandatsreferenz'));
    expect(app.container.querySelector('a[href="/einrichten?step=4"]')?.textContent).toBe('Kürzel festlegen');
    expect(app.container.querySelector('a[href$="/hilfe/beitraege#einrichtung"]')).toBeNull();
  });

  it('without beitraege.einrichten names the role and links the help on the setup instead of the wizard', async () => {
    const server = collector();
    server.settings.mandate_prefix = null;
    const app = await renderApp({ path: '/mandates' });
    await until(() => app.text().includes('Kürzel der Mandatsreferenz'));
    await until(() => app.container.querySelector('a[href="https://verein.example/hilfe/beitraege#einrichtung"]') !== null);
    expect(plain(app.text())).toContain('Bitte jemanden mit dem Recht „Beiträge einrichten“, das nachzuholen, meist die Kassenwartin oder den Kassenwart.');
    expect(app.container.querySelector('a[href^="/einrichten"]')).toBeNull();
  });
});

describe('create a mandate', () => {
  it('keeps wrong input at the field and sends nothing', async () => {
    const server = collector();
    server.members = Array.from({ length: 21 }, (_, i) => ({ member: `m-${i}`, given_name: 'Mitglied', family_name: `Nr${String(i).padStart(2, '0')}`, member_number: null }));
    const app = await renderApp({ path: '/mandates' });
    await until(() => !!queryButton(app.container, 'Mandat anlegen'));
    await click(button(app.container, 'Mandat anlegen'));
    const d = dialog(app.container);
    await click(d.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1]!);
    await type(field(d, 'Name des Kontoinhabers'), 'x'.repeat(HOLDER_NAME_MAX + 1));
    await type(field(d, 'IBAN'), 'DE89370400440532013001');
    await type(field(d, 'Unterschrieben am'), '2026-11-24');
    await submit(d, 'Anlegen');
    const text = plain(d.textContent ?? '');
    expect(text).toContain(`Gib einen Namen mit 1 bis ${HOLDER_NAME_MAX} Zeichen ein.`);
    expect(text).toContain('Diese IBAN stimmt nicht.');
    expect(text).toContain('Wähle einen Tag vom 01.01.2000 bis 23.11.2026.');
    expect(text).toContain('Wähle 1 bis 20 Mitglieder.');
    expect(document.activeElement).toBe(field(d, 'Name des Kontoinhabers'));
    expect(field(d, 'IBAN').getAttribute('aria-invalid')).toBe('true');

    // 21 members are one too many.
    await type(field(d, 'Name des Kontoinhabers'), 'Clara Ceder');
    await type(field(d, 'IBAN'), IBAN2);
    await type(field(d, 'Unterschrieben am'), '2026-11-23');
    for (let i = 0; i < 21; i++) await addMember(d, `Mitglied Nr${String(i).padStart(2, '0')}`);
    await submit(d, 'Anlegen');
    expect(plain(d.textContent ?? '')).toContain('Wähle 1 bis 20 Mitglieder.');
    expect(plain(d.textContent ?? '')).not.toContain('Diese IBAN stimmt nicht.');
    expect(server.callsTo('POST', '/api/mandates')).toHaveLength(0);
  });

  it('sends a good mandate once, in groups of four on the screen, and opens it', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandates' });
    await until(() => !!queryButton(app.container, 'Mandat anlegen'));
    await click(button(app.container, 'Mandat anlegen'));
    const d = dialog(app.container);
    await fillCreate(d, 'de02 1203 0000 0000 2020 51');
    field(d, 'IBAN').dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
    await flush();
    expect(field(d, 'IBAN').value).toBe('DE02 1203 0000 0000 2020 51');
    const send = button(d.querySelector('form')!, 'Anlegen');
    await act(async () => {
      send.click();
      send.click();
    });
    await until(() => app.path().startsWith('/mandate?id='));
    const calls = server.callsTo('POST', '/api/mandates');
    expect(calls).toHaveLength(1);
    expect(calls[0]!.body).toEqual({ holder_name: 'Clara Ceder', holder_member: null, iban: IBAN2, signed_on: '2026-11-20', members: ['m-clara'] });
    await until(() => app.text().includes('Mandat TSV-3'));
    expect(app.text()).toContain('Das Mandat ist angelegt.');
  });

  it('asks on iban_exists naming the mandate; "Trotzdem anlegen" sends the same with allow_duplicate, "Abbrechen" nothing', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandates' });
    await until(() => !!queryButton(app.container, 'Mandat anlegen'));
    await click(button(app.container, 'Mandat anlegen'));
    await fillCreate(dialog(app.container), IBAN);
    await submit(dialog(app.container), 'Anlegen');
    await until(() => (dialog(app.container).textContent ?? '').includes('TSV-1'));
    expect(dialog(app.container).textContent).toContain('Diese IBAN steht schon beim Mandat TSV-1.');
    await click(button(dialog(app.container), 'Abbrechen'));
    expect(server.callsTo('POST', '/api/mandates')).toHaveLength(1);
    // Back at the form, with what was typed.
    await submit(dialog(app.container), 'Anlegen');
    await until(() => !!queryButton(dialog(app.container), 'Trotzdem anlegen'));
    await click(button(dialog(app.container), 'Trotzdem anlegen'));
    await until(() => app.path().startsWith('/mandate?id='));
    const calls = server.callsTo('POST', '/api/mandates');
    expect(calls).toHaveLength(3);
    expect(calls[2]!.body).toEqual({ ...(calls[1]!.body as object), allow_duplicate: true });
  });

  it('names a missing prefix with the way to the wizard', async () => {
    const server = collector();
    server.rights.push(RIGHT_SETUP);
    const app = await renderApp({ path: '/mandates' });
    await until(() => !!queryButton(app.container, 'Mandat anlegen'));
    server.settings.mandate_prefix = null;
    await click(button(app.container, 'Mandat anlegen'));
    await fillCreate(dialog(app.container));
    await submit(dialog(app.container), 'Anlegen');
    await until(() => (dialog(app.container).textContent ?? '').includes('Kürzel'));
    expect(dialog(app.container).querySelector('a[href="/einrichten?step=4"]')).not.toBeNull();
  });
});

describe('mandate page', () => {
  it('shows head, payers by name and pre-notifications', async () => {
    collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => app.text().includes('Vorabankündigungen') && app.text().includes('fällig'));
    const text = plain(app.text());
    expect(app.container.querySelector('h1')?.textContent).toBe('Mandat TSV-1');
    expect(text).toContain('IBANDE89 •••• 3000');
    expect(text).toContain('Anna AhornBernd Birke');
    expect(text).toContain('fällig 31.01.2027');
    expect(text).toContain('120,00 €');
  });

  it('shows the IBAN only after the yes, only in the dialog, and forgets it on closing', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'IBAN anzeigen'));
    await click(button(app.container, 'IBAN anzeigen'));
    expect(dialog(app.container).textContent).toContain('protokolliert');
    expect(server.callsTo('POST', /\/iban$/)).toHaveLength(0);
    await click(button(dialog(app.container), 'Anzeigen'));
    await until(() => (dialog(app.container).textContent ?? '').includes('DE89 3704 0044 0532 0130 00'));
    expect(server.callsTo('POST', '/api/mandates/mandate-1/iban')).toHaveLength(1);
    await click(button(dialog(app.container), 'Schließen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    const html = document.body.innerHTML.replace(/\s/g, '');
    expect(html).not.toContain(IBAN);
    expect(JSON.stringify(app.client.getQueryCache().getAll().map((q) => q.state.data))).not.toContain(IBAN);
    expect(JSON.stringify(app.client.getMutationCache().getAll().map((m) => m.state.data))).not.toContain(IBAN);
  });

  it('changes name and IBAN with a summary first', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Ändern'));
    await click(button(app.container, 'Ändern'));
    let d = dialog(app.container);
    await submit(d, 'Weiter');
    expect(d.textContent).toContain('Du hast nichts geändert.');
    await type(field(d, 'Name des Kontoinhabers'), 'Anna Ahorn-Birke');
    await type(field(d, 'Neue IBAN'), IBAN2);
    await submit(d, 'Weiter');
    d = dialog(app.container);
    expect(plain(d.textContent ?? '')).toContain('Mandat TSV-1 ändern? Kontoinhaber: Anna Ahorn wird Anna Ahorn-Birke. Neue IBAN DE02 •••• 2051');
    expect(server.callsTo('PATCH', /mandates/)).toHaveLength(0);
    await click(button(d, 'Ändern'));
    await until(() => app.text().includes('Das Mandat ist geändert.'));
    expect(server.callsTo('PATCH', '/api/mandates/mandate-1').map((c) => c.body)).toEqual([{ holder_name: 'Anna Ahorn-Birke', iban: IBAN2 }]);
    await until(() => app.text().includes('DE02 •••• 2051'));
    expect(app.text()).toContain('Die Änderung meldet der nächste Einzug an die Bank.');
  });

  it('warns that an empty list of payers ends the mandate', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Zahler ändern'));
    await click(button(app.container, 'Zahler ändern'));
    const d = dialog(app.container);
    await click(button(d, 'Anna Ahorn entfernen'));
    await click(button(d, 'Bernd Birke entfernen'));
    await submit(d, 'Weiter');
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Ohne Mitglied endet das Mandat TSV-1 heute.');
    await click(button(dialog(app.container), 'Mandat beenden'));
    await until(() => app.text().includes('weil es für niemanden mehr zahlt'));
    expect(server.callsTo('PUT', '/api/mandates/mandate-1/payers').map((c) => c.body)).toEqual([{ members: [] }]);
    await until(() => app.text().includes('widerrufen'));
    expect(queryButton(app.container, 'Zahler ändern')).toBeUndefined();
  });

  it('changes the payers with their names in the question', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Zahler ändern'));
    await click(button(app.container, 'Zahler ändern'));
    const d = dialog(app.container);
    await addMember(d, 'Clara Ceder');
    await submit(d, 'Weiter');
    expect(plain(dialog(app.container).textContent ?? '')).toContain('zahlen künftig 3 Mitglieder: Anna Ahorn, Bernd Birke, Clara Ceder.');
    await click(button(dialog(app.container), 'Speichern'));
    await until(() => server.callsTo('PUT', /payers/).length === 1);
    expect(server.callsTo('PUT', /payers/)[0]!.body).toEqual({ members: ['m-anna', 'm-bernd', 'm-clara'] });
  });

  it('revokes only on a day from the signature to today', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Widerrufen'));
    await click(button(app.container, 'Widerrufen'));
    const d = dialog(app.container);
    expect(field(d, 'Widerrufen am').value).toBe('2026-11-23');
    for (const bad of ['2026-09-30', '2026-11-24']) {
      await type(field(d, 'Widerrufen am'), bad);
      await submit(d, 'Weiter');
      expect(plain(d.textContent ?? '')).toContain('Wähle einen Tag vom 01.10.2026 bis 23.11.2026.');
    }
    await type(field(d, 'Widerrufen am'), '2026-11-01');
    await submit(d, 'Weiter');
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Mandat TSV-1 zum 01.11.2026 widerrufen?');
    await click(button(dialog(app.container), 'Widerrufen'));
    await until(() => app.text().includes('Das Mandat ist widerrufen.'));
    expect(server.callsTo('POST', '/api/mandates/mandate-1/revoke').map((c) => c.body)).toEqual([{ on: '2026-11-01' }]);
  });

  it('after 409 mandate_ended loads anew and shows the mandate as ended', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Widerrufen'));
    server.end(server.mandates[0]!, '2026-11-22');
    await click(button(app.container, 'Widerrufen'));
    await submit(dialog(app.container), 'Weiter');
    await click(button(dialog(app.container), 'Widerrufen'));
    await until(() => app.text().includes('inzwischen beendet'));
    await until(() => !queryButton(app.container, 'Widerrufen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(plain(app.text())).toContain('Beendet am22.11.2026');
    expect(app.container.querySelector('[role="status"]')?.textContent).toContain('inzwischen beendet');
  });
});

describe('pages to print', () => {
  let opened: { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void } | null;
  let urls: string[];
  let revoked: string[];
  let blobs: Blob[];
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    urls = [];
    revoked = [];
    blobs = [];
    opened = { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() };
    vi.stubGlobal('open', vi.fn(() => opened));
    URL.createObjectURL = vi.fn((b: Blob) => {
      blobs.push(b);
      const u = `blob:https://beitraege.example/${urls.length}`;
      urls.push(u);
      return u;
    });
    URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('posts {lang}, opens the page in a window without opener and frees the URL once loaded', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Formular drucken'));
    await type(field(app.container, 'Sprache des Ausdrucks'), 'en');
    await click(button(app.container, 'Formular drucken'));
    await until(() => urls.length === 1);
    expect(window.open).toHaveBeenCalledWith('', '_blank');
    expect(opened!.opener).toBeNull();
    expect(server.callsTo('POST', '/api/mandates/mandate-1/form').map((c) => c.body)).toEqual([{ lang: 'en' }]);
    expect(opened!.location.href).toBe(urls[0]);
    expect(blobs[0]!.type).toBe('text/html;charset=utf-8');
    expect(await blobs[0]!.text()).toContain('form en');
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([urls[0]]);

    await click(button(app.container, 'Auskunft für Kontoinhaber'));
    await until(() => urls.length === 2);
    expect(server.callsTo('POST', '/api/mandates/mandate-1/holder-report').map((c) => c.body)).toEqual([{ lang: 'en' }]);
  });

  it('closes the window and names a missing creditor with the link to step 3', async () => {
    const server = collector();
    server.rights.push(RIGHT_SETUP);
    server.settings.creditor = null;
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Formular drucken'));
    await click(button(app.container, 'Formular drucken'));
    await until(() => app.text().includes('Angaben zum Gläubiger'));
    expect(opened!.close).toHaveBeenCalled();
    expect(urls).toEqual([]);
    const status = app.container.querySelector('[role="status"]')!;
    expect(status.querySelector('a[href="/einrichten?step=3"]')?.textContent).toBe('Gläubiger eintragen');
  });

  it('without beitraege.einrichten says whom to ask', async () => {
    const server = collector();
    server.settings.creditor = null;
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Formular drucken'));
    await click(button(app.container, 'Formular drucken'));
    await until(() => app.text().includes('Angaben zum Gläubiger'));
    expect(app.text()).toContain('Bitte jemanden mit dem Recht „Beiträge einrichten“');
    expect(app.text()).toContain('meist die Kassenwartin oder den Kassenwart');
    expect(app.container.querySelector('a[href^="/einrichten"]')).toBeNull();
    const status = app.container.querySelector('[role="status"]')!;
    expect(status.querySelector('a[href="https://verein.example/hilfe/beitraege#einrichtung"]')?.getAttribute('target')).toBe('_blank');
  });

  it('a window the user closed while the page loaded is no error and no "pop-up blocked"', async () => {
    const server = collector();
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Formular drucken'));
    server.hold = new Promise<void>((resolve) => {
      opened!.closed = true;
      resolve();
    });
    await click(button(app.container, 'Formular drucken'));
    await until(() => server.callsTo('POST', '/api/mandates/mandate-1/form').length === 1);
    await until(() => !button(app.container, 'Formular drucken').hasAttribute('disabled'));
    expect(urls).toEqual([]);
    expect(app.text()).not.toContain('Pop-ups');
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('says so when the browser blocks the window, and asks the server nothing', async () => {
    const server = collector();
    vi.stubGlobal('open', vi.fn(() => null));
    const app = await renderApp({ path: '/mandate?id=mandate-1' });
    await until(() => !!queryButton(app.container, 'Formular drucken'));
    await click(button(app.container, 'Formular drucken'));
    await until(() => app.text().includes('Pop-ups'));
    await click(button(app.container, 'Auskunft für Kontoinhaber'));
    expect(urls).toEqual([]);
    expect(server.callsTo('POST', '/api/mandates/mandate-1/form')).toEqual([]);
    expect(server.callsTo('POST', '/api/mandates/mandate-1/holder-report')).toEqual([]);
  });
});
