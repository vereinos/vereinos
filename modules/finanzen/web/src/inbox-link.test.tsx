import { beforeEach, describe, expect, it } from 'vitest';
import helpEntscheidenDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-entscheiden.md?raw';
import helpLinkDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-verknuepfen.md?raw';
import helpLinkEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-verknuepfen.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { candidateParams, candidateQueryOf, checkCandidateQuery, guidedOf, inboxErrorKey, linkOffered, needsReload } from './lib/inbox';
import de from './locales/de.json';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type Rendered, type, until } from './test/helpers';
import { InboxFake, proposal, source } from './test/inbox-fake';
import type { Entry, InboxCandidate, InboxProposal } from './types';
import { RIGHT_BOOK, RIGHT_READ } from './types';

// Linking a proposal with an entry and the guided reversal of the ledger
// inbox (F8-iii-b): "Schon gebucht?", the search, the question before a
// link, the refusals, and the steps of a changed or reversed entry.

const t = createI18n('de').t;
const OTHER = '00000000-0000-4000-8000-000000000099';

let server: FakeServer;
let inbox: InboxFake;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK];
  inbox = new InboxFake(server);
  inbox.sources = [source()];
});

async function openEntry(n: number): Promise<Rendered> {
  const app = await renderApp({ path: `/inbox/${n}` });
  await until(() => app.text().includes(t('inbox.entry.data')));
  return app;
}

const section = (root: ParentNode) => root.querySelector<HTMLElement>('[data-inbox-link]');
const steps = (root: ParentNode) => root.querySelector<HTMLElement>('[data-inbox-steps]');
const step = (root: ParentNode, n: number) => root.querySelector<HTMLElement>(`[data-inbox-step="${n}"]`)!;
/** The button "Verknüpfen" of the card of docNo. */
const linkButton = (root: ParentNode, docNo: string) => root.querySelector<HTMLButtonElement>(`[data-inbox-candidate="${docNo}"] button`)!;
const candidate = (doc: string, extra: Partial<InboxCandidate> = {}): InboxCandidate => ({
  id: `c-${doc}`,
  doc_no: doc,
  account_id: 'acc-bank',
  booked_on: '2026-11-18',
  kind: 'IN',
  amount_cents: 11119,
  text: `Spende ${doc}`,
  ...extra,
});

/** A booked entry of the cash book (the earlier revision) and a proposal that asks to reverse it. */
function booked(n: number, extra: Partial<InboxProposal> = {}): { e: Entry; p: InboxProposal } {
  const e = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-20', amount_cents: 5000, text: 'Sammelbox früher' });
  const p = proposal(n, extra, { reverse: { entry_id: e.id, reversed_by_id: null, approval_id: null, approval_pending: false } });
  return { e, p };
}

describe('rules', () => {
  it('"Schon gebucht?" shows exactly for an open, decidable proposal of one who decides', () => {
    const cases: [string, InboxProposal, boolean, boolean][] = [
      ['open', proposal(1), true, true],
      ['a reader', proposal(1), false, false],
      ['decided', proposal(1, { state: 'BOOKED' }, { locked: 'decided' }), true, false],
      ['an open conflict', proposal(1, { conflict_at: 'x', conflict_payload: {} }, { locked: 'conflict' }), true, false],
      ['step 1 open', proposal(1, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null, approval_pending: false } }), true, false],
      ['step 1 waiting', proposal(1, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: 'a1', approval_pending: true } }), true, false],
      ['step 1 done', proposal(1, {}, { reverse: { entry_id: 'e1', reversed_by_id: 'r1', approval_id: null, approval_pending: false } }), true, true],
      ['a reversal of the source', proposal(1, { reverses: OTHER }), true, false],
    ];
    for (const [name, p, decide, want] of cases) expect(linkOffered(p, decide), name).toBe(want);
  });

  it('knows the state of step 1', () => {
    const rev = (r: Partial<NonNullable<InboxProposal['proposal']['reverse']>>) => proposal(1, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null, approval_pending: false, ...r } });
    expect(guidedOf(proposal(1), false)).toBeNull();
    expect(guidedOf(rev({}), false)?.step1).toBe('open');
    expect(guidedOf(rev({}), true)?.step1).toBe('closed');
    expect(guidedOf(rev({ approval_id: 'a1', approval_pending: true }), false)?.step1).toBe('waiting');
    // A reader gets no id of the approval, only that one waits.
    expect(guidedOf(rev({ approval_pending: true }), false)?.step1).toBe('waiting');
    expect(guidedOf(rev({ reversed_by_id: 'r1' }), true)?.step1).toBe('done');
    expect(guidedOf(proposal(1, { reverses: OTHER }, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null, approval_pending: false } }), false)?.kind).toBe('reversed');
    expect(guidedOf(proposal(1, { state: 'IGNORED' }, { locked: 'decided', reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null, approval_pending: false } }), false)).toBeNull();
  });

  it('starts the search around the day of the entry and checks it', () => {
    const q = candidateQueryOf({ date: '2026-03-02' });
    expect(q).toEqual({ from: '2026-01-31', to: '2026-05-01', q: '', limit: 20 });
    expect(candidateParams(q)).toBe('from=2026-01-31&to=2026-05-01&limit=20');
    expect(candidateParams({ ...q, q: ' Box 7 ' })).toBe('from=2026-01-31&to=2026-05-01&limit=20&q=Box+7');
    expect(checkCandidateQuery(q)).toEqual({});
    expect(checkCandidateQuery({ ...q, from: '' })).toEqual({ from: 'inbox.link.need.from' });
    expect(checkCandidateQuery({ ...q, to: '2026-01-01' })).toEqual({ to: 'inbox.link.need.toBeforeFrom' });
    expect(checkCandidateQuery({ ...q, from: '2025-01-01', to: '2026-01-03' })).toEqual({ to: 'inbox.link.need.tooLong' });
    expect(checkCandidateQuery({ ...q, q: 'x'.repeat(61) })).toEqual({ q: 'inbox.link.need.textLong' });
  });
});

describe('"Schon gebucht?"', () => {
  it('shows the entry of the bank line first, then the duplicates, each with "Verknüpfen", above the form', async () => {
    const known = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-19', amount_cents: 11119, text: 'Bank Sammelbox' });
    const dup = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-21', amount_cents: 11119, text: 'Von Hand' });
    const m = (e: Entry) => ({ id: e.id, doc_no: e.doc_no, account_id: e.account_id, booked_on: e.booked_on });
    inbox.items = [proposal(1, {}, { line_key_entry: m(known), duplicates: [m(known), m(dup)] })];
    const app = await openEntry(1);
    const s = section(app.container)!;
    expect(s).not.toBeNull();
    const cards = [...s.querySelectorAll('[data-inbox-candidate]')].map((c) => c.getAttribute('data-inbox-candidate'));
    expect(cards).toEqual([known.doc_no, dup.doc_no]);
    expect(s.querySelector('[data-inbox-link-known]')!.textContent).toContain(t('inbox.link.lineKey'));
    await until(() => plain(s.textContent ?? '').includes('Von Hand') && plain(s.textContent ?? '').includes('111,19 €'));
    expect(s.querySelector(`a[href^="/?account=acc-bank&year=2026"]`)).not.toBeNull();
    expect(controls(s)).toContain(t('inbox.link.search'));
    // Above the booking form; with the bank line booked there is no form, only "Ignorieren".
    expect(app.container.querySelector('form')).toBeNull();
    expect(controls(app.container)).toContain(t('inbox.ignore.open'));
    expect(app.text()).not.toContain(t('inbox.entry.block.lineKey'));

    inbox.items = [proposal(2, {}, { duplicates: [m(dup)] })];
    const other = await openEntry(2);
    const form = other.container.querySelector('form')!;
    expect(section(other.container)!.compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('says when nothing is near and still offers the search', async () => {
    inbox.items = [proposal(3)];
    const app = await openEntry(3);
    expect(section(app.container)!.textContent).toContain(t('inbox.link.none'));
    expect(controls(section(app.container)!)).toEqual([t('inbox.link.help'), t('inbox.link.search')]);
  });

  it.each([
    ['a reader', [RIGHT_READ], proposal(4, {}, { line_key_entry: { id: 'e1', doc_no: 'K1-2026-0003', account_id: 'acc-bank', booked_on: '2026-11-19' } })],
    ['an open conflict', [RIGHT_READ, RIGHT_BOOK], proposal(4, { conflict_sha256: 'c'.repeat(64), conflict_at: 'x', conflict_payload: {} }, { locked: 'conflict' })],
    ['a decided proposal', [RIGHT_READ, RIGHT_BOOK], proposal(4, { state: 'BOOKED', entry_id: 'e1' }, { locked: 'decided' })],
    ['a reversal of the source', [RIGHT_READ, RIGHT_BOOK], proposal(4, { reverses: OTHER })],
    ['step 1 still open', [RIGHT_READ, RIGHT_BOOK], proposal(4, {}, { reverse: { entry_id: 'e1', reversed_by_id: null, approval_id: null, approval_pending: false } })],
  ])('is not there for %s', async (_, rights, p) => {
    server.rights = rights;
    inbox.items = [p];
    const app = await openEntry(4);
    expect(section(app.container)).toBeNull();
    expect(app.container.querySelector('[data-inbox-candidate] button')).toBeNull();
    // A reader learns the bank line is booked, and who links it.
    if (rights.length === 1) expect(app.text()).toContain(t('inbox.entry.block.lineKey'));
  });
});

describe('search', () => {
  it('starts with the range around the day, sends from, to and q, shows cards, loads more and says what to do when nothing fits', async () => {
    inbox.items = [proposal(5)];
    inbox.candidates = Array.from({ length: 25 }, (_, i) => candidate(`K1-2026-${String(i + 10).padStart(4, '0')}`, { text: i === 3 ? 'Sammelbox Ostern' : `Spende ${i}` }));
    const app = await openEntry(5);
    await click(button(section(app.container)!, t('inbox.link.search')));
    const dialog = openDialog();
    // The hint first, then the fields.
    const hint = dialog.querySelector('[data-inbox-search-hint]')!;
    expect(plain(hint.textContent ?? '')).toContain(t('inbox.link.searchHint', { amount: '111,23 €' }).replace(/\s/g, ' '));
    expect(hint.compareDocumentPosition(field(dialog, t('inbox.link.from'))) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(field(dialog, t('inbox.link.from')).value).toBe('2026-10-21');
    expect(field(dialog, t('inbox.link.to')).value).toBe('2027-01-19');
    await until(() => dialog.querySelectorAll('[data-inbox-results] li').length === 20);
    expect(inbox.callsTo('GET', /candidates/).map((c) => c.path)).toEqual(['/api/inbox/5/candidates?from=2026-10-21&to=2027-01-19&limit=20']);
    expect(plain(dialog.textContent ?? '')).toContain('111,19 €');
    await click(button(dialog, t('inbox.link.more')));
    await until(() => dialog.querySelectorAll('[data-inbox-results] li').length === 25);
    expect(inbox.callsTo('GET', /candidates/).at(-1)!.path).toContain('limit=40');
    expect(queryButton(dialog, t('inbox.link.more'))).toBeUndefined();

    await type(field(dialog, t('inbox.link.text')), 'ostern');
    await type(field(dialog, t('inbox.link.from')), '2026-11-01');
    await type(field(dialog, t('inbox.link.to')), '2026-11-30');
    await submit(dialog, t('inbox.link.find'));
    await until(() => dialog.querySelectorAll('[data-inbox-results] li').length === 1);
    expect(inbox.callsTo('GET', /candidates/).at(-1)!.path).toBe('/api/inbox/5/candidates?from=2026-11-01&to=2026-11-30&limit=20&q=ostern');

    await type(field(dialog, t('inbox.link.text')), 'gibt es nicht');
    await submit(dialog, t('inbox.link.find'));
    await until(() => !!dialog.querySelector('[data-inbox-search-empty]'));
    expect(dialog.querySelector('[data-inbox-search-empty]')!.textContent).toContain(t('inbox.link.emptyNext'));

    // A wrong range is not sent.
    const sent = inbox.callsTo('GET', /candidates/).length;
    await type(field(dialog, t('inbox.link.to')), '2026-10-01');
    await submit(dialog, t('inbox.link.find'));
    expect(dialog.textContent).toContain(t('inbox.link.need.toBeforeFrom'));
    expect(inbox.callsTo('GET', /candidates/)).toHaveLength(sent);
  });

  it('drops an older answer that arrives after the dialog closed and opened anew', async () => {
    inbox.items = [proposal(8)];
    inbox.candidates = [candidate('K1-2026-0050', { text: 'Ostern' }), candidate('K1-2026-0051', { text: 'Pfingsten' })];
    const app = await openEntry(8);
    await click(button(section(app.container)!, t('inbox.link.search')));
    let dialog = openDialog();
    await until(() => dialog.querySelectorAll('[data-inbox-results] li').length === 2);
    let release!: () => void;
    inbox.hold = new Promise((r) => (release = r));
    await type(field(dialog, t('inbox.link.text')), 'ostern');
    await submit(dialog, t('inbox.link.find'));
    inbox.hold = null;
    await click(button(dialog, t('action.cancel')));
    await click(button(section(app.container)!, t('inbox.link.search')));
    dialog = openDialog();
    await until(() => dialog.querySelectorAll('[data-inbox-results] li').length === 2);
    release();
    await new Promise((r) => setTimeout(r, 20));
    expect(dialog.querySelectorAll('[data-inbox-results] li')).toHaveLength(2);
    expect(inbox.callsTo('GET', /q=ostern/)).toHaveLength(1);
  });

  it('a hit asks before it links', async () => {
    inbox.items = [proposal(6)];
    inbox.candidates = [candidate('K1-2026-0042')];
    const app = await openEntry(6);
    await click(button(section(app.container)!, t('inbox.link.search')));
    await until(() => !!document.querySelector('[data-inbox-results] li'));
    await click(linkButton(openDialog(), 'K1-2026-0042'));
    await until(() => openDialog().textContent!.includes(t('inbox.link.askTitle')));
    await click(button(openDialog(), t('inbox.link.confirm')));
    await until(() => inbox.callsTo('POST', /match$/).length === 1);
    expect(inbox.callsTo('POST', /match$/)[0]!.body).toEqual({ payload_sha256: '6'.repeat(64), entry_id: 'c-K1-2026-0042' });
  });
});

describe('the question before a link', () => {
  it.each([
    [false, true],
    [true, false],
  ])('cutoff fixed %s: hints first, the cutoff only while it can change, "Verknüpfen" not red, sent once with the hash, then back to the list', async (fixed, hint) => {
    inbox.sources = [source({ cutoff_fixed: fixed })];
    const dup = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-21', amount_cents: 11125, text: 'Von Hand' });
    inbox.items = [proposal(7, {}, { duplicates: [{ id: dup.id, doc_no: dup.doc_no, account_id: 'acc-bank', booked_on: dup.booked_on }] })];
    const app = await openEntry(7);
    // The booking form says the same about the cutoff.
    expect(!!app.container.querySelector('form ~ [data-inbox-first-booking]')).toBe(hint);
    await click(linkButton(section(app.container)!, dup.doc_no));
    const dialog = openDialog();
    const hints = dialog.querySelector('[data-inbox-link-hints]')!;
    expect(hints.textContent).toContain(t('inbox.link.final', { docNo: dup.doc_no }));
    expect(hints.textContent!.includes(t('inbox.link.cutoff'))).toBe(hint);
    if (hint) expect(button(hints, t('inbox.book.checkCutoff')).getAttribute('href')).toBe('/inbox#quelle-spenden');
    expect(hints.compareDocumentPosition(dialog.querySelector('[data-inbox-link-entry]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(controls(dialog)).toContain(t('inbox.link.help'));
    const confirm = button(dialog, t('inbox.link.confirm'));
    expect(confirm.className).not.toContain('destructive');
    let release!: () => void;
    inbox.hold = new Promise((r) => (release = r));
    await click(confirm);
    await click(confirm);
    expect((button(dialog, t('action.cancel')) as HTMLButtonElement).disabled).toBe(true);
    inbox.hold = null;
    release();
    await until(() => app.path() === '/inbox' && app.text().includes(t('inbox.link.done', { docNo: dup.doc_no })));
    expect(inbox.callsTo('POST', /match$/).map((c) => c.body)).toEqual([{ payload_sha256: '7'.repeat(64), entry_id: dup.id }]);
  });
});

describe('refusals', () => {
  it('every code of linking and the steps has its own text with what to do next, and loads anew', () => {
    for (const code of ['entry_mismatch', 'entry_linked', 'reverse_first', 'use_match']) {
      const key = inboxErrorKey(new ApiError(409, code));
      expect(key).toBe(`inbox.error.${code}`);
      expect(needsReload(new ApiError(409, code))).toBe(true);
      expect(t(key)).toMatch(/[Ww]ähle|Schritt/);
    }
  });

  it.each(['entry_mismatch', 'entry_linked'])('%s closes the question, says why beside the cards and loads the proposal anew', async (code) => {
    const dup = server.addEntry({ account_id: 'acc-bank', booked_on: '2026-11-21', amount_cents: 11127, text: 'Von Hand' });
    inbox.items = [proposal(9, {}, { duplicates: [{ id: dup.id, doc_no: dup.doc_no, account_id: 'acc-bank', booked_on: dup.booked_on }] })];
    const app = await openEntry(9);
    const loads = inbox.callsTo('GET', '/api/inbox/9').length;
    inbox.failNext('POST', /match$/, 409, code);
    await click(linkButton(section(app.container)!, dup.doc_no));
    await click(button(openDialog(), t('inbox.link.confirm')));
    await until(() => !!section(app.container)?.querySelector('[role="alert"]'));
    expect(section(app.container)!.querySelector('[role="alert"]')!.textContent).toBe(t(`inbox.error.${code}`));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await until(() => inbox.callsTo('GET', '/api/inbox/9').length > loads);
  });

  it('reverse_first after a booking shows beside the steps', async () => {
    const { e, p } = booked(10);
    e.reversed_by_id = 'r-stale';
    inbox.items = [p];
    // The page saw step 1 done; meanwhile the server knows better.
    const app = await openEntry(10);
    await until(() => !!app.container.querySelector('form'));
    inbox.failNext('POST', /book$/, 409, 'reverse_first', { entry_id: p.proposal.reverse!.entry_id });
    await submit(app.container, t('inbox.book.submit'));
    await until(() => !!steps(app.container)?.querySelector('[role="alert"]'));
    expect(steps(app.container)!.querySelector('[role="alert"]')!.textContent).toBe(t('inbox.error.reverse_first'));
  });

  it('use_match while linking the reversal shows beside the steps', async () => {
    const { e, p } = booked(11, { reverses: OTHER });
    inbox.items = [p];
    const app = await openEntry(11);
    await click(button(step(app.container, 1), t('inbox.steps.reverse')));
    await submit(openDialog(), t('reverse.submit'));
    await until(() => !!step(app.container, 2).querySelector('[data-inbox-candidate] button'));
    inbox.failNext('POST', /match$/, 409, 'use_match');
    await click(step(app.container, 2).querySelector('[data-inbox-candidate] button'));
    await click(button(openDialog(), t('inbox.link.confirm')));
    await until(() => !!steps(app.container)?.querySelector('[role="alert"]'));
    expect(steps(app.container)!.querySelector('[role="alert"]')!.textContent).toBe(t('inbox.error.use_match'));
    expect(e.reversed_by_id).not.toBeNull();
  });
});

describe('a changed entry', () => {
  it('open → reversed (201) → the booking form; the reason is filled and can change', async () => {
    const { e, p } = booked(12);
    inbox.items = [p];
    const app = await openEntry(12);
    const s = steps(app.container)!;
    expect(s.textContent).toContain(t('inbox.steps.title.changed'));
    await until(() => step(app.container, 1).textContent!.includes(t('inbox.steps.reverseTitle', { docNo: e.doc_no })));
    expect(step(app.container, 1).getAttribute('data-state')).toBe('open');
    expect(step(app.container, 2).getAttribute('data-state')).toBe('locked');
    expect(app.container.querySelector('form')).toBeNull();
    expect(controls(app.container)).toEqual(expect.arrayContaining([t('inbox.ignore.open'), t('inbox.steps.later')]));
    await click(button(step(app.container, 1), t('inbox.steps.reverse')));
    const dialog = openDialog();
    expect(field(dialog, t('reverse.reason')).value).toBe(t('inbox.steps.reasonChanged', { source: 'Spenden' }));
    await type(field(dialog, t('reverse.reason')), 'Betrag in der Quelle korrigiert');
    await submit(dialog, t('reverse.submit'));
    await until(() => step(app.container, 1).getAttribute('data-state') === 'done');
    expect(server.entries.find((x) => x.reverses_id === e.id)?.text).toBe('Betrag in der Quelle korrigiert');
    const reversal = server.entries.find((x) => x.reverses_id === e.id)!;
    await until(() => step(app.container, 1).textContent!.includes(t('inbox.steps.reverseDone', { docNo: reversal.doc_no })));
    expect(s.querySelector('[role="status"]')!.textContent).toContain(t('inbox.steps.reversed', { docNo: reversal.doc_no }));
    expect(step(app.container, 2).getAttribute('data-state')).toBe('open');
    await until(() => !!app.container.querySelector('form'));
    expect(section(app.container)).not.toBeNull();
  });

  it('with four eyes the reversal waits (202): who confirms where, no form; expired it is open again', async () => {
    server.settings.four_eyes = true;
    const { e, p } = booked(13);
    inbox.items = [p];
    const app = await openEntry(13);
    await click(button(step(app.container, 1), t('inbox.steps.reverse')));
    await submit(openDialog(), t('reverse.request'));
    await until(() => step(app.container, 1).getAttribute('data-state') === 'waiting');
    const one = step(app.container, 1);
    // The next step for the one who asked: who learns of it, where it waits (the sentence of every approval).
    expect(one.textContent).toContain(t('inbox.steps.waiting', { notice: t('approvalNotice.sent') }));
    expect(button(one, t('inbox.steps.toApprovals')).getAttribute('href')).toBe('/approvals');
    expect(queryButton(one, t('inbox.steps.reverse'))).toBeUndefined();
    expect(steps(app.container)!.querySelector('[role="status"]')!.textContent).toContain(t('inbox.steps.requested', { notice: t('approvalNotice.sent') }));
    expect(app.container.querySelector('form')).toBeNull();
    // The approval expires: step 1 is open again.
    server.approvals.find((a) => a.object_id === e.id)!.state = 'EXPIRED';
    const again = await openEntry(13);
    await until(() => step(again.container, 1).getAttribute('data-state') === 'open');
    expect(queryButton(step(again.container, 1), t('inbox.steps.reverse'))).toBeDefined();
  });

  it.each([
    [true, 'approvalNotice.sent'],
    [false, 'approvalNotice.tell'],
  ] as const)('waiting with notifications reaching the role %s says %s', async (reaches, key) => {
    server.settings.four_eyes = true;
    server.approvalNotice = reaches;
    const { p } = booked(18);
    inbox.items = [p];
    const app = await openEntry(18);
    await click(button(step(app.container, 1), t('inbox.steps.reverse')));
    await submit(openDialog(), t('reverse.request'));
    await until(() => step(app.container, 1).getAttribute('data-state') === 'waiting');
    expect(steps(app.container)!.querySelector('[role="status"]')!.textContent).toContain(t('inbox.steps.requested', { notice: t(key) }));
    // Opened later, the page says the same.
    const again = await openEntry(18);
    await until(() => step(again.container, 1).getAttribute('data-state') === 'waiting');
    expect(step(again.container, 1).querySelector('[data-inbox-step-waiting]')!.textContent).toBe(t('inbox.steps.waiting', { notice: t(key) }));
  });

  it('a reader sees step 1 waiting from approval_pending without the id of the approval, with the link to the approvals', async () => {
    server.rights = [RIGHT_READ];
    const { e, p } = booked(21);
    server.addApproval({ object_id: e.id });
    inbox.items = [p];
    const app = await openEntry(21);
    await until(() => step(app.container, 1).getAttribute('data-state') === 'waiting');
    expect(inbox.items[0]!.proposal.reverse).toMatchObject({ approval_id: null, approval_pending: true });
    const one = step(app.container, 1);
    expect(one.querySelector('[data-inbox-step-waiting]')).not.toBeNull();
    expect(button(one, t('inbox.steps.toApprovals')).getAttribute('href')).toBe('/approvals');
    expect(queryButton(one, t('inbox.steps.reverse'))).toBeUndefined();
  });

  it('the state of a step stands apart from its number', async () => {
    const { p } = booked(19);
    inbox.items = [p];
    const app = await openEntry(19);
    await until(() => !!step(app.container, 1).querySelector('[data-inbox-step-state]'));
    expect(step(app.container, 1).querySelector('[data-inbox-step-state]')!.textContent).toBe(t('inbox.steps.state.open'));
    expect(step(app.container, 2).querySelector('[data-inbox-step-state]')!.textContent).toBe(t('inbox.steps.state.locked'));
  });

  it('says why "Stornieren" is off when the booked entry cannot be loaded', async () => {
    inbox.items = [proposal(20, {}, { reverse: { entry_id: '00000000-0000-4000-8000-0000000000aa', reversed_by_id: null, approval_id: null, approval_pending: false } })];
    const app = await openEntry(20);
    await until(() => !!step(app.container, 1).querySelector('[data-inbox-step-no-entry]'));
    expect(step(app.container, 1).querySelector('[data-inbox-step-no-entry]')!.textContent).toBe(t('inbox.steps.noEntry'));
    expect((button(step(app.container, 1), t('inbox.steps.reverse')) as HTMLButtonElement).disabled).toBe(true);
  });

  it('in a closed year it advises the correction by hand', async () => {
    const { p } = booked(14);
    server.years = server.years.map((y) => (y.year === 2026 ? { ...y, state: 'CLOSED' } : y));
    inbox.items = [p];
    const app = await openEntry(14);
    await until(() => step(app.container, 1).getAttribute('data-state') === 'closed');
    expect(step(app.container, 1).textContent).toContain(t('inbox.steps.closed'));
    expect(queryButton(step(app.container, 1), t('inbox.steps.reverse'))).toBeUndefined();
    expect(controls(app.container)).toContain(t('inbox.ignore.open'));
  });
});

describe('a reversal of the source', () => {
  it('after the reversal "Mit dem Storno verknüpfen" links the reversal', async () => {
    const { e, p } = booked(15, { reverses: OTHER });
    inbox.items = [p];
    const app = await openEntry(15);
    expect(steps(app.container)!.textContent).toContain(t('inbox.steps.title.reversed'));
    expect(step(app.container, 2).textContent).toContain(t('inbox.steps.linkTitle'));
    expect(step(app.container, 2).textContent).toContain(t('inbox.steps.linkLocked'));
    await click(button(step(app.container, 1), t('inbox.steps.reverse')));
    expect(field(openDialog(), t('reverse.reason')).value).toBe(t('inbox.steps.reasonReversed', { source: 'Spenden' }));
    await submit(openDialog(), t('reverse.submit'));
    const reversal = await (async () => {
      await until(() => !!server.entries.find((x) => x.reverses_id === e.id));
      return server.entries.find((x) => x.reverses_id === e.id)!;
    })();
    await until(() => !!step(app.container, 2).querySelector(`[data-inbox-candidate="${reversal.doc_no}"] button`));
    // Which reversal is which: the one in the cash book cancels the first entry, the one of the source gets linked.
    expect(step(app.container, 2).querySelector('[data-inbox-step-link-text]')!.textContent).toBe(t('inbox.steps.linkOpen', { docNo: reversal.doc_no }));
    expect(linkButton(step(app.container, 2), reversal.doc_no).textContent).toBe(t('inbox.link.linkLabel', { docNo: reversal.doc_no }));
    // Never a booking form for a reversal of the source.
    expect(app.container.querySelector('form')).toBeNull();
    await click(linkButton(step(app.container, 2), reversal.doc_no));
    await click(button(openDialog(), t('inbox.link.confirm')));
    await until(() => app.path() === '/inbox');
    expect(inbox.callsTo('POST', /match$/)[0]!.body).toEqual({ payload_sha256: '5'.repeat(64), entry_id: reversal.id });
  });

  it('without a booked earlier entry it advises the cash book and "ändert nichts"', async () => {
    inbox.items = [proposal(16, { reverses: OTHER })];
    const app = await openEntry(16);
    expect(app.container.querySelector('[data-inbox-no-booked]')!.textContent).toBe(t('inbox.steps.noBooked'));
    expect(steps(app.container)).toBeNull();
    expect(controls(app.container)).toContain(t('inbox.ignore.open'));
  });

  it('a reader sees the steps and their state without a button', async () => {
    server.rights = [RIGHT_READ];
    const { e, p } = booked(17, { reverses: OTHER });
    server.entries.push({ ...e, id: 'r-17', doc_no: 'K1-2026-0099', reverses_id: e.id, kind: 'OUT' });
    e.reversed_by_id = 'r-17';
    inbox.items = [p];
    const app = await openEntry(17);
    await until(() => !!step(app.container, 2).querySelector('[data-inbox-candidate="K1-2026-0099"]'));
    expect(step(app.container, 1).getAttribute('data-state')).toBe('done');
    expect(steps(app.container)!.textContent).toContain(t('inbox.steps.readOnly'));
    expect(steps(app.container)!.querySelector('[data-inbox-candidate] button')).toBeNull();
    for (const name of [t('inbox.steps.reverse'), t('inbox.ignore.open'), t('inbox.steps.later'), t('inbox.link.search')]) expect(controls(app.container)).not.toContain(name);
  });
});

describe('texts and help', () => {
  it('the old advice "mit „ändert nichts“ ignorieren" stands only where nothing is booked', () => {
    const all = JSON.stringify(de.inbox);
    expect(all.split('„ändert nichts“')).toHaveLength(2);
    expect(t('inbox.steps.noBooked')).toContain('„ändert nichts“');
    expect(helpEntscheidenDe).not.toContain('„ändert nichts“');
    expect(helpLinkDe.split('„ändert nichts“')).toHaveLength(2);
    expect(helpLinkDe.slice(helpLinkDe.indexOf('{#storno}'))).toContain('„ändert nichts“');
  });

  it('has the sections the page links to, at most 60 lines, no paragraph broken over lines, without "Kern", "Fassung", "Cursor", "Vertrag", "Versuch"', () => {
    for (const help of [helpLinkDe, helpLinkEn]) {
      for (const s of ['verknuepfen', 'suche', 'geaendert', 'storno', 'freigabe']) expect(help).toContain(`{#${s}}`);
      expect(help.split('\n').length).toBeLessThanOrEqual(60);
      // Every line of text stands on its own: a paragraph is one line.
      const lines = help.split('\n');
      for (let i = 1; i < lines.length; i++) {
        const prose = (l: string) => l.trim() !== '' && !/^(#|-|\d+\.)/.test(l.trim());
        expect(prose(lines[i]!) && prose(lines[i - 1]!), lines[i]).toBe(false);
      }
    }
    expect(helpLinkDe).not.toMatch(/Kern|Fassung|Cursor|Vertrag|Versuch/);
    expect(helpEntscheidenDe).toContain('/hilfe/finanzen-eingangskorb-verknuepfen#');
    expect(helpEntscheidenDe).not.toContain('späteren Version');
  });
});
