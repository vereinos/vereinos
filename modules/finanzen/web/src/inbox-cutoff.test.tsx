import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-eingangskorb.md?raw';
import helpDecideDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-entscheiden.md?raw';
import helpLinkDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-verknuepfen.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-eingangskorb.md?raw';
import helpDecideEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-entscheiden.md?raw';
import helpLinkEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-verknuepfen.md?raw';
import { cutoffLines } from './components/inbox-cutoff';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { inboxErrorKey } from './lib/inbox';
import { resetWizardDismissed } from './lib/inbox-hint';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type Rendered, type, until } from './test/helpers';
import { InboxFake, proposal, source } from './test/inbox-fake';
import { REOPEN_WHY, RIGHT_BOOK, RIGHT_READ } from './types';

const t = createI18n('de').t;
const tEn = createI18n('en').t;

let server: FakeServer;
let inbox: InboxFake;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK];
  inbox = new InboxFake(server);
  resetWizardDismissed();
});
afterEach(() => resetWizardDismissed());

async function open(path = '/inbox'): Promise<Rendered> {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('h1') && !app.text().includes(t('state.loading')));
  return app;
}

async function openEntry(n: number): Promise<Rendered> {
  const app = await open(`/inbox/${n}`);
  await until(() => app.text().includes(t('inbox.entry.data')));
  return app;
}

const card = (root: ParentNode, module: string) => root.querySelector<HTMLElement>(`[data-inbox-source="${module}"]`)!;

describe('texts', () => {
  it('says what works now and until when, instead of a vague "for now"', () => {
    for (const text of [JSON.stringify(de.inbox), helpDe, helpDecideDe]) expect(text).not.toMatch(/\bderzeit\b/);
    for (const text of [JSON.stringify(en.inbox), helpEn, helpDecideEn]) expect(text).not.toMatch(/currently|for now/i);
    for (const key of ['inbox.wizard.cutoff.fixed', 'inbox.wizard.check.intro']) expect(t(key)).toContain('gebucht oder verknüpft');
    expect(t('inbox.ignore.final')).toContain('zurücknehmen');
    expect(t('inbox.conflict.ignoreHint')).toContain('zurücknehmen');
  });

  it('says the rule and its exception in one wording everywhere, without saying the same twice the other way round', () => {
    const rule = 'Der Stichtag lässt sich ändern, solange von der Quelle nichts gebucht oder verknüpft ist.';
    const exception = 'Eine stornierte Buchung zählt weiter mit: Dann steht er fest.';
    const ruleEn = 'The cutoff can be changed as long as nothing from the source is booked or linked.';
    const exceptionEn = 'A reversed booking still counts: then it stays fixed.';
    for (const key of ['inbox.wizard.cutoff.fixed', 'inbox.wizard.check.intro', 'inbox.cutoff.intro']) {
      expect(t(key, { name: 'Spenden' })).toContain(`${rule} ${exception}`);
      expect(tEn(key, { name: 'Donations' })).toContain(`${ruleEn} ${exceptionEn}`);
    }
    // Where room is short (booking form, question before a link): the rule alone, beside "Stichtag prüfen oder ändern".
    expect(t('inbox.link.cutoff')).toBe(rule);
    expect(tEn('inbox.link.cutoff')).toBe(ruleEn);
    expect(t('inbox.reopen.beforeCutoff')).toContain(rule);
    expect(tEn('inbox.reopen.beforeCutoff')).toContain(ruleEn);
    for (const help of [helpDe, helpLinkDe]) expect(help).toContain(exception);
    for (const help of [helpEn, helpLinkEn]) expect(help).toContain(exceptionEn);
    expect(helpDe).toContain(rule);
    expect(helpEn).toContain(ruleEn);
    // A fixed cutoff says why; only links can be removed again.
    for (const key of ['inbox.cutoff.fixed', 'inbox.reopen.beforeCutoffFixed']) {
      expect(t(key)).toContain('stornierte Buchung');
      expect(tEn(key)).toContain('reversed booking');
    }
    expect(t('inbox.cutoff.fixedLinked')).toContain('letzte Verknüpfung');
    expect(tEn('inbox.cutoff.fixedLinked')).toContain('last link');
    for (const text of [JSON.stringify(de.inbox), helpDe, helpDecideDe, helpLinkDe]) {
      expect(text).not.toMatch(/Solange [^."]*Solange|nach einem Storno weiterhin|solange kein Vorschlag|nach der ersten Buchung|bis der erste/);
    }
    for (const text of [JSON.stringify(en.inbox), helpEn, helpDecideEn, helpLinkEn]) {
      expect(text).not.toMatch(/As long as [^."]*As long as|stays fixed after a reversal|as long as no suggestion|after the first booking/);
    }
    // When the list is complete: at the next fetch, daily or at once with the button of the cards.
    for (const key of ['inbox.cutoff.again', 'inbox.cutoff.doneFetch']) {
      expect(t(key, { name: 'Spenden' })).toContain(`„${t('inbox.sources.fetch')}“`);
      expect(tEn(key, { name: 'Donations' })).toContain(`“${tEn('inbox.sources.fetch')}”`);
    }
  });

  it('has a text for every code and every why, in German and English', () => {
    for (const code of ['source_booked', 'not_ignored', 'not_reopenable']) {
      const key = inboxErrorKey(new ApiError(409, code));
      expect(key).toBe(`inbox.error.${code}`);
      expect(t(key)).not.toBe(key);
      expect(tEn(key)).not.toBe(key);
    }
    for (const why of REOPEN_WHY) {
      const key = inboxErrorKey(new ApiError(409, 'not_reopenable', undefined, undefined, undefined, undefined, why));
      expect(key).toBe(`inbox.reopen.why.${why}`);
      expect(t(key)).not.toBe(key);
      expect(tEn(key)).not.toBe(key);
    }
    expect(inboxErrorKey(new ApiError(409, 'not_ignored', undefined, undefined, undefined, undefined, 'before_cutoff'))).toBe('inbox.reopen.why.before_cutoff');
    expect(inboxErrorKey(new ApiError(409, 'not_reopenable', undefined, undefined, undefined, undefined, 'weird'))).toBe('inbox.error.not_reopenable');
  });

  it('names what a change does, one line per kind, and says so when nothing changes', () => {
    expect(cutoffLines({ cutoff_on: 'x', ignored: 12, reopened: 5, superseded: 0 }).map((l) => t(l.key, { count: l.count }))).toEqual([
      '12 offene Vorschläge verschwinden aus der Liste und stehen unter „Ignoriert“ (vor dem Stichtag).',
      '5 ältere Einträge werden wieder vorgeschlagen.',
    ]);
    expect(cutoffLines({ cutoff_on: 'x', ignored: 0, reopened: 1, superseded: 1 }).map((l) => t(l.key, { count: l.count }))).toEqual([
      '1 älterer Eintrag wird wieder vorgeschlagen.',
      t('inbox.cutoff.superseded_one'),
    ]);
    expect(cutoffLines({ cutoff_on: 'x', ignored: 0, reopened: 0, superseded: 0 })).toEqual([{ key: 'inbox.cutoff.nothing' }]);
  });

  it('keeps the help short, with the new sections in both languages', () => {
    for (const [text, anchor] of [
      [helpDe, 'stichtag'],
      [helpEn, 'stichtag'],
      [helpDecideDe, 'zuruecknehmen'],
      [helpDecideEn, 'zuruecknehmen'],
    ] as const) {
      expect(text).toContain(`{#${anchor}}`);
      expect(text.split('\n').length).toBeLessThanOrEqual(60);
    }
    // One section on the cutoff, its change included.
    for (const text of [helpDe, helpEn]) expect(text).not.toContain('{#stichtag-aendern}');
  });
});

describe('changing the cutoff', () => {
  it('shows "Stichtag ändern" only with Buchen and a cutoff not fixed; a fixed one says why', async () => {
    inbox.sources = [source(), source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, cutoff_fixed: true })];
    const app = await open();
    expect(queryButton(card(app.container, 'spenden'), t('inbox.cutoff.openLabel', { name: 'Spenden' }))).toBeDefined();
    expect(queryButton(card(app.container, 'beitraege'), t('inbox.cutoff.openLabel', { name: 'Beiträge' }))).toBeUndefined();
    expect(card(app.container, 'beitraege').textContent).toContain(t('inbox.cutoff.fixed'));
    expect(card(app.container, 'spenden').textContent).not.toContain(t('inbox.cutoff.fixed'));

    server.rights = [RIGHT_READ];
    const reader = await open();
    expect(controls(reader.container)).not.toContain(t('inbox.cutoff.openLabel', { name: 'Spenden' }));
    expect(card(reader.container, 'beitraege').textContent).toContain(t('inbox.cutoff.fixed'));
  });

  it('a cutoff fixed by links only says that removing the last link frees it', async () => {
    inbox.sources = [source({ counts: { NEW: 1, MATCHED: 2 }, cutoff_fixed: true })];
    const app = await open();
    const fixed = card(app.container, 'spenden').querySelector('[data-inbox-cutoff-fixed]')!;
    expect(fixed.textContent).toBe(t('inbox.cutoff.fixedLinked'));
    inbox.sources = [source({ counts: { BOOKED: 1, MATCHED: 2 }, cutoff_fixed: true })];
    const booked = await open();
    expect(card(booked.container, 'spenden').querySelector('[data-inbox-cutoff-fixed]')!.textContent).toBe(t('inbox.cutoff.fixed'));
  });

  it('asks with the numbers of the preview, changes nothing before, then changes and says what it did', async () => {
    inbox.sources = [source()];
    inbox.cutoffChange = { ignored: 12, reopened: 5, superseded: 1 };
    const app = await open();
    await click(button(card(app.container, 'spenden'), t('inbox.cutoff.openLabel', { name: 'Spenden' })));
    let dialog = openDialog();
    // The hint stands first, before the field.
    expect(dialog.querySelector('[data-inbox-cutoff-intro]')?.compareDocumentPosition(field(dialog, t('inbox.cutoff.label')))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(field(dialog, t('inbox.cutoff.label')).value).toBe('2026-01-01');
    expect(dialog.textContent).toContain(t('inbox.cutoff.effect'));
    await submit(dialog, t('inbox.cutoff.next'));
    expect(dialog.textContent).toContain(t('inbox.cutoff.same'));
    expect(inbox.callsTo('POST', /cutoff$/)).toEqual([]);
    await type(field(dialog, t('inbox.cutoff.label')), '2025-06-01');
    await submit(dialog, t('inbox.cutoff.next'));
    await until(() => !!document.querySelector('[data-inbox-cutoff-lines]')?.textContent);
    dialog = openDialog();
    const text = plain(dialog.textContent ?? '');
    expect(text).toContain(t('inbox.cutoff.askTitle', { day: '01.06.2025' }));
    expect(text).toContain('12 offene Vorschläge verschwinden aus der Liste');
    expect(text).toContain('5 ältere Einträge werden wieder vorgeschlagen.');
    expect(text).toContain(t('inbox.cutoff.superseded_one'));
    expect(text).toContain(t('inbox.cutoff.again', { name: 'Spenden' }));
    expect(inbox.callsTo('POST', /cutoff$/).map((c) => c.body)).toEqual([{ cutoff_on: '2025-06-01', preview: true }]);
    expect(inbox.sources[0]!.cutoff_on).toBe('2026-01-01');
    // The confirm button loses nothing: not red.
    expect(button(dialog, t('inbox.cutoff.confirm')).className).not.toMatch(/destructive/);
    await click(button(dialog, t('inbox.cutoff.confirm')));
    await until(() => app.text().includes(t('inbox.cutoff.done', { name: 'Spenden', day: '01.06.2025' })));
    expect(inbox.callsTo('POST', /cutoff$/).map((c) => c.body)).toEqual([
      { cutoff_on: '2025-06-01', preview: true },
      { cutoff_on: '2025-06-01', preview: false },
    ]);
    expect(app.text()).toContain('5 ältere Einträge sind wieder offen.');
    expect(app.text()).toContain(t('inbox.cutoff.doneFetch', { name: 'Spenden' }));
    expect(inbox.sources[0]!.cutoff_on).toBe('2025-06-01');
    expect(document.querySelector('dialog[open]')).toBeNull();
    // "Jetzt abholen" in the message reads the source at once.
    const message = [...app.container.querySelectorAll<HTMLElement>('[role="status"]')].find((s) => s.textContent?.includes(t('inbox.cutoff.doneFetch', { name: 'Spenden' })))!;
    await click(button(message, t('inbox.sources.fetchLabel', { name: 'Spenden' })));
    await until(() => inbox.callsTo('POST', '/api/inbox/fetch').length === 1);
    expect(inbox.callsTo('POST', '/api/inbox/fetch').map((c) => c.body)).toEqual([{ module: 'spenden' }]);
    await until(() => app.text().includes(t('inbox.fetch.title')));
  });

  it('a refusal of the preview stays in the dialog; one after the question stands on the page, and the sources load anew', async () => {
    inbox.sources = [source()];
    const app = await open();
    await click(button(card(app.container, 'spenden'), t('inbox.cutoff.openLabel', { name: 'Spenden' })));
    const dialog = openDialog();
    inbox.failNext('POST', /cutoff$/, 400, 'invalid_cutoff');
    await type(field(dialog, t('inbox.cutoff.label')), '2020-01-01');
    await submit(dialog, t('inbox.cutoff.next'));
    await until(() => dialog.textContent!.includes(t('inbox.error.invalid_cutoff')));
    await type(field(dialog, t('inbox.cutoff.label')), '2025-06-01');
    await submit(dialog, t('inbox.cutoff.next'));
    await until(() => !!document.querySelector('[data-inbox-cutoff-lines]')?.textContent);
    expect(openDialog().textContent).toContain(t('inbox.cutoff.nothing'));
    inbox.failNext('POST', /cutoff$/, 409, 'source_booked');
    const loads = inbox.callsTo('GET', '/api/inbox/sources').length;
    await click(button(openDialog(), t('inbox.cutoff.confirm')));
    await until(() => app.text().includes(t('inbox.error.source_booked')));
    await until(() => inbox.callsTo('GET', '/api/inbox/sources').length > loads);
    expect(document.querySelector('dialog[open]')).toBeNull();
  });
});

describe('the first booking of a source', () => {
  it('says beforehand that it fixes the cutoff, with a link to the source; no extra question', async () => {
    inbox.sources = [source()];
    inbox.items = [proposal(31)];
    const app = await openEntry(31);
    await until(() => !!app.container.querySelector('[data-inbox-first-booking]'));
    const hint = app.container.querySelector<HTMLElement>('[data-inbox-first-booking]')!;
    expect(hint.textContent).toContain(t('inbox.link.cutoff'));
    expect(button(hint, t('inbox.book.checkCutoff')).getAttribute('href')).toBe('/inbox#quelle-spenden');
    // Not a lock: "Buchen" works as before.
    expect((button(app.container, t('inbox.book.submit')) as HTMLButtonElement).disabled).toBe(false);
  });

  it('is silent once the cutoff is fixed', async () => {
    inbox.sources = [source({ cutoff_fixed: true })];
    inbox.items = [proposal(32)];
    const app = await openEntry(32);
    await until(() => controls(app.container).includes(t('inbox.book.submit')));
    expect(app.container.querySelector('[data-inbox-first-booking]')).toBeNull();
  });
});

describe('taking back an ignore', () => {
  it('asks first, then the proposal is open again and the page loads anew', async () => {
    inbox.sources = [source()];
    inbox.items = [proposal(21, { state: 'IGNORED', reason: 'not_ours', decided_at: '2026-11-24T08:00:00Z', reopen: 'ok' }, { locked: 'decided' })];
    const app = await openEntry(21);
    expect(app.text()).toContain(t('inbox.reopen.hint'));
    expect(app.text()).not.toContain(t('inbox.entry.block.decided'));
    expect(controls(app.container)).not.toContain(t('inbox.book.submit'));
    await click(button(app.container, t('inbox.reopen.open')));
    const dialog = openDialog();
    expect(dialog.textContent).toContain(t('inbox.reopen.ask'));
    expect(inbox.callsTo('POST', /reopen$/)).toEqual([]);
    const loads = inbox.callsTo('GET', '/api/inbox/21').length;
    await click(button(dialog, t('inbox.reopen.confirm')));
    await until(() => app.text().includes(t('inbox.reopen.done')));
    expect(inbox.callsTo('POST', '/api/inbox/21/reopen').map((c) => c.body)).toEqual([{}]);
    expect(inbox.callsTo('GET', '/api/inbox/21').length).toBeGreaterThan(loads);
    await until(() => controls(app.container).includes(t('inbox.book.submit')));
    expect(controls(app.container)).not.toContain(t('inbox.reopen.open'));
  });

  it('an ignored conflict says the conflict opens again', async () => {
    inbox.items = [proposal(22, { state: 'IGNORED', reason: 'conflict', decided_at: '2026-11-24T08:00:00Z', reopen: 'ok' }, { locked: 'decided' })];
    const app = await openEntry(22);
    await click(button(app.container, t('inbox.reopen.open')));
    expect(openDialog().textContent).toContain(t('inbox.reopen.askConflict'));
  });

  it.each(REOPEN_WHY.filter((w) => w !== 'before_cutoff'))('%s: no button, the reason instead', async (why) => {
    inbox.items = [proposal(23, { state: 'IGNORED', reason: 'not_ours', decided_at: '2026-11-24T08:00:00Z', reopen: why }, { locked: 'decided' })];
    const app = await openEntry(23);
    expect(app.text()).toContain(t(`inbox.reopen.why.${why}`));
    expect(controls(app.container)).not.toContain(t('inbox.reopen.open'));
  });

  it('before the cutoff: a hint to the cutoff of the source, linked while it can change', async () => {
    inbox.sources = [source()];
    inbox.items = [proposal(24, { state: 'IGNORED', reason: 'before_cutoff', decided_at: '2026-11-24T08:00:00Z' }, { locked: 'decided' })];
    const app = await openEntry(24);
    expect(app.text()).toContain(t('inbox.reopen.beforeCutoff'));
    expect(controls(app.container)).not.toContain(t('inbox.reopen.open'));
    expect(button(app.container, t('inbox.reopen.toSource')).getAttribute('href')).toBe('/inbox#quelle-spenden');

    inbox.sources = [source({ cutoff_fixed: true })];
    const fixed = await openEntry(24);
    await until(() => fixed.text().includes(t('inbox.reopen.beforeCutoffFixed')));
    expect(queryButton(fixed.container, t('inbox.reopen.toSource'))).toBeUndefined();
  });

  it('a refusal stands on the page and the proposal loads anew', async () => {
    inbox.items = [proposal(25, { state: 'IGNORED', reason: 'source_error', decided_at: '2026-11-24T08:00:00Z', reopen: 'ok' }, { locked: 'decided' })];
    const app = await openEntry(25);
    await click(button(app.container, t('inbox.reopen.open')));
    inbox.failNext('POST', /reopen$/, 409, 'not_reopenable', { why: 'newer_rev' });
    const loads = inbox.callsTo('GET', '/api/inbox/25').length;
    await click(button(openDialog(), t('inbox.reopen.confirm')));
    await until(() => app.text().includes(t('inbox.reopen.why.newer_rev')));
    await until(() => inbox.callsTo('GET', '/api/inbox/25').length > loads);
  });

  it('reading only: no button, the page says it is ignored', async () => {
    server.rights = [RIGHT_READ];
    inbox.items = [proposal(26, { state: 'IGNORED', reason: 'not_ours', decided_at: '2026-11-24T08:00:00Z', reopen: 'ok' }, { locked: 'decided' })];
    const app = await openEntry(26);
    expect(controls(app.container)).not.toContain(t('inbox.reopen.open'));
    expect(app.text()).toContain(t('inbox.entry.block.ignored'));
    expect(app.text()).not.toContain(t('inbox.entry.block.decided'));
  });
});
