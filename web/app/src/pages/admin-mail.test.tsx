import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_IN, stubApi } from '@/test/render';
import { type } from '@/test/members';
import { stubWebAuthn } from '@/test/webauthn';

const PATH = '/verwaltung/verein/e-mail';
const STATUS = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
// A test value only; the core never sends a password back.
const PASSWORD = 'test-only-value';

const CONFIGURED = {
  configured: true,
  host: 'smtp.verein.example',
  port: 587,
  security: 'starttls',
  username: 'verein@verein.example',
  sender_address: 'verein@verein.example',
  sender_name: 'TSV',
  password_set: true,
  updated_at: '2026-10-25T10:00:00Z',
};

function setup({
  settings = { configured: false } as Record<string, unknown>,
  fresh = true,
  test,
}: {
  settings?: Record<string, unknown>;
  fresh?: boolean;
  test?: () => Response;
} = {}) {
  let current = settings;
  let confirmed = fresh;
  const bodies: Record<string, unknown>[] = [];
  const mock = stubApi({
    status: STATUS,
    routes: {
      'GET /api/v1/mail': () => jsonResponse(current),
      'PUT /api/v1/mail': (init) => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        bodies.push(body);
        if (body.host === 'bad host') return jsonResponse({ error: 'invalid', fields: { host: 'invalid', port: 'invalid' } }, 400);
        const { password, ...rest } = body;
        current = { configured: true, ...rest, password_set: password !== undefined || current.password_set === true, updated_at: 'x' };
        return jsonResponse(current);
      },
      'DELETE /api/v1/mail': () => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        current = { configured: false };
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/mail/test': (init) => {
        if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
        bodies.push(JSON.parse(String(init?.body)) as Record<string, unknown>);
        return test ? test() : new Response(null, { status: 204 });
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
const field = (name: string) => main().querySelector<HTMLInputElement>(`input[name="${name}"]`);

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function submit(form: Element | null | undefined) {
  if (!form) throw new Error('form not found');
  await act(async () => {
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  });
  await flush();
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

describe('admin mail page', () => {
  it('saves a new mailbox after a fresh confirmation and shows "set" instead of the password', async () => {
    stubWebAuthn();
    const { mock, bodies } = setup({ fresh: false });
    await open();
    expect(main().querySelector('h1')?.textContent).toBe('E-Mail-Postfach');
    expect(field('port')?.value).toBe('587');
    expect(main().textContent).not.toContain('Test-Mail senden');

    await type(field('host'), 'smtp.verein.example');
    await type(field('username'), 'verein@verein.example');
    await type(field('password'), PASSWORD);
    await type(field('sender_name'), 'TSV');
    await type(field('sender_address'), 'verein@verein.example');
    await submit(field('host')?.form);

    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(dialog, 'Mit Passkey bestätigen'));
    await flush();

    expect(calls(mock).filter((c) => c.startsWith('PUT'))).toEqual(['PUT /api/v1/mail', 'PUT /api/v1/mail']);
    expect(bodies[0]).toEqual({
      host: 'smtp.verein.example',
      port: 587,
      security: 'starttls',
      username: 'verein@verein.example',
      sender_address: 'verein@verein.example',
      sender_name: 'TSV',
      password: PASSWORD,
    });
    expect(main().textContent).toContain('Gespeichert.');
    expect(main().querySelector('[data-password-set]')?.textContent).toBe('Passwort gesetzt');
    expect(field('password')?.value).toBe('');
    expect(main().innerHTML).not.toContain(PASSWORD);
    expect(main().textContent).toContain('Test-Mail senden');
  });

  it('keeps the password when the field stays empty and suggests the port of the encryption', async () => {
    const { bodies } = setup({ settings: CONFIGURED });
    await open();
    expect(field('host')?.value).toBe('smtp.verein.example');
    expect(main().textContent).toContain('Gesetzt. Leer lassen, um es zu behalten.');

    const select = main().querySelector<HTMLSelectElement>('select[name="security"]');
    expect([...select!.options].map((o) => o.textContent)).toEqual(['STARTTLS (meist Port 587)', 'TLS (meist Port 465)']);
    await choose(select, 'tls');
    expect(field('port')?.value).toBe('465');
    // A port of its own stays.
    await type(field('port'), '2465');
    await choose(select, 'starttls');
    expect(field('port')?.value).toBe('2465');

    await submit(field('host')?.form);
    expect(bodies).toHaveLength(1);
    expect(bodies[0]).not.toHaveProperty('password');
    expect(bodies[0]).toMatchObject({ port: 2465, security: 'starttls' });
  });

  it('shows the field errors of the core', async () => {
    setup({ settings: CONFIGURED });
    await open();
    await type(field('host'), 'bad host');
    await submit(field('host')?.form);
    expect(main().textContent).toContain('Bitte prüfe die markierten Felder.');
    expect(main().textContent).toContain('Bitte nur den Namen oder die IP-Adresse des Servers');
    expect(field('host')?.getAttribute('aria-invalid')).toBe('true');
  });

  it('sends a test mail in the language of the admin', async () => {
    const { mock, bodies } = setup({ settings: CONFIGURED });
    await open();
    await type(field('to'), 'test@example.net');
    await submit(field('to')?.form);
    expect(calls(mock)).toContain('POST /api/v1/mail/test?lang=de');
    expect(bodies).toEqual([{ to: 'test@example.net' }]);
    expect(main().querySelector('[data-test-result]')?.textContent).toContain('Die Test-Mail ist unterwegs.');
  });

  it.each([
    ['unreachable', 'Der Server ist nicht erreichbar.'],
    ['timeout', 'nicht rechtzeitig geantwortet'],
    ['certificate_invalid', 'Zertifikat des Servers ist ungültig'],
    ['starttls_unsupported', 'kein STARTTLS'],
    ['auth_failed', 'Anmeldung wurde abgelehnt'],
    ['sender_rejected', 'lehnt die Absenderadresse ab'],
    ['recipient_rejected', 'lehnt die Empfängeradresse ab'],
    ['failed', 'Das Senden hat nicht geklappt.'],
    ['something_new', 'Das Senden hat nicht geklappt.'],
  ])('shows the text for %s', async (code, text) => {
    setup({ settings: CONFIGURED, test: () => jsonResponse({ error: code }, 502) });
    await open();
    await type(field('to'), 'test@example.net');
    await submit(field('to')?.form);
    expect(main().querySelector('[data-test-result]')?.textContent).toContain(text);
    expect(main().querySelector('a[href="/hilfe/e-mail#fehler"]')).not.toBeNull();
  });

  it('says when too many test mails went out', async () => {
    setup({ settings: CONFIGURED, test: () => jsonResponse({ error: 'too_many_requests' }, 429) });
    await open();
    await type(field('to'), 'test@example.net');
    await submit(field('to')?.form);
    expect(main().querySelector('[data-test-result]')?.textContent).toContain('viele Test-Mails');
  });

  it('removes the setup after asking', async () => {
    const { mock } = setup({ settings: CONFIGURED });
    await open();
    await click(button(main(), 'Einrichtung entfernen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('auch das Passwort');
    await click(button(dialog, 'Entfernen'));
    await flush();
    expect(calls(mock)).toContain('DELETE /api/v1/mail');
    expect(main().textContent).toContain('Die Einrichtung ist entfernt.');
    expect(field('host')?.value).toBe('');
    expect(main().textContent).not.toContain('Test-Mail senden');
  });

  it('is linked from the club page', async () => {
    setup();
    await renderApp({ path: '/verwaltung/verein' });
    await flush();
    expect(main().querySelector(`a[href="${PATH}"]`)?.textContent).toContain('E-Mail');
  });
});
