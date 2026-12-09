import { act } from 'react';
import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, SIGNED_IN, stubApi, warmUp } from '@/test/render';
import { type } from '@/test/members';
import { stubWebAuthn } from '@/test/webauthn';

const PATH = '/verwaltung/rundmail';
// The first test takes 4-6 times as long as the next ones (docs/tests-unter-last.md).
beforeAll(() => warmUp(PATH));
beforeEach(() => window.localStorage.clear());
const STATUS = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };

const TARGETS = {
  departments: [
    { id: 'd1', name: 'Fußball' },
    { id: 'd2', name: 'Fußball / Jugend' },
  ],
  groups: [{ id: 'g1', name: 'Vorstand' }],
  mailbox: 'ready',
  mandatory: 'club',
};

/** A department leader with core.mail.mandatory for Fußball, not for Tennis. */
const SCOPED_TARGETS = {
  departments: [
    { id: 'd1', name: 'Fußball', mandatory: true },
    { id: 'd3', name: 'Tennis', mandatory: false },
  ],
  groups: [],
  mailbox: 'ready',
  mandatory: 'departments',
};
const SCOPED_RIGHTS = { admin: false, rights: [], scoped: { 'core.mail.broadcast': ['d1', 'd3'], 'core.mail.mandatory': ['d1'] } };

const RUN = {
  id: 'r1',
  created_by: 'acc-1',
  target: { kind: 'department', id: 'd1' },
  target_name: 'Fußball',
  lang: 'de',
  status: 'sending',
  recipients: 12,
  sent: 5,
  failed: 1,
  skipped_objection: 2,
  skipped_no_address: 3,
  created_at: '2026-11-20T10:00:00Z',
  finished_at: null,
};

function setup({
  targets = TARGETS as Record<string, unknown>,
  runs = [RUN] as unknown[],
  fresh = true,
  rights,
  create,
}: { targets?: Record<string, unknown>; runs?: unknown[]; fresh?: boolean; rights?: unknown; create?: () => Response } = {}) {
  let confirmed = fresh;
  let current = runs;
  const bodies: Record<string, unknown>[] = [];
  const mock = stubApi({
    status: STATUS,
    ...(rights ? { rights } : {}),
    routes: {
      'GET /api/v1/mail/broadcasts/targets': () => jsonResponse(targets),
      'GET /api/v1/mail/broadcasts': () => jsonResponse({ runs: current }),
      'GET /api/v1/club': () => jsonResponse({ name: 'TSV Musterstadt', color: '#6750a4', guests_enabled: false }),
      'POST /api/v1/mail/broadcasts/preview': (init) => {
        bodies.push(JSON.parse(String(init?.body)) as Record<string, unknown>);
        return jsonResponse({ recipients: 12, no_address: 3, objected: 2 });
      },
      'POST /api/v1/mail/broadcasts': (init) => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        if (create) return create();
        bodies.push(JSON.parse(String(init?.body)) as Record<string, unknown>);
        current = [{ ...RUN, id: 'r2', status: 'queued', sent: 0 }, ...current];
        return jsonResponse({ id: 'r2' }, 202);
      },
      'POST /api/v1/mail/broadcasts/r1/pause': () => {
        current = current.map((r) => ({ ...(r as object), paused_at: '2026-11-20T10:03:00Z' }));
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/mail/broadcasts/r1/resume': () => {
        current = current.map((r) => ({ ...(r as object), paused_at: null }));
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/mail/broadcasts/r3/pause': () => jsonResponse({ error: 'finished' }, 409),
      'POST /api/v1/mail/broadcasts/r1/cancel': () => {
        current = current.map((r) => ({ ...(r as object), status: 'cancelled', finished_at: '2026-11-20T10:05:00Z', paused_at: null }));
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => {
        confirmed = true;
        return jsonResponse({});
      },
    },
  });
  return { mock, bodies };
}

async function open() {
  const app = await renderApp({ path: PATH });
  await flush();
  return app;
}

const main = () => document.querySelector('main')!;

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b;
}

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function typeArea(area: Element | null, value: string) {
  if (!(area instanceof HTMLTextAreaElement)) throw new Error('textarea not found');
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')?.set?.call(area, value);
    area.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

describe('club mail page', () => {
  it('explains the rules first, with "Later" and "Not now"', async () => {
    setup();
    await open();
    expect(main().querySelector('h1')?.textContent).toBe('Rundmail');
    const intro = main().querySelector('[data-intro]');
    expect(intro?.textContent).toContain('Jedes Mitglied bekommt eine eigene E-Mail.');
    expect(intro?.textContent).toContain('Einladung zur Mitgliederversammlung');
    expect(intro?.textContent).toContain('Nur mit dem Recht „Pflichtmitteilungen senden“ und nur an deine Abteilungen.');
    expect(intro?.textContent).toContain('nach 1, 5, 15 und 60 Minuten. Klappt es auch beim fünften Versuch nicht');
    expect(intro?.textContent).toContain('Anhalten und Fortsetzen: Eine laufende Rundmail kannst du jederzeit anhalten');
    expect(main().querySelector('select[name="target"]')).toBeNull();
    await click(button(main(), 'Später'));
    expect(main().querySelector('[data-intro]')).toBeNull();
    expect(main().textContent).toContain('Die Erklärung kommt beim nächsten Öffnen wieder.');
    expect(window.localStorage.getItem('vereinos.broadcastIntro')).toBeNull();
    await click(button(main(), 'Regeln anzeigen'));
    await click(button(main(), 'Jetzt nicht'));
    expect(main().textContent).toContain('Du findest sie jederzeit unter „Regeln anzeigen“.');
    expect(window.localStorage.getItem('vereinos.broadcastIntro')).toBe('dismissed');
    expect(main().querySelector('select[name="target"]')).not.toBeNull();
    expect(main().textContent).not.toContain('Kern');
  });

  it('goes target → text → preview → send, with a fresh confirmation', async () => {
    stubWebAuthn();
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const { mock, bodies } = setup({ fresh: false });
    await open();
    expect(main().textContent).toContain('Schritt 1 von 3');
    const select = main().querySelector<HTMLSelectElement>('select[name="target"]');
    expect([...select!.querySelectorAll('optgroup')].map((g) => g.label)).toEqual(['Abteilungen (mit Unterabteilungen)', 'Gruppen']);
    // Without a target the next step does not come.
    await click(button(main(), 'Weiter'));
    expect(main().textContent).toContain('Bitte wähle eine Abteilung oder Gruppe.');
    await choose(select, 'department:d1');
    await click(button(main(), 'Weiter'));
    expect(main().textContent).toContain('Schritt 2 von 3');
    expect(main().textContent).toContain('An: Fußball');
    await type(main().querySelector('input[name="subject"]'), 'Training fällt aus');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo,\nheute kein Training.');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    expect(main().textContent).toContain('Schritt 3 von 3');
    const counts = main().querySelector('[data-counts]')?.textContent;
    expect(counts).toContain('12 Mitglieder von Fußball bekommen die Rundmail.');
    expect(counts).toContain('3 Mitglieder haben keine E-Mail-Adresse und bekommen nichts.');
    expect(counts).toContain('2 Mitglieder haben Rundmails abbestellt.');
    expect(main().textContent).toContain('Wer abbestellt hat, bekommt auch diese Rundmail nicht.');
    expect(main().textContent).toContain('Du bekommst diese Rundmail als Mitglied von TSV Musterstadt, Fußball.');
    expect(main().textContent).toContain('Keine Rundmails mehr bekommen');
    // Nothing went out so far.
    expect(calls(mock).filter((c) => c === 'POST /api/v1/mail/broadcasts')).toEqual([]);

    await click(button(main(), 'Senden'));
    const confirm = openDialog();
    expect(confirm.textContent).toContain('Die Rundmail geht an 12 Mitglieder von Fußball.');
    await click(button(confirm, 'Jetzt senden'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();

    expect(calls(mock).filter((c) => c === 'POST /api/v1/mail/broadcasts')).toHaveLength(2);
    expect(bodies[0]).toEqual({ target: { kind: 'department', id: 'd1' } });
    expect(bodies[1]).toEqual({ target: { kind: 'department', id: 'd1' }, subject: 'Training fällt aus', text: 'Hallo,\nheute kein Training.', lang: 'de' });
    expect(main().querySelector('[data-message]')?.textContent).toContain('Die Rundmail ist unterwegs.');
    expect(main().querySelectorAll('[data-run]')).toHaveLength(2);
    expect(main().textContent).toContain('Schritt 1 von 3');
  });

  it('names the limit that was reached', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ create: () => jsonResponse({ error: 'rate_limited', fields: { limit: 'per_day', max: 7 } }, 429) });
    await open();
    await choose(main().querySelector<HTMLSelectElement>('select[name="target"]'), 'department:d1');
    await click(button(main(), 'Weiter'));
    await type(main().querySelector('input[name="subject"]'), 'Training fällt aus');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    await click(button(main(), 'Senden'));
    await click(button(openDialog(), 'Jetzt senden'));
    await flush();
    expect(main().textContent).toContain('Du hast in den letzten 24 Stunden schon 7 Rundmails angelegt.');
    expect(main().textContent).not.toContain('3 dürfen gleichzeitig warten');
  });

  it.each([
    ['recipients', 2000, 'höchstens 2.000 Empfänger'],
    ['queued', 4, 'Gerade warten schon 4 Rundmails'],
  ])('takes the number of the limit %s from the API', async (limit, max, text) => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ create: () => jsonResponse({ error: 'rate_limited', fields: { limit, max } }, 429) });
    await open();
    await choose(main().querySelector<HTMLSelectElement>('select[name="target"]'), 'department:d1');
    await click(button(main(), 'Weiter'));
    await type(main().querySelector('input[name="subject"]'), 'Training fällt aus');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    await click(button(main(), 'Senden'));
    await click(button(openDialog(), 'Jetzt senden'));
    await flush();
    expect(main().querySelector('[data-message]')?.textContent).toContain(text);
  });

  it('sends a mandatory notice to all members, with its own footer', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const { bodies } = setup({ rights: rightsOnly('core.mail.broadcast') });
    await open();
    const box = main().querySelector('[data-mandatory]');
    expect(box?.querySelector('label')?.textContent).toBe('Pflichtmitteilung');
    expect(box?.textContent).toContain('auch an Mitglieder, die Rundmails abbestellt haben');
    const select = () => main().querySelector<HTMLSelectElement>('select[name="target"]')!;
    expect([...select().options].map((o) => o.value)).not.toContain('club:');
    const sw = box!.querySelector<HTMLInputElement>('input[role="switch"]')!;
    await click(sw);
    expect([...select().options].find((o) => o.value === 'club:')?.textContent).toBe('Alle Mitglieder');
    await choose(select(), 'club:');
    await click(button(main(), 'Weiter'));
    expect(main().textContent).toContain('An: Alle Mitglieder');
    await type(main().querySelector('input[name="subject"]'), 'Einladung zur Mitgliederversammlung');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    expect(bodies[0]).toEqual({ target: { kind: 'club', id: '' }, mandatory: true });
    const preview = main().querySelector('[data-preview]')!;
    expect(preview.textContent).toContain('12 Mitglieder bekommen die Pflichtmitteilung.');
    expect(preview.textContent).toContain('2 Mitglieder haben Rundmails abbestellt.');
    expect(preview.querySelector('[data-objected-note]')?.textContent).toContain('bekommen diese Pflichtmitteilung trotzdem');
    const footer = preview.querySelector('[data-footer-text]')!;
    expect(footer.textContent).toBe(
      'Diese Mitteilung bekommst du als Mitglied von TSV Musterstadt nach der Satzung, auch wenn du Rundmails abbestellt hast.',
    );
    expect(footer.className).toContain('break-words');
    expect(footer.textContent).not.toContain('Link');
    await click(button(main(), 'Senden'));
    expect(openDialog().textContent).toContain('Die Pflichtmitteilung geht an 12 Mitglieder.');
    await click(button(openDialog(), 'Jetzt senden'));
    await flush();
    expect(bodies[1]).toMatchObject({ target: { kind: 'club', id: '' }, mandatory: true, subject: 'Einladung zur Mitgliederversammlung' });
  });

  it('turning the mandatory switch off drops "All members"', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup();
    await open();
    const sw = main().querySelector<HTMLInputElement>('[data-mandatory] input[role="switch"]')!;
    await click(sw);
    const select = () => main().querySelector<HTMLSelectElement>('select[name="target"]')!;
    await choose(select(), 'club:');
    await click(sw);
    expect(select().value).toBe('');
    expect([...select().options].map((o) => o.value)).not.toContain('club:');
  });

  it('offers no mandatory notice with the right only for a department', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const scoped = { admin: false, rights: [], scoped: { 'core.mail.broadcast': ['d1'] } };
    setup({ targets: { departments: [{ id: 'd1', name: 'Fußball' }], groups: [], mailbox: 'ready' }, runs: [], rights: scoped });
    await open();
    expect(main().querySelector('select[name="target"]')).not.toBeNull();
    expect(main().querySelector('[data-mandatory]')).toBeNull();
    expect(main().querySelector('[data-mandatory-unavailable]')).toBeNull();
    expect(main().textContent).not.toContain('Pflichtmitteilung');
  });

  it('says why there is no switch with core.mail.mandatory but no department with both rights', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const scoped = { admin: false, rights: [], scoped: { 'core.mail.broadcast': ['d1'], 'core.mail.mandatory': ['d3'] } };
    setup({
      targets: { departments: [{ id: 'd1', name: 'Fußball', mandatory: false }], groups: [], mailbox: 'ready', mandatory: 'none' },
      runs: [],
      rights: scoped,
    });
    await open();
    expect(main().querySelector('[data-mandatory]')).toBeNull();
    expect(main().querySelector('[data-mandatory-unavailable]')?.textContent).toBe(
      'Du hast das Recht „Pflichtmitteilungen senden“, aber für keine deiner Abteilungen zusammen mit „Rundmail senden“. Eine Pflichtmitteilung geht nur an Abteilungen, für die du beide Rechte hast; frag dafür eine Person mit Administration.',
    );
    expect(main().querySelector('select[name="target"]')).not.toBeNull();
  });

  it('offers a mandatory notice to the marked departments only, with a basis', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const { bodies } = setup({ targets: SCOPED_TARGETS, runs: [], rights: SCOPED_RIGHTS });
    await open();
    const box = main().querySelector('[data-mandatory]');
    expect(box?.querySelector('label')?.textContent).toBe('Pflichtmitteilung');
    expect(box?.textContent).toContain('Abteilungsversammlung');
    const select = () => main().querySelector<HTMLSelectElement>('select[name="target"]')!;
    const values = () => [...select().options].map((o) => o.value);
    expect(values()).toEqual(['', 'department:d1', 'department:d3']);
    await choose(select(), 'department:d3');
    await click(box!.querySelector<HTMLInputElement>('input[role="switch"]')!);
    // Tennis is not marked: it leaves the choice; "All members" never comes.
    expect(values()).toEqual(['', 'department:d1']);
    expect(select().value).toBe('');
    expect(main().textContent).not.toContain('Alle Mitglieder');
    await choose(select(), 'department:d1');
    await click(button(main(), 'Weiter'));
    const basis = main().querySelector<HTMLInputElement>('input[name="basis"]')!;
    expect(basis.placeholder).toBe('z. B. § 9 Abteilungsordnung');
    expect(main().textContent).toContain('keine Namen oder anderen Angaben zu Personen');
    await type(main().querySelector('input[name="subject"]'), 'Einladung zur Abteilungsversammlung');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo');
    // Without a basis nothing goes on.
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    expect(bodies).toEqual([]);
    expect(basis.getAttribute('aria-invalid')).toBe('true');
    expect(main().textContent).toContain('Schritt 2 von 3');
    await type(basis, '§ 9 Abteilungsordnung');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    expect(bodies[0]).toEqual({ target: { kind: 'department', id: 'd1' }, mandatory: true });
    // The footer of a department names its rules, not only the statutes.
    expect(main().querySelector('[data-footer-text]')?.textContent).toBe(
      'Diese Mitteilung bekommst du als Mitglied von TSV Musterstadt nach Satzung oder Abteilungsordnung, auch wenn du Rundmails abbestellt hast.',
    );
    await click(button(main(), 'Senden'));
    const confirm = openDialog();
    expect(confirm.textContent).toContain('Die Pflichtmitteilung geht an 12 Mitglieder von Fußball.');
    expect(confirm.querySelector('[data-confirm-objected]')?.textContent).toBe(
      '2 Mitglieder haben Rundmails abbestellt und bekommen diese Pflichtmitteilung trotzdem, wenn eine Adresse hinterlegt ist.',
    );
    await click(button(confirm, 'Jetzt senden'));
    await flush();
    expect(bodies[1]).toEqual({
      target: { kind: 'department', id: 'd1' },
      subject: 'Einladung zur Abteilungsversammlung',
      text: 'Hallo',
      lang: 'de',
      mandatory: true,
      basis: '§ 9 Abteilungsordnung',
    });
  });

  it('has its own text when a mandatory notice is forbidden within a scope', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({
      targets: SCOPED_TARGETS,
      runs: [],
      rights: SCOPED_RIGHTS,
      create: () => jsonResponse({ error: 'forbidden', rights: ['core.mail.mandatory'] }, 403),
    });
    await open();
    await click(main().querySelector<HTMLInputElement>('[data-mandatory] input[role="switch"]')!);
    await choose(main().querySelector<HTMLSelectElement>('select[name="target"]'), 'department:d1');
    await click(button(main(), 'Weiter'));
    await type(main().querySelector('input[name="basis"]'), '§ 9 Abteilungsordnung');
    await type(main().querySelector('input[name="subject"]'), 'Einladung');
    await typeArea(main().querySelector('textarea[name="text"]'), 'Hallo');
    await click(button(main(), 'Vorschau ansehen'));
    await flush();
    await click(button(main(), 'Senden'));
    await click(button(openDialog(), 'Jetzt senden'));
    await flush();
    expect(main().querySelector('[data-message]')?.textContent).toBe(
      'An diese Abteilung darfst du keine Pflichtmitteilung senden. Dafür brauchst du für sie die Rechte „Rundmail senden“ und „Pflichtmitteilungen senden“.',
    );
  });

  it('marks mandatory runs and says when mails are retried', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const retryAt = '2026-11-20T10:15:00Z';
    setup({ runs: [{ ...RUN, target: { kind: 'club', id: '' }, target_name: '', mandatory: true, retry_at: retryAt }] });
    await open();
    const run = main().querySelector('[data-run]')!;
    expect(run.textContent).toContain('Alle Mitglieder');
    expect(run.querySelector('[data-run-mandatory]')?.textContent).toBe('Pflichtmitteilung');
    const when = new Intl.DateTimeFormat('de', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(retryAt));
    expect(run.querySelector('[data-run-retry]')?.textContent).toBe(`Einige E-Mails werden ab ${when} erneut versucht.`);
  });

  it('shows neither marker nor retry for a plain run', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ runs: [{ ...RUN, mandatory: false, retry_at: null }] });
    await open();
    const run = main().querySelector('[data-run]')!;
    expect(run.querySelector('[data-run-mandatory]')).toBeNull();
    expect(run.querySelector('[data-run-retry]')).toBeNull();
  });

  it('has the new texts in English', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ runs: [{ ...RUN, mandatory: true, retry_at: '2026-11-20T10:15:00Z' }] });
    await renderApp({ path: PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(main().textContent).toContain('Mandatory notice');
    expect(main().textContent).not.toContain('Mandatory notice under the statutes');
    expect(main().textContent).toContain('Some mails will be retried from');
    expect(main().textContent).not.toMatch(/broadcast\./);
  });

  it('lists the runs with their counters and cancels an open one', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const { mock } = setup();
    await open();
    const run = main().querySelector('[data-run]');
    expect(run?.textContent).toContain('Fußball');
    expect(run?.textContent).toContain('Wird gesendet');
    expect(run?.querySelector('[data-counters]')?.textContent).toBe(
      '5 von 12 gesendet · 1 fehlgeschlagen · 2 abbestellt · 3 ohne Adresse',
    );
    await click(button(run!, 'Abbrechen'));
    await click(button(openDialog(), 'Rundmail abbrechen'));
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/mail/broadcasts/r1/cancel');
    expect(main().querySelector('[data-run]')?.textContent).toContain('Abgebrochen');
    expect([...main().querySelectorAll('[data-run] button')]).toHaveLength(0);
  });

  it('pauses and resumes an open run without asking, with the mark "Angehalten"', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const { mock } = setup({ runs: [{ ...RUN, paused_at: null }] });
    await open();
    let run = main().querySelector('[data-run]')!;
    expect(run.querySelector('[data-run-paused]')).toBeNull();
    await click(button(run, 'Anhalten'));
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/mail/broadcasts/r1/pause');
    expect(document.querySelector('dialog[open]')).toBeNull();
    run = main().querySelector('[data-run]')!;
    expect(run.querySelector('[data-run-paused]')?.textContent).toBe('Angehalten');
    expect(run.querySelector('[data-run-paused-since]')?.textContent).toContain('Nach 30 Tagen bricht VereinOS die Rundmail ab.');
    expect(main().querySelector('[data-runs-status]')?.textContent).toContain('Rundmail angehalten.');
    // A paused run can still be cancelled.
    expect(button(run, 'Abbrechen')).toBeTruthy();
    await click(button(run, 'Fortsetzen'));
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/mail/broadcasts/r1/resume');
    run = main().querySelector('[data-run]')!;
    expect(run.querySelector('[data-run-paused]')).toBeNull();
    expect(button(run, 'Anhalten')).toBeTruthy();
    expect(main().querySelector('[data-runs-status]')?.textContent).toBe('Rundmail wird fortgesetzt.');
  });

  it('says so when a run ended before it could be paused, and offers nothing for ended runs', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ runs: [{ ...RUN, id: 'r3' }, { ...RUN, id: 'r4', status: 'done', finished_at: '2026-11-20T10:05:00Z', paused_at: null }] });
    await open();
    const [open3, done] = [...main().querySelectorAll('[data-run]')] as [Element, Element];
    expect([...done.querySelectorAll('button')]).toHaveLength(0);
    await click(button(open3, 'Anhalten'));
    await flush();
    expect(main().querySelector('[data-runs-status]')?.textContent).toBe('Die Rundmail ist schon beendet.');
  });

  it('has the pause texts in English', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ runs: [{ ...RUN, paused_at: '2026-11-20T10:03:00Z' }] });
    await renderApp({ path: PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    const run = main().querySelector('[data-run]')!;
    expect(run.querySelector('[data-run-paused]')?.textContent).toBe('Paused');
    expect(button(run, 'Resume')).toBeTruthy();
  });

  it('shows only a hint without a mailbox, with a link for core.club.write', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ targets: { ...TARGETS, mailbox: 'not_configured' }, runs: [] });
    await open();
    const hint = main().querySelector('[data-mailbox-hint]');
    expect(hint?.textContent).toContain('Der Verein hat noch kein E-Mail-Postfach eingerichtet.');
    expect(hint?.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/verein/e-mail');
    expect(main().querySelector('select[name="target"]')).toBeNull();
    expect(main().querySelector('[data-no-runs]')).not.toBeNull();
  });

  it('without core.club.write the hint names the board', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    setup({ targets: { departments: [{ id: 'd1', name: 'Fußball' }], groups: [], mailbox: 'not_configured' }, runs: [], rights: rightsOnly('core.mail.broadcast') });
    await open();
    const hint = main().querySelector('[data-mailbox-hint]');
    expect(hint?.querySelector('a')).toBeNull();
    expect(hint?.textContent).toContain('Bitte eine Person mit Administration');
  });

  it('opens for a department leader with the right only for a department', async () => {
    window.localStorage.setItem('vereinos.broadcastIntro', 'dismissed');
    const scoped = { admin: false, rights: [], scoped: { 'core.mail.broadcast': ['d1'] } };
    setup({ targets: { departments: [{ id: 'd1', name: 'Fußball' }], groups: [], mailbox: 'ready' }, runs: [], rights: scoped });
    await open();
    expect(main().querySelector('[data-forbidden]')).toBeNull();
    expect(main().querySelector('select[name="target"]')).not.toBeNull();
    await renderApp({ path: '/verwaltung' });
    await flush();
    expect(main().textContent).toContain('Rundmail');
    expect(main().querySelector('[data-forbidden]')).toBeNull();
  });
});
