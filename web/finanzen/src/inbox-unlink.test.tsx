import { beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../docs/hilfe/de/finanzen-eingangskorb.md?raw';
import helpLinkDe from '../../../docs/hilfe/de/finanzen-eingangskorb-verknuepfen.md?raw';
import helpEn from '../../../docs/hilfe/en/finanzen-eingangskorb.md?raw';
import helpLinkEn from '../../../docs/hilfe/en/finanzen-eingangskorb-verknuepfen.md?raw';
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
    expect(t('inbox.unlink.why.closed_year')).toContain('wieder geöffnet');
  });

  it('the help has the section, at most 60 lines, and says what happens to the entry and the cutoff', () => {
    for (const help of [helpLinkDe, helpLinkEn, helpDe, helpEn]) expect(help.split('\n').length).toBeLessThanOrEqual(60);
    for (const help of [helpLinkDe, helpLinkEn]) {
      expect(help).toContain('{#loesen}');
      expect(help).toContain('/hilfe/finanzen-abschluss#wiederoeffnen');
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
    expect(dialog.querySelector('[data-inbox-unlink-lead]')!.compareDocumentPosition(dialog.querySelector('p')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(controls(dialog)).toContain(t('inbox.unlink.help'));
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

  it.each(UNLINK_WHY)('%s: no button, the reason instead', async (why) => {
    const { p } = linked(43, { unlink: why });
    inbox.items = [p];
    const app = await openEntry(43);
    await until(() => !!section(app.container));
    expect(section(app.container)!.querySelector(`[data-inbox-unlink-why="${why}"]`)!.textContent).toBe(t(`inbox.unlink.why.${why}`));
    expect(controls(section(app.container)!)).not.toContain(t('inbox.unlink.open'));
    expect(controls(section(app.container)!)).toContain(t('inbox.unlink.help'));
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
