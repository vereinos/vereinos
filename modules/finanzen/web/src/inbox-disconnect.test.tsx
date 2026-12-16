import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import helpDe from '../../../../docs/hilfe/de/finanzen-eingangskorb-trennen.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-eingangskorb-trennen.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { inboxErrorKey, sourceProblem } from './lib/inbox';
import { resetWizardDismissed } from './lib/inbox-hint';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, type Rendered, until } from './test/helpers';
import { InboxFake, proposal, source } from './test/inbox-fake';
import { RIGHT_BOOK, RIGHT_READ } from './types';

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

const card = (root: ParentNode, module: string) => root.querySelector<HTMLElement>(`[data-inbox-source="${module}"]`)!;
const openLabel = t('inbox.disconnect.openLabel', { name: 'Spenden' });
const gone = (extra = {}) => source({ disconnected_at: '2026-11-25T10:00:00Z', counts: { IGNORED: 2 }, ...extra });

describe('texts', () => {
  it('says the rule as the cutoff does, and speaks without system words', () => {
    const rule = 'solange von der Quelle nichts gebucht oder verknüpft ist. Eine stornierte Buchung zählt weiter mit.';
    const ruleEn = 'as long as nothing from the source is booked or linked. A reversed booking still counts.';
    expect(helpDe).toContain(`Eine Quelle lässt sich trennen, ${rule}`);
    expect(helpEn).toContain(`A source can be disconnected ${ruleEn}`);
    expect(t('inbox.disconnect.blocked')).toContain('Eine stornierte Buchung zählt weiter mit.');
    expect(tEn('inbox.disconnect.blocked')).toContain('A reversed booking still counts.');
    for (const text of [JSON.stringify(de.inbox.disconnect), JSON.stringify(de.inbox.disconnected), helpDe]) {
      expect(text).not.toMatch(/Kern|Cursor|Fassung/);
    }
    for (const text of [JSON.stringify(en.inbox.disconnect), JSON.stringify(en.inbox.disconnected), helpEn]) expect(text).not.toMatch(/\bcore\b|cursor/i);
    for (const text of [helpDe, helpEn]) {
      for (const anchor of ['trennen', 'nicht-moeglich', 'wieder-anschliessen']) expect(text).toContain(`{#${anchor}}`);
      expect(text.split('\n').length).toBeLessThanOrEqual(60);
    }
    expect(t('inbox.reason.disconnected')).toBe('Quelle getrennt');
    // Back come only those ignored by disconnecting; what was ignored by hand stays (UX review 1).
    expect(t('inbox.wizard.cutoff.reconnect')).toBe(
      'Vorschläge mit dem Grund „Quelle getrennt“ kommen ab dem neuen Stichtag als offene Vorschläge zurück, außer die Quelle hat sie ersetzt oder storniert. Die vor dem Stichtag stehen unter „Ignoriert“ mit „vor dem Stichtag“. Was du selbst ignoriert hast, bleibt ignoriert. Doppelt kommt nichts.',
    );
    expect(tEn('inbox.wizard.cutoff.reconnect')).toContain('What you ignored yourself stays ignored.');
    expect(helpDe).toContain('Was du selbst ignoriert hast, bleibt ignoriert.');
    expect(helpEn).toContain('What you ignored yourself stays ignored.');
    expect(t('inbox.disconnected.meaning')).toMatch(/kommen beim Wiederanschließen zurück\.$/);
    expect(tEn('inbox.disconnected.meaning')).toMatch(/come back when you connect it again\.$/);
  });

  it('has a text for every refusal, in German and English', () => {
    for (const code of ['source_disconnected', 'source_changed', 'disconnect_booked']) {
      const key = inboxErrorKey(new ApiError(409, code));
      expect(key).toBe(`inbox.error.${code}`);
      expect(t(key)).not.toBe(key);
      expect(tEn(key)).not.toBe(key);
    }
    const why = inboxErrorKey(new ApiError(409, 'not_ignored', undefined, undefined, undefined, undefined, 'disconnected'));
    expect(why).toBe('inbox.reopen.why.disconnected');
    expect(tEn(why)).not.toBe(why);
  });

  it('a disconnected source is not disturbed, whatever it last said', () => {
    expect(sourceProblem(gone({ last_error: 'unavailable', failures: 3, reachable: false }))).toBeNull();
    expect(sourceProblem(source({ last_error: 'unavailable' }))).not.toBeNull();
  });
});

describe('disconnecting', () => {
  it('shows "Quelle trennen" only with Buchen and nothing booked or linked; else why and what to do', async () => {
    inbox.sources = [
      source(),
      source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, cutoff_fixed: true, counts: { BOOKED: 1 } }),
      source({ module: 'ehrenamt', name: { de: 'Ehrenamt', en: 'Volunteering' }, cutoff_fixed: true, counts: { MATCHED: 2 } }),
    ];
    const app = await open();
    const button0 = button(card(app.container, 'spenden'), openLabel);
    // Disconnecting loses nothing: not red.
    expect(button0.className).not.toMatch(/destructive/);
    expect(queryButton(card(app.container, 'beitraege'), t('inbox.disconnect.openLabel', { name: 'Beiträge' }))).toBeUndefined();
    const booked = card(app.container, 'beitraege').querySelector<HTMLElement>('[data-inbox-disconnect-blocked]')!;
    expect(booked.dataset.inboxDisconnectBlocked).toBe('booked');
    expect(booked.textContent).toContain(t('inbox.disconnect.blocked'));
    expect(booked.textContent).toContain(t('inbox.disconnect.blockedBooked'));
    const linked = card(app.container, 'ehrenamt').querySelector<HTMLElement>('[data-inbox-disconnect-blocked]')!;
    expect(linked.textContent).toContain(t('inbox.disconnect.blockedLinked'));
    expect(button(linked, t('inbox.disconnect.toLinked')).getAttribute('href')).toBe('/inbox?source=ehrenamt&state=MATCHED');
    expect(card(app.container, 'spenden').querySelector('[data-inbox-disconnect-blocked]')).toBeNull();

    server.rights = [RIGHT_READ];
    const reader = await open();
    expect(queryButton(reader.container, openLabel)).toBeUndefined();
    expect(reader.container.querySelector('[data-inbox-disconnect-blocked]')).toBeNull();
  });

  it.each([
    [3, '3 offene Vorschläge werden ignoriert'],
    [1, '1 offener Vorschlag wird ignoriert'],
    [0, 'Es gibt keine offenen Vorschläge.'],
  ])('asks with the number of open proposals (%i), then disconnects with it', async (n, text) => {
    inbox.sources = [source({ counts: { NEW: n }, conflicts: n === 3 ? 2 : 0 })];
    inbox.items = Array.from({ length: n }, (_, i) => proposal(i + 1));
    const app = await open();
    await click(button(card(app.container, 'spenden'), openLabel));
    const dialog = openDialog();
    const said = plain(dialog.textContent ?? '');
    expect(said).toContain(t('inbox.disconnect.askTitle', { name: 'Spenden' }));
    expect(said).toContain(text);
    expect(said).toContain(t('inbox.disconnect.after'));
    if (n === 3) expect(said).toContain(t('inbox.disconnect.conflicts', { count: 2 }));
    else expect(said).not.toContain(t('inbox.disconnect.conflicts', { count: 2 }));
    expect(button(dialog, t('inbox.disconnect.confirm')).className).not.toMatch(/destructive/);
    expect(controls(dialog)).toContain(t('action.cancel'));
    expect(inbox.callsTo('POST', /disconnect$/)).toEqual([]);
    await click(button(dialog, t('inbox.disconnect.confirm')));
    await until(() => app.text().includes(t('inbox.disconnect.done', { name: 'Spenden' })));
    expect(inbox.callsTo('POST', /disconnect$/).map((c) => c.body)).toEqual([{ open: n }]);
    expect(app.text()).toContain(n === 0 ? t('inbox.disconnect.doneNone') : t('inbox.disconnect.doneIgnored', { count: n }));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await until(() => !!card(app.container, 'spenden').querySelector('[data-inbox-disconnected-since]'));
  });

  it('a changed number stays in the question with the new number, nothing disconnected; disconnecting again sends it', async () => {
    inbox.sources = [source({ counts: { NEW: 2 } })];
    const app = await open();
    await click(button(card(app.container, 'spenden'), openLabel));
    inbox.failNext('POST', /disconnect$/, 409, 'source_changed', { open: 5 });
    await click(button(openDialog(), t('inbox.disconnect.confirm')));
    await until(() => !!document.querySelector('[data-inbox-disconnect-changed]'));
    const dialog = openDialog();
    expect(plain(dialog.textContent ?? '')).toContain(t('inbox.disconnect.changed', { count: 5 }));
    expect(plain(dialog.textContent ?? '')).toContain('5 offene Vorschläge werden ignoriert');
    expect(inbox.sources[0]!.disconnected_at).toBeNull();
    inbox.sources[0]!.counts = { NEW: 5 };
    await click(button(dialog, t('inbox.disconnect.confirm')));
    await until(() => app.text().includes(t('inbox.disconnect.doneIgnored', { count: 5 })));
    expect(inbox.callsTo('POST', /disconnect$/).map((c) => c.body)).toEqual([{ open: 2 }, { open: 5 }]);
  });

  it('a booking meanwhile says that disconnecting no longer works, not the text of the cutoff', async () => {
    inbox.sources = [source()];
    const app = await open();
    await click(button(card(app.container, 'spenden'), openLabel));
    inbox.failNext('POST', /disconnect$/, 409, 'source_booked');
    await click(button(openDialog(), t('inbox.disconnect.confirm')));
    await until(() => app.text().includes(t('inbox.error.disconnect_booked')));
    expect(app.text()).not.toContain(t('inbox.error.source_booked'));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });
});

describe('a disconnected source', () => {
  it('says since when and what it means, without "Jetzt abholen" and "Stichtag ändern"; "Alle abholen" only with a connected one', async () => {
    inbox.sources = [gone({ last_error: 'unavailable', failures: 3, conflicts: 1 })];
    const app = await open();
    const c = card(app.container, 'spenden');
    expect(c.textContent).toContain(t('inbox.disconnected.since', { date: '25.11.2026' }));
    expect(c.textContent).toContain(t('inbox.disconnected.meaning'));
    expect(c.textContent).toContain(t('inbox.disconnected.conflicts', { count: 1 }));
    expect(c.textContent).not.toContain(t('inbox.source.error.unavailable'));
    expect(queryButton(c, t('inbox.sources.fetchLabel', { name: 'Spenden' }))).toBeUndefined();
    expect(queryButton(c, t('inbox.cutoff.openLabel', { name: 'Spenden' }))).toBeUndefined();
    expect(queryButton(c, openLabel)).toBeUndefined();
    expect(queryButton(c, t('inbox.disconnected.reconnectLabel', { name: 'Spenden' }))).toBeDefined();
    expect(button(c, t('inbox.sources.showLabel', { name: 'Spenden' })).getAttribute('href')).toBe('/inbox?source=spenden&state=IGNORED');
    expect(controls(app.container)).not.toContain(t('inbox.fetchAll'));

    server.rights = [RIGHT_READ];
    const reader = await open();
    expect(queryButton(card(reader.container, 'spenden'), t('inbox.disconnected.reconnectLabel', { name: 'Spenden' }))).toBeUndefined();
  });

  it('"Wieder anschließen" opens the wizard at step 2 with the source and its cutoff; connecting sends both', async () => {
    inbox.sources = [gone({ cutoff_on: '2026-03-01' }), source({ module: 'beitraege', name: { de: 'Beiträge', en: 'Fees' } })];
    inbox.available = [];
    inbox.items = [proposal(1, { state: 'IGNORED', reason: 'disconnected' })];
    const app = await open();
    expect(controls(app.container)).toContain(t('inbox.fetchAll'));
    await click(button(card(app.container, 'spenden'), t('inbox.disconnected.reconnectLabel', { name: 'Spenden' })));
    await until(() => app.text().includes(t('inbox.wizard.cutoff.title')));
    expect(app.text()).toContain(t('inbox.wizard.step', { step: 2, steps: 3 }));
    expect(app.text()).toContain(t('inbox.wizard.cutoff.reconnect'));
    // Connecting again always works: the rule of changing the cutoff is not said here.
    expect(app.text()).not.toContain(t('inbox.wizard.cutoff.fixed'));
    expect([...app.container.querySelectorAll('a')].some((a) => a.getAttribute('href')?.endsWith('/hilfe/finanzen-eingangskorb-trennen#wieder-anschliessen'))).toBe(true);
    expect(field(app.container, t('inbox.wizard.cutoff.label')).value).toBe('2026-03-01');
    expect(controls(app.container)).toEqual(expect.arrayContaining([t('inbox.wizard.later'), t('inbox.wizard.notNow')]));
    await click(button(app.container, t('action.next')));
    await click(button(app.container, t('inbox.wizard.connect')));
    await until(() => app.text().includes(t('inbox.wizard.done', { name: 'Spenden' })));
    expect(inbox.callsTo('POST', '/api/inbox/sources').map((c) => c.body)).toEqual([{ module: 'spenden', cutoff_on: '2026-03-01' }]);
    await until(() => !card(app.container, 'spenden')?.hasAttribute('data-inbox-disconnected'));
  });

  it('a new source is not told what comes back', async () => {
    inbox.sources = [source()];
    const app = await open();
    await click(button(app.container, t('inbox.connect')));
    await click(button(app.container, t('action.next')));
    await until(() => app.text().includes(t('inbox.wizard.cutoff.title')));
    expect(app.text()).not.toContain(t('inbox.wizard.cutoff.reconnect'));
    expect(app.text()).toContain(t('inbox.wizard.cutoff.fixed'));
  });

  it('a proposal ignored by disconnecting says how it comes back, without "Zurücknehmen"', async () => {
    inbox.sources = [gone()];
    inbox.items = [proposal(7, { state: 'IGNORED', reason: 'disconnected', decided_at: '2026-11-25T10:00:00Z' }, { locked: 'decided' })];
    const app = await open('/inbox/7');
    await until(() => !!app.container.querySelector('[data-inbox-disconnected-row]'));
    const hint = app.container.querySelector<HTMLElement>('[data-inbox-disconnected-row]')!;
    expect(hint.textContent).toContain(t('inbox.reopen.disconnected'));
    expect(button(hint, t('inbox.reopen.toDisconnected')).getAttribute('href')).toBe('/inbox#quelle-spenden');
    expect(controls(app.container)).not.toContain(t('inbox.reopen.open'));
  });
});
