import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { errorOf } from './test/book';
import { forgetCount } from './lib/count';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, unmountAll, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { type Count, RIGHT_READ } from './types';

const previews = (s: FakeServer) => s.callsTo('GET', /\/count\?day=/).map((c) => c.path);
const posts = (s: FakeServer) => s.callsTo('POST', /\/counts$/);

/** The field of the pieces of a denomination in cents. */
function pieces(root: HTMLElement, cents: number): HTMLInputElement {
  const el = root.querySelector<HTMLInputElement>(`#count-${cents}`);
  if (!el) throw new Error(`no field for ${cents}`);
  return el;
}

/** The text of the bar of the sums. */
function bar(root: HTMLElement): string {
  return plain(root.querySelector('section[aria-labelledby="count-result"]')?.textContent ?? '');
}

async function openCount(path = '/count?account=acc-till') {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('#count-50000') && bar(app.container).includes('Laut Kassenbuch') && !bar(app.container).includes('–Differenz'));
  await until(() => !app.container.querySelector('[aria-busy="true"]') && !!app.container.querySelector('details'));
  return app;
}

let server: FakeServer;
let printing: Printing;
beforeEach(() => {
  forgetCount();
  server = new FakeServer();
  server.addTill();
  printing = stubPrinting(() => server);
});

describe('the way in', () => {
  it('the cash book offers "Kasse zählen" on an active cash box with finanzen.buchen only', async () => {
    const app = await renderApp({ path: '/?account=acc-till' });
    await until(() => !!queryButton(app.container, 'Kasse zählen'));
    expect(button(app.container, 'Kasse zählen').getAttribute('href')).toBe('/count?account=acc-till');
    await click(button(app.container, 'K1 · Girokonto'));
    await until(() => app.path().includes('acc-bank'));
    expect(queryButton(app.container, 'Kasse zählen')).toBeUndefined();
    await click(button(app.container, 'B1 · Barkasse'));
    await until(() => !!queryButton(app.container, 'Kasse zählen'));
  });

  it('an inactive cash box has no button, it is no chip at all', async () => {
    server.accounts.find((a) => a.id === 'acc-till')!.active = false;
    const app = await renderApp({ path: '/?account=acc-till' });
    await until(() => app.text().includes('K1 · Girokonto'));
    expect(app.text()).not.toContain('T1 · Theke');
    expect(app.path()).toBe('/?account=acc-till');
    expect(queryButton(app.container, 'Kasse zählen')).toBeUndefined();
  });

  it('without finanzen.buchen: no button, and /count has no access', async () => {
    server.rights = [RIGHT_READ];
    const ledger = await renderApp({ path: '/?account=acc-till' });
    await until(() => ledger.text().includes('T1 · Theke'));
    expect(queryButton(ledger.container, 'Kasse zählen')).toBeUndefined();
    const app = await renderApp({ path: '/count?account=acc-till' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.text()).toContain(de.noAccess.count);
    expect(previews(server)).toEqual([]);
  });

  it('keeps "Kassenbuch" active in the menu', async () => {
    const app = await openCount();
    const active = [...app.container.querySelectorAll('vos-nav a')].find((a) => a.getAttribute('aria-current') === 'page');
    expect(active?.textContent).toBe('Kassenbuch');
  });

  it('without an active cash box it says how to set one up', async () => {
    server.accounts = server.accounts.filter((a) => a.kind === 'BANK');
    const app = await renderApp({ path: '/count' });
    await until(() => app.text().includes(de.count.noTillTitle));
    expect(button(app.container, de.count.noTillHelp).getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-einrichten#konten');
  });
});

describe('the preview', () => {
  it('loads for today and again on each change of day or account', async () => {
    server.addEntry({ account_id: 'acc-till', booked_on: '2026-11-20', kind: 'OUT', amount_cents: 2500, text: 'Eis' });
    server.addEntry({ account_id: 'acc-till', booked_on: '2026-11-25', kind: 'IN', amount_cents: 1000, text: 'Kuchen' });
    server.counts.push({ ...savedCount(), counted_on: '2026-11-10' });
    const app = await openCount();
    expect(previews(server)).toEqual(['/api/accounts/acc-till/count?day=2026-11-25']);
    const text = plain(app.text());
    expect(text).toContain('Geführt als: offene Ladenkasse');
    expect(text).toContain('Zuletzt gezählt am 10.11.2026.');
    expect(bar(app.container)).toContain('Laut Kassenbuch85,00 €');
    const details = app.container.querySelector('details')!;
    expect(details.open).toBe(false);
    expect(plain(details.textContent!)).toContain('Anfangsbestand am 1.1.2026100,00 €');
    expect(plain(details.textContent!)).toContain('Einnahmen+10,00 €');
    expect(plain(details.textContent!)).toContain('Ausgaben−25,00 €');
    expect(plain(details.textContent!)).toContain('Laut Kassenbuch am 25.11.202685,00 €');
    const day = field(app.container, de.count.day);
    expect(day.min).toBe('2026-11-10');
    expect(day.max).toBe('2026-11-25');

    await type(day, '2026-11-21');
    await until(() => bar(app.container).includes('Laut Kassenbuch75,00 €'));
    expect(previews(server).at(-1)).toBe('/api/accounts/acc-till/count?day=2026-11-21');

    // Before the last count: an error at the field, and saving waits.
    await type(day, '2026-11-09');
    await until(() => errorOf(day) === de.count.dayBeforeLast);
    expect((button(app.container, 'Speichern') as HTMLButtonElement).disabled).toBe(true);
    // In the future: not even asked.
    const asked = previews(server).length;
    await type(day, '2026-11-26');
    await until(() => errorOf(day) === de.form.dayFuture);
    expect(previews(server)).toHaveLength(asked);

    await type(day, '2026-11-25');
    await click(button(app.container, 'B1 · Barkasse'));
    await until(() => previews(server).at(-1) === '/api/accounts/acc-cash/count?day=2026-11-25');
    await until(() => plain(app.text()).includes('Geführt als: Einzelaufzeichnung'));
    expect(plain(app.text())).toContain(de.count.neverCounted);
    expect(app.path()).toBe('/count?account=acc-cash');
  });

  it('sums as one types, without asking the server; the bar stays at the bottom', async () => {
    const app = await openCount();
    // Nothing counted yet: no shortfall, "Speichern" waits for the pieces.
    expect(app.container.querySelector('#count-negative')).toBeNull();
    expect(button(app.container, 'Speichern').getAttribute('aria-describedby')).toBe('count-why');
    expect(document.getElementById('count-why')!.textContent).toBe(de.count.why);
    expect((button(app.container, 'Speichern') as HTMLButtonElement).disabled).toBe(true);
    const calls = server.calls.length;
    await type(pieces(app.container, 5000), '2');
    const row = pieces(app.container, 5000).closest('li')!;
    expect(plain(row.textContent!)).toContain('100,00 €');
    expect(bar(app.container)).toContain('Gezählt100,00 €');
    expect(bar(app.container)).toContain('Differenz0,00 € – stimmt');
    await type(pieces(app.container, 1), '3');
    expect(bar(app.container)).toContain('Gezählt100,03 €');
    expect(bar(app.container)).toContain('Differenz+0,03 € Überschuss');
    await type(pieces(app.container, 5000), '1');
    expect(bar(app.container)).toContain('Differenz−49,97 € Fehlbetrag');
    expect(server.calls.length).toBe(calls);
    const section = app.container.querySelector('section[aria-labelledby="count-result"]')!;
    expect(section.className).toMatch(/\bsticky\b/);
    expect(section.className).toContain('bottom-[calc(var(--vos-nav-inset-bottom,0px)+0.5rem)]');
    // The numbers pad of the phone, whole pieces only.
    for (const input of app.container.querySelectorAll<HTMLInputElement>('ol input')) {
      expect(input.inputMode).toBe('numeric');
      expect(input.getAttribute('pattern')).toBe('[0-9]*');
    }
    expect(app.container.querySelectorAll('ol input')).toHaveLength(15);
  });

  it('Enter goes on to the next denomination and does not send', async () => {
    const app = await openCount();
    const first = pieces(app.container, 50000);
    first.focus();
    first.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await until(() => document.activeElement === pieces(app.container, 20000));
    expect(pieces(app.container, 20000).getAttribute('enterkeyhint')).toBe('next');
    expect(pieces(app.container, 1).getAttribute('enterkeyhint')).toBe('done');
    expect(posts(server)).toEqual([]);
  });

  it('marks pieces that are no whole number and sends nothing', async () => {
    const app = await openCount();
    await type(pieces(app.container, 100), '1,5');
    expect(pieces(app.container, 100).getAttribute('aria-invalid')).toBe('true');
    expect(errorOf(pieces(app.container, 100))).toBe('Bitte nur ganze Stück eingeben, 0 bis 1.000.000.');
    expect(pieces(app.container, 50).getAttribute('aria-invalid')).toBeNull();
    await type(pieces(app.container, 100), '1000001');
    await submit(app.container, 'Speichern');
    expect(document.activeElement).toBe(pieces(app.container, 100));
    expect(posts(server)).toEqual([]);
  });
});

describe('an open till', () => {
  it('more than the cash book: one line of the takings with bar_sales and its area', async () => {
    const app = await openCount();
    await type(pieces(app.container, 5000), '2');
    await type(pieces(app.container, 200), '6');
    expect(plain(app.text())).toContain('Tageslosung: 12,00 €');
    const category = field<HTMLSelectElement>(app.container, 'Kategorie');
    expect(category.value).toBe('cat-bar-sales');
    expect([...category.options].map((o) => o.value)).toEqual(['', 'cat-fee', 'cat-bar', 'cat-misc', 'cat-bar-sales', 'cat-cash-diff']);
    expect(field<HTMLSelectElement>(app.container, 'Bereich:').value).toBe('WGB');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    expect(posts(server)).toHaveLength(1);
    expect(posts(server)[0]!.body).toEqual({
      counted_on: '2026-11-25',
      denominations: { '5000': 2, '200': 6 },
      book_cents: 10000,
      lines: [{ area: 'WGB', category_id: 'cat-bar-sales', cost_center_id: null, amount_cents: 1200 }],
    });
  });

  it('without bar_sales one must choose a category', async () => {
    server.categories.find((c) => c.key === 'bar_sales')!.active = false;
    const app = await openCount();
    await type(pieces(app.container, 20000), '1');
    expect(field<HTMLSelectElement>(app.container, 'Kategorie').value).toBe('');
    expect([...field<HTMLSelectElement>(app.container, 'Kategorie').options].map((o) => o.value)).not.toContain('cat-bar-sales');
    await submit(app.container, 'Speichern');
    expect(errorOf(field(app.container, 'Kategorie'))).toBe(de.form.categoryMissing);
    expect(posts(server)).toEqual([]);
    await type(field<HTMLSelectElement>(app.container, 'Kategorie'), 'cat-fee');
    await submit(app.container, 'Speichern');
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body.lines).toEqual([{ area: 'IDEELL', category_id: 'cat-fee', cost_center_id: null, amount_cents: 10000 }]);
  });

  it('even: only the count, no line', async () => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    expect(app.text()).not.toContain('Tageslosung:');
    expect(queryButton(app.container, de.count.takingsHelp)).toBeUndefined();
    await submit(app.container, 'Speichern');
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body).toEqual({ counted_on: '2026-11-25', denominations: { '10000': 1 }, book_cents: 10000 });
    await until(() => app.text().includes(de.count.noEntry));
  });

  it('less than the cash book: "Speichern" locked, the hint links to booking, no POST', async () => {
    const app = await openCount();
    await type(pieces(app.container, 5000), '1');
    const save = button(app.container, 'Speichern') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(save.getAttribute('aria-describedby')).toBe('count-negative');
    const hint = document.getElementById('count-negative')!;
    expect(plain(hint.textContent!)).toContain('In der Kasse fehlen 50,00 € gegenüber dem Kassenbuch. Ausgaben oder Entnahmen noch nicht gebucht?');
    expect(button(hint, 'Zum Buchen').getAttribute('href')).toBe('/book?account=acc-till');
    expect(hint.textContent).toContain(de.count.negativeBack);
    await submit(app.container, 'Speichern');
    expect(posts(server)).toEqual([]);
  });

  it('keeps the pieces and the day while one books the missing expense', async () => {
    const app = await openCount();
    await type(field(app.container, 'Tag der Zählung'), '2026-11-24');
    await until(() => previews(server).some((p) => p.includes('day=2026-11-24')));
    await type(pieces(app.container, 2000), '2');
    await type(pieces(app.container, 50), '3');
    await until(() => !!document.getElementById('count-negative'));
    await click(button(document.getElementById('count-negative')!, 'Zum Buchen'));
    await until(() => app.path().startsWith('/book'));
    // Back the way the hint names: cash book, cash box, "Kasse zählen".
    unmountAll();
    const back = await renderApp({ path: '/?account=acc-till' });
    await until(() => !!queryButton(back.container, 'Kasse zählen'));
    await click(button(back.container, 'Kasse zählen'));
    await until(() => !!back.container.querySelector('#count-2000'));
    expect(pieces(back.container, 2000).value).toBe('2');
    expect(pieces(back.container, 50).value).toBe('3');
    expect(field(back.container, 'Tag der Zählung').value).toBe('2026-11-24');
  });

  it('says before saving that the count is final and what it locks', async () => {
    await openCount();
    await until(() => !!document.getElementById('count-final'));
    expect(plain(document.getElementById('count-final')!.textContent!)).toBe(
      'Die Zählung wird unveränderlich gespeichert. Danach lässt sich auf dieser Kasse für Tage vor dem 25.11.2026 nichts mehr buchen oder stornieren; ab dem 25.11.2026 geht es weiter. Stimmt die Tageslosung nicht, storniere sie mit Datum 25.11.2026 und zähle den Tag neu.',
    );
  });
});

describe('a ledger', () => {
  it('a difference wants reason, category and area at the field, then books it', async () => {
    server.accounts.find((a) => a.id === 'acc-cash')!.default_area = null;
    server.categories.find((c) => c.key === 'cash_difference')!.active = false;
    const app = await openCount('/count?account=acc-cash');
    await type(pieces(app.container, 2000), '2');
    expect(plain(app.text())).toContain('Kassendifferenz: −10,00 € Fehlbetrag');
    const category = field<HTMLSelectElement>(app.container, 'Kategorie');
    // An expense: only OUT or BOTH.
    expect([...category.options].map((o) => o.value)).toEqual(['', 'cat-rent', 'cat-misc']);
    await submit(app.container, 'Speichern');
    expect(errorOf(field(app.container, 'Begründung'))).toBe(de.count.reasonMissing);
    expect(errorOf(category)).toBe(de.form.categoryMissing);
    expect(document.activeElement).toBe(field(app.container, 'Begründung'));
    expect(field(app.container, 'Begründung').getAttribute('aria-describedby')).toContain('hint');
    expect(app.text()).toContain('Keine Namen nennen.');
    expect(posts(server)).toEqual([]);
    await type(field(app.container, 'Begründung'), 'Wechsel\u200bgeld');
    await submit(app.container, 'Speichern');
    expect(errorOf(field(app.container, 'Begründung'))).toBe(de.count.reasonInvalid);
    expect(field(app.container, 'Begründung').tagName).toBe('INPUT');
    expect(posts(server)).toEqual([]);
    await type(field(app.container, 'Begründung'), 'Wechselgeld');
    await type(category, 'cat-misc');
    expect(field<HTMLSelectElement>(app.container, 'Bereich:').value).toBe('VV');
    await submit(app.container, 'Speichern');
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body).toEqual({
      counted_on: '2026-11-25',
      denominations: { '2000': 2 },
      book_cents: 5000,
      lines: [{ area: 'VV', category_id: 'cat-misc', cost_center_id: null, amount_cents: 1000 }],
      reason: 'Wechselgeld',
    });
  });

  it('a surplus offers income categories and suggests cash_difference', async () => {
    const app = await openCount('/count?account=acc-cash');
    await type(pieces(app.container, 5000), '1');
    await type(pieces(app.container, 50), '1');
    const category = field<HTMLSelectElement>(app.container, 'Kategorie');
    expect(category.value).toBe('cat-cash-diff');
    expect([...category.options].map((o) => o.value)).toEqual(['', 'cat-fee', 'cat-bar', 'cat-misc', 'cat-bar-sales', 'cat-cash-diff']);
    expect(plain(app.text())).toContain('Kassendifferenz: +0,50 € Überschuss');
  });

  it('even: neither lines nor reason', async () => {
    const app = await openCount('/count?account=acc-cash');
    await type(pieces(app.container, 2000), '2');
    await type(pieces(app.container, 1000), '1');
    expect(app.text()).not.toContain('Begründung');
    await submit(app.container, 'Speichern');
    await until(() => posts(server).length === 1);
    expect(posts(server)[0]!.body).toEqual({ counted_on: '2026-11-25', denominations: { '2000': 2, '1000': 1 }, book_cents: 5000 });
  });
});

describe('saving', () => {
  it('a double tap sends one POST', async () => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    await submit(app.container, 'Speichern');
    await submit(app.container, 'Speichern');
    server.hold = null;
    release();
    await until(() => app.text().includes(de.count.doneTitle));
    expect(posts(server)).toHaveLength(1);
  });

  it('is locked and says why under the restore lock', async () => {
    server.lock();
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    await until(() => app.text().includes(de.count.locked));
    const save = button(app.container, 'Speichern') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(save.getAttribute('aria-describedby')).toBe('restore-lock');
  });

  it('offline it is locked with a note', async () => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => false });
    try {
      window.dispatchEvent(new Event('offline'));
      await until(() => app.text().includes(de.count.offline));
      const save = button(app.container, 'Speichern') as HTMLButtonElement;
      expect(save.disabled).toBe(true);
      expect(save.getAttribute('aria-describedby')).toBe('count-offline');
    } finally {
      Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => true });
      window.dispatchEvent(new Event('online'));
    }
  });

  it('count_changed loads the preview again, keeps the pieces and names the new balance', async () => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    await type(pieces(app.container, 500), '1');
    // Someone books meanwhile.
    server.addEntry({ account_id: 'acc-till', booked_on: '2026-11-25', kind: 'OUT', amount_cents: 300, text: 'Servietten' });
    const before = previews(server).length;
    await submit(app.container, 'Speichern');
    await until(() => plain(app.text()).includes('Laut Kassenbuch sind es jetzt 97,00 €.'));
    await until(() => previews(server).length > before && bar(app.container).includes('Laut Kassenbuch97,00 €'));
    expect(pieces(app.container, 10000).value).toBe('1');
    expect(pieces(app.container, 500).value).toBe('1');
    expect(bar(app.container)).toContain('Differenz+8,00 € Überschuss');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    expect(posts(server).at(-1)!.body.book_cents).toBe(9700);
    expect(posts(server).at(-1)!.body.lines[0].amount_cents).toBe(800);
  });

  it.each([
    ['takings_negative', 409],
    ['count_order', 409],
    ['day_counted', 409],
    ['not_cash', 409],
    ['year_closed', 409],
    ['account_inactive', 409],
    ['restore_unconfirmed', 409],
  ])('%s has a text of its own', async (code, status) => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    server.failNext('POST', /\/counts$/, status, code);
    await submit(app.container, 'Speichern');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe((de.error.code as Record<string, string>)[code]);
  });
});

describe('after saving', () => {
  it('forgets the pieces: the next count starts empty', async () => {
    const app = await openCount();
    await type(pieces(app.container, 10000), '1');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    unmountAll();
    const next = await openCount();
    expect(pieces(next.container, 10000).value).toBe('');
  });

  it('shows the numbers, prints the daily report and the cash book shows the takings', async () => {
    const app = await openCount();
    await type(pieces(app.container, 5000), '3');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    const text = plain(app.text());
    expect(text).toContain('Gezählt150,00 €');
    expect(text).toContain('Laut Kassenbuch100,00 €');
    expect(text).toContain('Differenz+50,00 € Überschuss');
    expect(text).toContain('T1-2026-0001');
    const before = server.calls.length;
    await click(button(app.container, 'Kassenbericht drucken'));
    await until(() => printing.urls.length === 1);
    expect(printing.callsAtOpen).toEqual([before]);
    expect(printing.window.opener).toBeNull();
    expect(server.calls.at(-1)!.path).toBe(`/api/accounts/acc-till/counts/${server.counts[0]!.id}/report`);
    expect(await printing.blobs[0]!.text()).toContain('Kassenbericht Tag');
    await until(() => app.text().includes(de.count.printed));
    expect(button(app.container, de.count.reportHelp).getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-zaehlen#bericht');

    await click(button(app.container, 'Fertig'));
    await until(() => app.text().includes('Tageslosung 25.11.2026'));
    expect(app.path()).toBe('/?account=acc-till&year=2026');
    expect(plain(app.text())).toContain('Zählung');
  });

  it('a ledger prints the count record; a blocked pop-up says so', async () => {
    const app = await openCount('/count?account=acc-cash');
    await type(pieces(app.container, 5000), '1');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    printing.blocked = true;
    await click(button(app.container, 'Zählprotokoll drucken'));
    await until(() => app.text().includes(de.count.popupBlocked));
    expect(printing.urls).toEqual([]);
  });

  it('the list of the year shows the newest first, each to print again', async () => {
    server.counts.push({ ...savedCount(), id: 'c-old', counted_on: '2026-11-01', counted_cents: 4200, diff_cents: 0 });
    server.counts.push({ ...savedCount(), id: 'c-2025', counted_on: '2025-12-30' });
    const app = await openCount();
    await until(() => app.text().includes('Zählungen 2026'));
    await type(pieces(app.container, 5000), '4');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes(de.count.doneTitle));
    await click(button(app.container, 'Fertig'));
    const again = await renderApp({ path: '/count?account=acc-till' });
    await until(() => again.container.querySelectorAll('section[aria-labelledby="counts-title"] li').length === 2);
    const rows = [...again.container.querySelectorAll('section[aria-labelledby="counts-title"] li')].map((li) => plain(li.textContent!));
    expect(rows[0]).toContain('25.11.2026');
    expect(rows[0]).toContain('T1-2026-0001');
    expect(rows[1]).toContain('01.11.2026');
    expect(rows[1]).toContain('Belegkeiner');
    await click(button(again.container, 'Zählung vom 01.11.2026 drucken'));
    await until(() => printing.urls.length === 1);
    expect(server.calls.some((c) => c.path === '/api/accounts/acc-till/counts/c-old/report')).toBe(true);
  });
});

describe('day_counted', () => {
  it('has its text when booking and when reversing', async () => {
    const e = server.addEntry({ account_id: 'acc-till', booked_on: '2026-11-01', text: 'Kuchen' });
    server.counts.push({ ...savedCount(), counted_on: '2026-11-20' });
    const app = await renderApp({ path: '/?account=acc-till' });
    await until(() => app.text().includes('Kuchen'));
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    const dialog = openDialog();
    await type(field(dialog, 'Grund'), 'falsch');
    await type(field(dialog, 'Tag des Stornos'), '2026-11-19');
    await submit(dialog, 'Stornieren');
    await until(() => dialog.textContent!.includes(de.error.code.day_counted));

    const book = await renderApp({ path: '/book?account=acc-till' });
    await until(() => !!book.container.querySelector('form'));
    await type(field(book.container, 'Betrag in Euro'), '5');
    await type(field(book.container, 'Text'), 'Nachtrag');
    await type(field<HTMLSelectElement>(book.container, 'Kategorie'), 'cat-fee');
    await type(field(book.container, 'Tag'), '2026-11-19');
    await submit(book.container, 'Buchen');
    await until(() => book.text().includes(de.error.code.day_counted));
  });
});

/** A count as the server answers it, for the lists. */
function savedCount(): Count {
  return {
    id: 'c-1',
    account_id: 'acc-till',
    counted_on: '2026-11-10',
    mode: 'OPEN_TILL' as const,
    denominations: {},
    counted_cents: 10000,
    book_cents: 10000,
    diff_cents: 0,
    entry: null,
    reason: null,
    created_at: '2026-11-10T20:00:00Z',
    hash: 'ef'.repeat(32),
  };
}
