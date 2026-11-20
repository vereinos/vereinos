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
};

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
      'POST /api/v1/mail/broadcasts/r1/cancel': () => {
        current = current.map((r) => ({ ...(r as object), status: 'cancelled', finished_at: '2026-11-20T10:05:00Z' }));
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
    expect(intro?.textContent).toContain('Einladungen zur Mitgliederversammlung');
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
    setup({ create: () => jsonResponse({ error: 'rate_limited', fields: { limit: 'per_day' } }, 429) });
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
    expect(main().textContent).toContain('Du hast in den letzten 24 Stunden schon 5 Rundmails angelegt.');
    expect(main().textContent).not.toContain('3 dürfen gleichzeitig warten');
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
    expect(hint?.textContent).toContain('Bitte den Vorstand');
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
