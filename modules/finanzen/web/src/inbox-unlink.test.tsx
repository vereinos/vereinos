import { beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-eingangskorb.md?raw';
import helpLinkDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-verknuepfen.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-eingangskorb.md?raw';
import helpLinkEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-verknuepfen.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { inboxErrorKey, needsReload } from './lib/inbox';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { button, click, controls, openDialog, renderApp, type Rendered, until } from './test/helpers';
import { InboxFake, proposal, source } from './test/inbox-fake';
import type { InboxProposal } from './types';
import { RIGHT_BOOK, RIGHT_READ, UNLINK_WHY } from './types';

// Removing a link of the ledger inbox (F8-ii-e): the section on the page
// of a linked proposal, its question, the reasons and the texts that no
// longer call a link final.

const t = createI18n('de').t;
const tEn = createI18n('en').t;

let server: FakeServer;
let inbox: InboxFake;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK];
  inbox = new InboxFake(server);
  inbox.sources = [source({ cutoff_fixed: true })];
});

async function openEntry(n: number): Promise<Rendered> {
  const app = await renderApp({ path: `/inbox/${n}` });
  await until(() => app.text().includes(t('inbox.entry.data')));
  return app;
}

const section = (root: ParentNode) => root.querySelector<HTMLElement>('[data-inbox-unlink]');

/** A proposal linked with a new entry of the cash book. */
function linked(n: number, extra: Partial<InboxProposal> = {}): { docNo: string; p: InboxProposal } {
  const e = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-20', amount_cents: 11118 + n, text: 'Von Hand' });
  const p = proposal(n, { state: 'MATCHED', entry_id: e.id, decided_at: '2026-11-24T08:00:00Z', unlink: 'ok', ...extra }, { locked: 'decided' });
  return { docNo: e.doc_no, p };
}

describe('texts', () => {
  it('no text calls a link final any more, and every new key exists in German and English', () => {
    for (const text of [JSON.stringify(de.inbox), helpLinkDe, helpDe]) {
      expect(text).not.toMatch(/nicht zurücknehmen[^"]*Verknüpfung bleibt|Verknüpfung bleibt bestehen/);
    }
    for (const text of [JSON.stringify(en.inbox), helpLinkEn, helpEn]) expect(text).not.toMatch(/link stays|cannot be undone: the link/);
    expect(t('inbox.link.final', { docNo: 'B-7' })).toContain('wieder lösen');
    expect(tEn('inbox.link.final', { docNo: 'B-7' })).toContain('remove the link again');
    const keys = (o: object, prefix = ''): string[] =>
      Object.entries(o).flatMap(([k, v]) => (typeof v === 'object' && v !== null ? keys(v as object, `${prefix}${k}.`) : [`${prefix}${k}`]));
    const deKeys = keys(de.inbox.unlink);
    expect(deKeys).toEqual(keys(en.inbox.unlink));
    for (const k of [...deKeys.map((k) => `inbox.unlink.${k}`), 'inbox.error.not_matched', 'inbox.error.not_unlinkable']) {
      expect(t(k), k).not.toBe(k);
      expect(tEn(k), k).not.toBe(k);
      expect(t(k)).not.toMatch(/\bStand\b|System/);
    }
  });

  it('every code and every why has its own text and loads the page anew', () => {
    for (const code of ['not_matched', 'not_unlinkable']) {
      expect(inboxErrorKey(new ApiError(409, code))).toBe(`inbox.error.${code}`);
      expect(needsReload(new ApiError(409, code))).toBe(true);
    }
    const texts = new Set<string>();
    for (const why of UNLINK_WHY) {
      const key = inboxErrorKey(new ApiError(409, 'not_unlinkable', undefined, undefined, undefined, undefined, why));
      expect(key).toBe(`inbox.unlink.why.${why}`);
      texts.add(t(key));
    }
    expect(texts.size).toBe(UNLINK_WHY.length);
    // Each reason has a next step that leads somewhere, and its own help.
    for (const lang of [t, tEn]) {
      for (const why of UNLINK_WHY) expect(lang(`inbox.unlink.helpWhy.${why}`)).not.toBe(`inbox.unlink.helpWhy.${why}`);
      for (const key of ['newer_rev', 'newer_revDone', 'reversed', 'reversedDone', 'closed_year']) expect(lang(`inbox.unlink.next.${key}`)).not.toBe(`inbox.unlink.next.${key}`);
    }
    expect(t('inbox.unlink.next.newer_rev')).toContain('„Offen“');
    expect(t('inbox.unlink.next.reversed')).toContain('„Offen“');
    expect(t('inbox.unlink.why.reversed')).not.toContain('Folge den Schritten');
    expect(t('inbox.unlink.next.closed_year')).toMatch(/von Hand im laufenden Jahr/);
    expect(t('inbox.unlink.next.closed_year')).toContain('Kassenprüfung');
  });

  it('the help has the section, at most 60 lines, and says what happens to the entry and the cutoff', () => {
    for (const help of [helpLinkDe, helpLinkEn, helpDe, helpEn]) expect(help.split('\n').length).toBeLessThanOrEqual(60);
    for (const help of [helpLinkDe, helpLinkEn]) {
      expect(help).toContain('{#loesen}');
      expect(help).toContain('/hilfe/finanzen-abschluss#wiederoeffnen');
      // The sections of the guided steps stand below the one on removing: linked, not "above".
      const loesen = help.slice(help.indexOf('{#loesen}'), help.indexOf('{#suche}'));
      expect(loesen).toContain('](#geaendert)');
      expect(loesen).toContain('](#storno)');
      expect(help.indexOf('{#geaendert}')).toBeGreaterThan(help.indexOf('{#loesen}'));
      expect(help).not.toMatch(/Schritte oben|steps above/);
    }
    const section = helpLinkDe.slice(helpLinkDe.indexOf('{#loesen}'), helpLinkDe.indexOf('{#suche}'));
    for (const s of ['bleibt unverändert', 'Stichtag', 'Storno', 'abgeschlossen']) expect(section).toContain(s);
    for (const help of [helpDe, helpEn]) expect(help).toContain('/hilfe/finanzen-eingangskorb-verknuepfen#loesen');
  });
});

describe('removing a link', () => {
  it('asks first with the entry, not in red, then the proposal is open again and the entry stays', async () => {
    const { docNo, p } = linked(41);
    inbox.items = [p];
    const app = await openEntry(41);
    await until(() => !!section(app.container)?.textContent?.includes(t('inbox.unlink.hint', { docNo })));
    expect(controls(section(app.container)!)).toContain(t('inbox.unlink.help'));
    await click(button(section(app.container)!, t('inbox.unlink.open')));
    const dialog = openDialog();
    expect(dialog.querySelector('[data-inbox-unlink-lead]')!.textContent).toBe(t('inbox.unlink.lead'));
    expect(dialog.textContent).toContain(t('inbox.unlink.ask', { docNo }));
    expect(t('inbox.unlink.ask', { docNo })).toContain(docNo);
    // The note comes first, before the question.
    expect(dialog.querySelector('[data-inbox-unlink-lead]')!.compareDocumentPosition(dialog.querySelector('[id$="-text"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(controls(dialog)).toContain(t('inbox.unlink.help'));
    // One help while the question is open: the one of the question.
    expect(controls(section(app.container)!).filter((c) => c === t('inbox.unlink.help'))).toHaveLength(1);
    const confirm = button(dialog, t('inbox.unlink.confirm'));
    expect(confirm.className).not.toContain('destructive');
    expect(inbox.callsTo('POST', /unlink$/)).toEqual([]);
    const loads = inbox.callsTo('GET', '/api/inbox/41').length;
    await click(confirm);
    await until(() => app.text().includes(t('inbox.unlink.done')));
    expect(inbox.callsTo('POST', '/api/inbox/41/unlink').map((c) => c.body)).toEqual([{}]);
    expect(inbox.callsTo('GET', '/api/inbox/41').length).toBeGreaterThan(loads);
    await until(() => controls(app.container).includes(t('inbox.book.submit')));
    expect(section(app.container)).toBeNull();
    expect(server.entries.some((e) => e.doc_no === docNo)).toBe(true);
  });

  it('cancel changes nothing', async () => {
    const { p } = linked(42);
    inbox.items = [p];
    const app = await openEntry(42);
    await until(() => !(button(section(app.container)!, t('inbox.unlink.open')) as HTMLButtonElement).disabled);
    await click(button(section(app.container)!, t('inbox.unlink.open')));
    await click(button(openDialog(), t('action.cancel')));
    expect(inbox.callsTo('POST', /unlink$/)).toEqual([]);
    expect(section(app.container)).not.toBeNull();
  });

  it.each([
    ['newer_rev', 'NEW', 'newer_rev', '/hilfe/finanzen-eingangskorb-verknuepfen#geaendert'],
    ['newer_rev', 'IGNORED', 'newer_revDone', '/hilfe/finanzen-eingangskorb-verknuepfen#geaendert'],
    ['reversed', 'NEW', 'reversed', '/hilfe/finanzen-eingangskorb-verknuepfen#storno'],
    ['reversed', 'MATCHED', 'reversedDone', '/hilfe/finanzen-eingangskorb-verknuepfen#storno'],
  ] as const)('%s (next row %s): no button, the reason and a link to the row that took over', async (why, state, next, help) => {
    const { p } = linked(43, { unlink: why, unlink_next: { n: 48, state } });
    inbox.items = [p, proposal(48, { state, rev: 2 })];
    const app = await openEntry(43);
    await until(() => !!section(app.container));
    const note = section(app.container)!.querySelector<HTMLElement>(`[data-inbox-unlink-why="${why}"]`)!;
    expect(note.textContent).toContain(`${t(`inbox.unlink.why.${why}`)} ${t(`inbox.unlink.next.${next}`)}`);
    expect(controls(section(app.container)!)).not.toContain(t('inbox.unlink.open'));
    const helpLink = [...note.querySelectorAll('a')].find((a) => a.textContent === t(`inbox.unlink.helpWhy.${why}`))!;
    expect(helpLink.getAttribute('href')).toContain(help);
    const to = note.querySelector<HTMLAnchorElement>('[data-inbox-unlink-to]')!;
    expect(to.textContent).toBe(t(`inbox.unlink.to.${why}`));
    expect(to.getAttribute('href')).toBe('/inbox/48');
    await click(to);
    await until(() => inbox.callsTo('GET', '/api/inbox/48').length > 0);
  });

  it('closed_year: the reason, what to do by hand and the help on reopening, no link', async () => {
    const { p } = linked(43, { unlink: 'closed_year' });
    inbox.items = [p];
    const app = await openEntry(43);
    await until(() => !!section(app.container));
    const note = section(app.container)!.querySelector<HTMLElement>('[data-inbox-unlink-why="closed_year"]')!;
    expect(note.textContent).toContain(`${t('inbox.unlink.why.closed_year')} ${t('inbox.unlink.next.closed_year')}`);
    expect(note.querySelector('[data-inbox-unlink-to]')).toBeNull();
    const helpLink = [...note.querySelectorAll('a')].find((a) => a.textContent === t('inbox.unlink.helpWhy.closed_year'))!;
    expect(helpLink.getAttribute('href')).toContain('/hilfe/finanzen-abschluss#wiederoeffnen');
    expect(controls(section(app.container)!)).not.toContain(t('inbox.unlink.open'));
  });

  it('the entry does not load: the button still works, the question goes without the number', async () => {
    const { p } = linked(49, { entry_id: 'e-gone' });
    inbox.items = [p];
    const app = await openEntry(49);
    await until(() => !(button(section(app.container)!, t('inbox.unlink.open')) as HTMLButtonElement).disabled);
    expect(section(app.container)!.textContent).toContain(t('inbox.unlink.hintPlain'));
    await click(button(section(app.container)!, t('inbox.unlink.open')));
    expect(openDialog().textContent).toContain(t('inbox.unlink.askPlain'));
    await click(button(openDialog(), t('inbox.unlink.confirm')));
    await until(() => app.text().includes(t('inbox.unlink.done')));
  });

  it('offline the button says why it is off', async () => {
    const { p } = linked(50);
    inbox.items = [p];
    const app = await openEntry(50);
    await until(() => !(button(section(app.container)!, t('inbox.unlink.open')) as HTMLButtonElement).disabled);
    expect(section(app.container)!.querySelector('[data-inbox-unlink-offline]')).toBeNull();
    Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => false });
    try {
      window.dispatchEvent(new Event('offline'));
      await until(() => !!section(app.container)!.querySelector('[data-inbox-unlink-offline]'));
      expect(section(app.container)!.querySelector('[data-inbox-unlink-offline]')!.textContent).toBe(t('inbox.unlink.offline'));
      expect((button(section(app.container)!, t('inbox.unlink.open')) as HTMLButtonElement).disabled).toBe(true);
    } finally {
      Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => true });
      window.dispatchEvent(new Event('online'));
    }
  });

  it('a refusal stands on the page and the proposal loads anew', async () => {
    const { p } = linked(44);
    inbox.items = [p];
    const app = await openEntry(44);
    await until(() => !(button(section(app.container)!, t('inbox.unlink.open')) as HTMLButtonElement).disabled);
    await click(button(section(app.container)!, t('inbox.unlink.open')));
    inbox.failNext('POST', /unlink$/, 409, 'not_unlinkable', { why: 'closed_year' });
    const loads = inbox.callsTo('GET', '/api/inbox/44').length;
    await click(button(openDialog(), t('inbox.unlink.confirm')));
    await until(() => app.container.querySelector('[role="alert"]')?.textContent === t('inbox.unlink.why.closed_year'));
    await until(() => inbox.callsTo('GET', '/api/inbox/44').length > loads);
  });

  it('only for a linked proposal of one who decides', async () => {
    server.rights = [RIGHT_READ];
    const { p } = linked(45);
    inbox.items = [p, proposal(46), proposal(47, { state: 'BOOKED', entry_id: 'e-1', decided_at: 'x' }, { locked: 'decided' })];
    const reader = await openEntry(45);
    expect(section(reader.container)).toBeNull();
    expect(reader.text()).toContain(t('inbox.entry.block.decided'));
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    for (const n of [46, 47]) {
      const app = await openEntry(n);
      expect(section(app.container)).toBeNull();
    }
  });
});
