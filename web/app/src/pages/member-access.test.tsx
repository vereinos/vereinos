import { afterEach, describe, expect, it, vi } from 'vitest';
import { click, flush, jsonResponse, SIGNED_IN } from '@/test/render';
import { apiMember, renderMembersApp, requests, stubMembersApi, type ApiMember } from '@/test/members';
import { stubWebAuthn } from '@/test/webauthn';

const QR = { size: 21, modules: btoa('\u0000'.repeat(56)) };
const LINK = 'http://localhost:8300/einladung#secret-token';

interface Accounts {
  accounts?: unknown[];
  invites?: unknown[];
  /** Status of both GETs, e.g. 403 without core.accounts.read. */
  status?: number;
  /** Answers POST /invites; default: 201 with LINK. */
  create?: (n: number) => Response;
  /** Answer of GET /invites/mail; without it 404 (a core from before). */
  mail?: { available: boolean; reason: string | null; address_from_scope?: boolean };
  /** The mail result the core reports for send_mail; default sent. */
  mailResult?: string;
  /** Answers of GET /invites/{id}/mail one after the other; the last repeats. */
  progress?: (() => Response)[];
}

/** Member API plus an account API with the given state. */
function stub(member: ApiMember, a: Accounts = {}) {
  const state = { accounts: a.accounts ?? [], invites: a.invites ?? [], posts: 0, polls: 0 };
  const api = stubMembersApi({
    members: [member],
    status: { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } },
    override: (method, url, init) => {
      if (!url.startsWith('/api/v1/accounts')) {
        if (url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: {} });
        if (url === '/api/v1/auth/reauth/finish') return jsonResponse({});
        return undefined;
      }
      if (a.status) return jsonResponse({ error: a.status === 403 ? 'forbidden' : 'internal' }, a.status);
      if (method === 'GET' && url === '/api/v1/accounts') return jsonResponse({ accounts: state.accounts });
      if (method === 'GET' && url === '/api/v1/accounts/invites') return jsonResponse({ invites: state.invites });
      if (method === 'GET' && url === `/api/v1/accounts/invites/mail?member_id=${member.id}` && a.mail) return jsonResponse(a.mail);
      if (method === 'POST' && url === '/api/v1/accounts/invites') {
        state.posts++;
        if (a.create) return a.create(state.posts);
        const invite = {
          id: `inv-${state.posts}`,
          member_id: member.id,
          created_at: '2026-10-22T09:00:00Z',
          expires_at: '2026-10-29T09:00:00Z',
        };
        state.invites = [invite];
        const mail = (JSON.parse(String(init?.body ?? '{}')) as { send_mail?: boolean }).send_mail ? { mail: a.mailResult ?? 'sent' } : {};
        return jsonResponse({ ...invite, link: LINK, qr: QR, ...mail }, 201);
      }
      if (method === 'GET' && /^\/api\/v1\/accounts\/invites\/[^/]+\/mail$/.test(url) && a.progress) {
        const answer = a.progress[Math.min(state.polls, a.progress.length - 1)];
        state.polls++;
        return answer!();
      }
      const revoke = /^\/api\/v1\/accounts\/invites\/(.+)$/.exec(url);
      if (method === 'DELETE' && revoke) {
        state.invites = state.invites.filter((i) => (i as { id: string }).id !== revoke[1]);
        return new Response(null, { status: 204 });
      }
      return jsonResponse({ error: 'not_found' }, 404);
    },
  });
  return { ...api, state };
}

function section(root: Element): HTMLElement | null {
  return [...root.querySelectorAll<HTMLElement>('section')].find((s) => s.querySelector('h2')?.textContent === 'Zugang zur Verwaltung') ?? null;
}

function button(root: ParentNode, text: string) {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement | undefined {
  return [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
}

describe('access to the administration on the member page', () => {
  it('is hidden without the right to read accounts', async () => {
    const m = apiMember('Erika', 'Mustermann');
    stub(m, { status: 403 });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    expect(app.text()).toContain('Mitglied bearbeiten');
    expect(section(app.container)).toBeNull();
  });

  it('invites a member and shows the link once', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m);
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    const s = section(app.container)!;
    expect(s.textContent).toContain('Kein Zugang zur Verwaltung.');
    await click(button(s, 'Einladen'));
    await flush();
    expect(requests(mock)).toContain('POST /api/v1/accounts/invites');
    const body = mock.mock.calls.find(([u, i]) => u === '/api/v1/accounts/invites' && i?.method === 'POST')?.[1]?.body;
    expect(JSON.parse(String(body))).toEqual({ member_id: m.id });

    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Einladungslink');
    const input = dialog.querySelector<HTMLInputElement>('input')!;
    expect(input.readOnly).toBe(true);
    expect(input.value).toBe(LINK);
    expect(dialog.querySelector('svg[role="img"]')?.getAttribute('aria-label')).toBe('QR-Code mit dem Einladungslink');
    expect(dialog.textContent).toContain('Der Link wird nur jetzt angezeigt. Gib ihn nur der Person selbst.');
    expect(dialog.textContent).toContain('Gültig bis');
    expect(button(dialog, 'Link kopieren')).toBeDefined();

    await click(button(dialog, 'Fertig'));
    expect(openDialog()).toBeUndefined();
    expect(app.text()).not.toContain('secret-token');
    expect(s.textContent).toContain('Eingeladen. Der Link gilt bis');
    expect(button(s, 'Neuen Link erzeugen')).toBeDefined();
    // The token never reaches a URL.
    expect(requests(mock).join('\n')).not.toContain('secret-token');
  });

  it('asks whether the link goes by mail and sends it with the language', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m, { mail: { available: true, reason: null } });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    expect(requests(mock)).not.toContain('POST /api/v1/accounts/invites');
    const ask = openDialog()!;
    expect(ask.querySelector('h2')?.textContent).toBe('Mitglied einladen');
    expect(ask.querySelector<HTMLInputElement>('input[role="switch"]')?.checked).toBe(true);
    await click(button(ask, 'Erstellen und senden'));
    await flush();
    const body = mock.mock.calls.find(([u, i]) => u === '/api/v1/accounts/invites' && i?.method === 'POST')?.[1]?.body;
    expect(JSON.parse(String(body))).toEqual({ member_id: m.id, send_mail: true, lang: 'de' });
    const done = openDialog()!;
    expect(done.querySelector('[role="status"]')?.textContent).toBe('Die Einladung ist per E-Mail an die hinterlegte Adresse gegangen.');
    expect(done.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
    expect(done.querySelector('svg[role="img"]')).not.toBeNull();
  });

  it('creates without mail when the switch is off', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m, { mail: { available: true, reason: null } });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    await click(openDialog()!.querySelector<HTMLInputElement>('input[role="switch"]')!);
    await click(button(openDialog()!, 'Link erstellen'));
    await flush();
    const body = mock.mock.calls.find(([u, i]) => u === '/api/v1/accounts/invites' && i?.method === 'POST')?.[1]?.body;
    expect(JSON.parse(String(body))).toEqual({ member_id: m.id });
    expect(openDialog()!.querySelector('[role="status"], [role="alert"]')).toBeNull();
  });

  it.each([
    { from: true, note: true, on: false },
    { from: false, note: false, on: true },
  ])('asks to check an address a department leader set (address_from_scope $from)', async ({ from, note, on }) => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m, { mail: { available: true, reason: null, address_from_scope: from } });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    const ask = openDialog()!;
    expect(ask.querySelector('[data-address-from-scope]')?.textContent ?? null).toBe(
      note ? 'Die E-Mail-Adresse hat zuletzt eine Abteilungsleitung eingetragen. Du findest sie in den Angaben des Mitglieds. Prüfe sie, bevor du den Link schickst.' : null,
    );
    expect(ask.querySelector<HTMLInputElement>('input[role="switch"]')?.checked).toBe(on);
    if (from) {
      await click(button(ask, 'Link erstellen'));
      await flush();
      const body = mock.mock.calls.find(([u, i]) => u === '/api/v1/accounts/invites' && i?.method === 'POST')?.[1]?.body;
      expect(JSON.parse(String(body))).toEqual({ member_id: m.id });
    }
  });

  it('keeps the link when the mail fails', async () => {
    const m = apiMember('Klaus', 'Kasse');
    stub(m, { mail: { available: true, reason: null }, mailResult: 'unreachable' });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    await click(button(openDialog()!, 'Erstellen und senden'));
    await flush();
    const done = openDialog()!;
    expect(done.querySelector('[role="alert"]')?.textContent).toContain('Die E-Mail wurde nicht gesendet.');
    expect(done.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
  });

  describe('mail in the background', () => {
    afterEach(() => vi.useRealTimers());

    async function sendQueued(progress: (() => Response)[]) {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
      const m = apiMember('Klaus', 'Kasse');
      const api = stub(m, { mail: { available: true, reason: null }, mailResult: 'queued', progress });
      const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
      await flush();
      await click(button(section(app.container)!, 'Einladen'));
      await flush();
      await click(button(openDialog()!, 'Erstellen und senden'));
      await flush();
      return api;
    }
    const tick = async () => {
      await vi.advanceTimersByTimeAsync(3_000);
      await flush();
      await flush();
    };
    const status = () => openDialog()!.querySelector('[data-mail-state]');
    const polls = (mock: Parameters<typeof requests>[0]) => requests(mock).filter((r) => r === 'GET /api/v1/accounts/invites/inv-1/mail').length;

    it('says it sends in the background, asks every 3 s and shows sent', async () => {
      const { mock } = await sendQueued([
        () => jsonResponse({ status: 'queued', retry_at: null }),
        () => jsonResponse({ status: 'retrying', retry_at: new Date(Date.now() + 5 * 60_000).toISOString() }),
        () => jsonResponse({ status: 'sent', retry_at: null }),
      ]);
      expect(status()?.textContent).toContain('Wird im Hintergrund gesendet');
      expect(status()?.getAttribute('role')).toBe('status');
      expect(openDialog()!.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
      expect(polls(mock)).toBe(0);
      await tick();
      expect(polls(mock)).toBe(1);
      expect(status()?.textContent).toContain('Wird im Hintergrund gesendet');
      await tick();
      expect(status()?.getAttribute('data-mail-state')).toBe('retrying');
      expect(status()?.textContent).toMatch(/Neuer Versuch um \d{1,2}:\d{2}/);
      await tick();
      expect(status()?.textContent).toBe('Die Einladung ist per E-Mail an die hinterlegte Adresse gegangen.');
      // It stops asking once the mail has ended; link and QR stay.
      await tick();
      expect(polls(mock)).toBe(3);
      expect(openDialog()!.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
      expect(openDialog()!.querySelector('svg[role="img"]')).not.toBeNull();
    });

    it.each([
      { name: 'without retry_at', retryAt: null },
      { name: 'with a retry_at already past', retryAt: '2020-01-01T00:00:00Z' },
    ])('says "in Kürze" $name', async ({ retryAt }) => {
      await sendQueued([() => jsonResponse({ status: 'retrying', retry_at: retryAt })]);
      await tick();
      expect(status()?.textContent).toBe('Der Mailserver hat die E-Mail noch nicht angenommen. VereinOS versucht es in Kürze erneut.');
    });

    it.each([
      { result: 'unreachable', text: 'Die E-Mail wurde nicht gesendet.', passOn: true },
      { result: 'revoked', text: 'Die Einladung gilt nicht mehr', passOn: false },
      { result: 'interrupted', text: 'VereinOS wurde neu gestartet', passOn: true },
    ])('shows the end $result as an alert', async ({ result, text, passOn }) => {
      await sendQueued([() => jsonResponse({ status: result, retry_at: null })]);
      await tick();
      expect(status()?.getAttribute('role')).toBe('alert');
      expect(status()?.textContent).toContain(text);
      expect(status()?.textContent?.includes('Gib den Link unten selbst weiter')).toBe(passOn);
      expect(openDialog()!.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
    });

    it('stops after 2 minutes and points to the audit log', async () => {
      const { mock } = await sendQueued([() => jsonResponse({ status: 'queued', retry_at: null })]);
      for (let i = 0; i < 40; i++) await tick();
      expect(polls(mock)).toBe(40);
      expect(status()?.textContent).toBe('Der Versand läuft weiter, das Ergebnis steht im Prüfprotokoll. Link und QR-Code gelten trotzdem.');
      await tick();
      expect(polls(mock)).toBe(40);
      expect(openDialog()!.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
    });

    it('names an unknown result after a restart of the core', async () => {
      await sendQueued([() => jsonResponse({ error: 'not_found' }, 404)]);
      await tick();
      expect(status()?.textContent).toContain('Das Ergebnis steht im Prüfprotokoll.');
    });
  });

  it('creates at once and names the missing address without a switch', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m, { mail: { available: false, reason: 'no_address' } });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    expect(requests(mock)).toContain('POST /api/v1/accounts/invites');
    const done = openDialog()!;
    expect(done.querySelector('input[role="switch"]')).toBeNull();
    expect(done.querySelector('[role="alert"]')?.textContent).toContain('keine E-Mail-Adresse eingetragen');
    expect(done.querySelector<HTMLInputElement>('input[readonly]')?.value).toBe(LINK);
  });

  it('shows an open invitation, makes a new link and revokes it', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const invite = { id: 'inv-0', member_id: m.id, created_at: '2026-10-20T09:00:00Z', expires_at: '2026-10-27T09:00:00Z' };
    const { mock } = stub(m, { invites: [invite] });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    const s = section(app.container)!;
    expect(s.textContent).toContain('Eingeladen. Der Link gilt bis');
    expect(s.textContent).toContain('27.10.2026');

    await click(button(s, 'Neuen Link erzeugen'));
    await flush();
    expect(openDialog()?.querySelector('input')?.value).toBe(LINK);
    await click(button(openDialog()!, 'Fertig'));

    await click(button(s, 'Widerrufen'));
    await flush();
    expect(requests(mock)).toContain('DELETE /api/v1/accounts/invites/inv-1');
    expect(s.textContent).toContain('Kein Zugang zur Verwaltung.');
    expect(s.textContent).toContain('Einladung widerrufen.');
  });

  it('names the account of a member', async () => {
    const m = apiMember('Klaus', 'Kasse');
    stub(m, { accounts: [{ id: 'acc-2', display_name: 'Kassenwart', created_at: '2026-10-22T09:00:00Z', member_id: m.id, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] }] });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    const s = section(app.container)!;
    expect(s.textContent).toContain('Hat ein Konto: Kassenwart');
    expect([...s.querySelectorAll('button')].filter((b) => !b.closest('[data-role-origins]'))).toHaveLength(0);
  });

  it('does not offer an invitation to a member who has left', async () => {
    const m = apiMember('Alt', 'Glied', { left_on: '2025-12-31' });
    stub(m);
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    const s = section(app.container)!;
    expect(s.textContent).toContain('Ausgetretene Mitglieder können nicht eingeladen werden.');
    expect([...s.querySelectorAll('button')].some((b) => b.textContent === 'Einladen')).toBe(false);
  });

  it('asks for a confirmation first and then creates the link', async () => {
    const m = apiMember('Klaus', 'Kasse');
    const { mock } = stub(m, {
      create: (n) =>
        n === 1
          ? jsonResponse({ error: 'reauth_required' }, 403)
          : jsonResponse(
              { id: 'inv-2', member_id: m.id, created_at: '2026-10-22T09:00:00Z', expires_at: '2026-10-29T09:00:00Z', link: LINK, qr: QR },
              201,
            ),
    });
    const webauthn = stubWebAuthn();
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    await click(button(section(app.container)!, 'Einladen'));
    await flush();
    const reauth = openDialog()!;
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(reauth, 'Mit Passkey bestätigen'));
    await flush();
    expect(webauthn.get).toHaveBeenCalled();
    expect(requests(mock).filter((r) => r === 'POST /api/v1/accounts/invites')).toHaveLength(2);
    expect(openDialog()?.querySelector('h2')?.textContent).toBe('Einladungslink');
  });

  it('explains a refusal of the core', async () => {
    const m = apiMember('Klaus', 'Kasse');
    stub(m, { create: () => jsonResponse({ error: 'has_account' }, 409) });
    const app = await renderMembersApp({ path: `/verwaltung/mitglieder/${m.id}` });
    await flush();
    const s = section(app.container)!;
    await click(button(s, 'Einladen'));
    await flush();
    expect(s.textContent).toContain('Das Mitglied hat schon ein Konto.');
    expect(openDialog()).toBeUndefined();
  });
});
