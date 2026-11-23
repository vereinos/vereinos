import { beforeAll, describe, expect, it } from 'vitest';
import { stubWebAuthn } from '@/test/webauthn';
import { createInvite, inviteMailStatus } from '@/lib/accounts';
import { MY_DATA_PATH } from '@/lib/data-export';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, SIGNED_IN, stubApi, warmUp } from '@/test/render';

const OWN = '/api/v1/me/mail-objection';
const OBJECTION = { since: '2026-11-01T10:00:00Z', source: 'link' };
/** The answer of GET /api/v1/mail/objections/{id} to a reader. */
const register = (objection: unknown, may: { can_set?: boolean; can_withdraw?: boolean; has_account?: boolean } = {}) => ({
  objection,
  can_set: false,
  can_withdraw: false,
  has_account: false,
  ...may,
});
// The first test takes 4-6 times as long as the next ones (docs/tests-unter-last.md).
beforeAll(() => warmUp(MY_DATA_PATH));

const main = () => document.querySelector('main')!;
const section = () => main().querySelector('[data-mail-objection]');
const toggle = () => section()!.querySelector<HTMLInputElement>('input[role="switch"]')!;
const day = (iso: string, lang = 'de') => new Intl.DateTimeFormat(lang, { dateStyle: 'long' }).format(new Date(iso));

/** The own objection as the core keeps it; PUT sets it, DELETE withdraws it. */
function ownApi(start: unknown) {
  let current = start;
  return stubApi({
    routes: {
      'GET /api/v1/data-export': () => jsonResponse(null),
      [`GET ${OWN}`]: () => jsonResponse(current),
      [`PUT ${OWN}`]: () => {
        current = { since: '2026-11-21T09:00:00Z', source: 'self' };
        return jsonResponse(current);
      },
      [`DELETE ${OWN}`]: () => {
        current = null;
        return new Response(null, { status: 204 });
      },
    },
  });
}

describe('club mail on "My data"', () => {
  it('is on without an objection; off sends PUT, on again sends DELETE', async () => {
    const mock = ownApi(null);
    await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(section()?.querySelector('h2')?.textContent).toBe('Rundmails');
    expect(section()?.textContent).toContain('Rundmails bekommen');
    expect(section()?.textContent).toContain('Pflichtmitteilungen nach Satzung');
    expect(toggle().checked).toBe(true);

    await click(toggle());
    await flush();
    expect(calls(mock)).toContain(`PUT ${OWN}`);
    expect(toggle().checked).toBe(false);
    expect(section()?.textContent).toContain('Du bekommst keine Rundmails mehr.');
    expect(section()?.textContent).toContain(`Abbestellt seit ${day('2026-11-21T09:00:00Z')}.`);

    await click(toggle());
    await flush();
    expect(calls(mock)).toContain(`DELETE ${OWN}`);
    expect(toggle().checked).toBe(true);
    expect(section()?.textContent).toContain('Du bekommst wieder Rundmails.');
  });

  it('is off with an objection', async () => {
    ownApi(OBJECTION);
    await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(toggle().checked).toBe(false);
    expect(section()?.textContent).toContain(`Abbestellt seit ${day(OBJECTION.since)}.`);
  });

  it('is hidden when the account has no member (404)', async () => {
    stubApi({
      routes: {
        'GET /api/v1/data-export': () => jsonResponse(null),
        [`GET ${OWN}`]: () => jsonResponse({ error: 'not_found' }, 404),
      },
    });
    await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(main().querySelector('h1')?.textContent).toBe('Meine Daten');
    expect(section()).toBeNull();
  });

  it('offers to load again when loading fails', async () => {
    let fail = true;
    stubApi({
      routes: {
        'GET /api/v1/data-export': () => jsonResponse(null),
        [`GET ${OWN}`]: () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(null)),
      },
    });
    await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(section()?.querySelector('[role="alert"]')?.textContent).toBe('Ob du Rundmails bekommst, ließ sich nicht laden.');
    const again = [...section()!.querySelectorAll('button')].find((b) => b.textContent === 'Erneut versuchen')!;
    fail = false;
    await click(again);
    await flush();
    expect(section()?.querySelector('[role="alert"]')).toBeNull();
    expect(toggle().checked).toBe(true);
  });

  it('says so when a change fails', async () => {
    stubApi({
      routes: {
        'GET /api/v1/data-export': () => jsonResponse(null),
        [`GET ${OWN}`]: () => jsonResponse(null),
        [`PUT ${OWN}`]: () => jsonResponse({ error: 'internal' }, 500),
      },
    });
    await renderApp({ path: MY_DATA_PATH });
    await flush();
    await click(toggle());
    await flush();
    expect(toggle().checked).toBe(true);
    expect(section()?.querySelector('[aria-live="assertive"]')?.textContent).toBe('Das hat nicht geklappt. Bitte versuche es erneut.');
  });

  it('speaks English', async () => {
    ownApi(OBJECTION);
    await renderApp({ path: MY_DATA_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(section()?.querySelector('h2')?.textContent).toBe('Club mail');
    expect(section()?.textContent).toContain('Get club mail');
    expect(section()?.textContent).toContain(`Unsubscribed since ${day(OBJECTION.since, 'en')}.`);
    expect(section()?.textContent).not.toMatch(/broadcast\./);
  });
});

describe('objection on the member page', () => {
  const MEMBER = {
    id: 'm-1',
    given_name: 'Anna',
    family_name: 'Imkerin',
    joined_on: '2020-01-01',
    left_on: null,
    status: 'active',
    created_at: '2020-01-01T00:00:00Z',
    updated_at: '2020-01-01T00:00:00Z',
  };

  async function memberPage(answer: () => Response) {
    const mock = stubApi({
      rights: rightsOnly('core.members.read'),
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        'GET /api/v1/mail/objections/m-1': answer,
      },
    });
    await renderApp({ path: '/verwaltung/mitglieder/m-1' });
    await flush();
    await flush();
    return mock;
  }

  it('says since when the member objected, without a button', async () => {
    const mock = await memberPage(() => jsonResponse(register(OBJECTION)));
    const hint = main().querySelector('[data-mail-objection]');
    expect(hint?.textContent).toBe(`Hat Rundmails abbestellt seit ${day(OBJECTION.since)}.`);
    expect(hint?.querySelector('button, input')).toBeNull();
    expect(calls(mock)).toContain('GET /api/v1/mail/objections/m-1');
  });

  it.each([
    ['no objection', () => jsonResponse(register(null))],
    ['403', () => jsonResponse({ error: 'forbidden' }, 403)],
    ['404', () => jsonResponse({ error: 'not_found' }, 404)],
  ])('says nothing for %s', async (_, answer) => {
    await memberPage(answer);
    expect(main().querySelector('h1')?.textContent).toBeTruthy();
    expect(main().querySelector('[data-mail-objection]')).toBeNull();
    expect(main().querySelector('[data-forbidden]')).toBeNull();
  });
});

describe('objection recorded by the administration', () => {
  const MEMBER = {
    id: 'm-1',
    given_name: 'Anna',
    family_name: 'Imkerin',
    joined_on: '2020-01-01',
    left_on: null,
    status: 'active',
    created_at: '2020-01-01T00:00:00Z',
    updated_at: '2020-01-01T00:00:00Z',
  };
  const PATH = '/api/v1/mail/objections/m-1';
  const ADMIN_OBJECTION = { since: '2026-11-23T09:00:00Z', source: 'admin' };
  const STATUS = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
  const CLUB_WRITER = rightsOnly('core.members.read', 'core.members.write');
  const SCOPED_WRITER = { admin: false, rights: [], scoped: { 'core.members.read': ['d-1'], 'core.members.write': ['d-1'] } };

  // What the core says this account may do, as it would for these rights:
  // set within the scope of core.members.write, withdraw club-wide only.
  const MAY = new Map<unknown, { set: boolean; club: boolean }>([
    [CLUB_WRITER, { set: true, club: true }],
    [SCOPED_WRITER, { set: true, club: false }],
  ]);

  async function page({
    rights,
    start = null as unknown,
    editable,
    del = () => new Response(null, { status: 204 }),
    fresh = true,
    language,
    may = MAY.get(rights) ?? { set: false, club: false },
    hasAccount = false,
  }: {
    language?: 'de' | 'en';
    rights: unknown;
    start?: unknown;
    editable?: boolean;
    del?: () => Response;
    fresh?: boolean;
    may?: { set: boolean; club: boolean };
    hasAccount?: boolean;
  }) {
    let current = start;
    let confirmed = fresh;
    const mock = stubApi({
      status: STATUS,
      rights,
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(editable === undefined ? MEMBER : { ...MEMBER, editable }),
        [`GET ${PATH}`]: () =>
          jsonResponse(
            register(current, {
              can_set: may.set,
              can_withdraw: may.club && (current as { source?: string } | null)?.source === 'admin',
              has_account: may.set && hasAccount,
            }),
          ),
        [`PUT ${PATH}`]: () => {
          current = current ?? ADMIN_OBJECTION;
          return jsonResponse(current);
        },
        [`DELETE ${PATH}`]: () => {
          if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
          const r = del();
          if (r.status === 204) current = null;
          return r;
        },
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          confirmed = true;
          return jsonResponse({});
        },
      },
    });
    await renderApp({ path: '/verwaltung/mitglieder/m-1', ...(language ? { settings: { scheme: 'system' as const, language } } : {}) });
    await flush();
    await flush();
    return mock;
  }
  const box = () => main().querySelector('[data-member-mail-objection]');
  const buttonIn = (root: ParentNode | null, text: string) =>
    [...(root?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.trim() === text) ?? null;
  const dialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).pop() ?? null;

  it('offers to unsubscribe with core.members.write and confirms first', async () => {
    const mock = await page({ rights: CLUB_WRITER });
    const object = buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)');
    expect(object).not.toBeNull();
    await click(object);
    expect(calls(mock)).not.toContain(`PUT ${PATH}`);
    expect(dialog()?.textContent).toContain('Auf Wunsch des Mitglieds, es bekommt dann nur noch Pflichtmitteilungen.');
    await click(buttonIn(dialog(), 'Abbestellen'));
    await flush();
    expect(calls(mock)).toContain(`PUT ${PATH}`);
    expect(box()?.querySelector('[data-mail-objection]')?.textContent).toBe(
      `Rundmails abbestellt seit ${day(ADMIN_OBJECTION.since)}, auf Wunsch des Mitglieds von der Verwaltung eingetragen.`,
    );
    expect(box()?.textContent).toContain('Abbestellt. Das Mitglied bekommt nur noch Pflichtmitteilungen.');
    expect(buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)')).toBeNull();
    // Club-wide the administration may take its own entry back.
    expect(buttonIn(box(), 'Abbestellung aufheben')).not.toBeNull();
  });

  it('offers nothing without the right to write', async () => {
    await page({ rights: rightsOnly('core.members.read') });
    expect(main().querySelector('h1')?.textContent).toBeTruthy();
    expect(buttonIn(main(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)')).toBeNull();
  });

  it('shows an entry of the administration without buttons to a reader', async () => {
    await page({ rights: rightsOnly('core.members.read'), start: ADMIN_OBJECTION });
    expect(box()?.querySelector('[data-mail-objection]')).not.toBeNull();
    expect(box()?.querySelector('button')).toBeNull();
  });

  it('within a scope offers to unsubscribe a member it may change', async () => {
    await page({ rights: SCOPED_WRITER, editable: true });
    expect(buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)')).not.toBeNull();
  });

  // K5-ii-d: the core decides (can_set), not editable: a department leader
  // also unsubscribes a member with an account within its scope.
  it('follows can_set alone, also for a member it may not change (editable: false)', async () => {
    await page({ rights: SCOPED_WRITER, editable: false, hasAccount: true });
    const object = buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)');
    expect(object).not.toBeNull();
    await click(object);
    expect(dialog()?.textContent).toContain('Die Abbestellung gilt für alle Rundmails des Vereins, auch für die Rundmails anderer Abteilungen.');
    expect(dialog()?.textContent).toContain('Das Mitglied hat ein Konto und kann die Abbestellung selbst unter „Meine Daten“ aufheben.');
  });

  it('offers nothing when the core says can_set: false, whatever the grants', async () => {
    await page({ rights: CLUB_WRITER, may: { set: false, club: false } });
    expect(buttonIn(main(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)')).toBeNull();
  });

  it('says nothing about an account when the member has none', async () => {
    await page({ rights: CLUB_WRITER });
    await click(buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)'));
    expect(dialog()?.textContent).not.toContain('Konto');
  });

  it('within a scope never offers to withdraw', async () => {
    await page({ rights: SCOPED_WRITER, editable: true, start: ADMIN_OBJECTION });
    expect(box()?.querySelector('[data-mail-objection]')).not.toBeNull();
    expect(buttonIn(box(), 'Abbestellung aufheben')).toBeNull();
  });

  it.each(['link', 'self'])('never offers to withdraw an objection of the member (%s)', async (source) => {
    await page({ rights: CLUB_WRITER, start: { since: '2026-11-01T10:00:00Z', source } });
    expect(box()?.textContent).toContain('Hat Rundmails abbestellt seit');
    expect(buttonIn(box(), 'Abbestellung aufheben')).toBeNull();
  });

  it('withdraws an entry of the administration after a fresh confirmation', async () => {
    stubWebAuthn();
    const mock = await page({ rights: CLUB_WRITER, start: ADMIN_OBJECTION, fresh: false });
    await click(buttonIn(box(), 'Abbestellung aufheben'));
    await flush();
    expect(dialog()?.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(buttonIn(dialog(), 'Mit Passkey bestätigen'));
    await flush();
    expect(calls(mock).filter((c) => c === `DELETE ${PATH}`)).toHaveLength(2);
    expect(box()?.querySelector('[data-mail-objection]')).toBeNull();
    expect(box()?.textContent).toContain('Abbestellung aufgehoben. Das Mitglied bekommt wieder Rundmails.');
    expect(buttonIn(box(), 'Rundmails abbestellen (auf Wunsch des Mitglieds)')).not.toBeNull();
  });

  it('explains not_admin_source', async () => {
    await page({ rights: CLUB_WRITER, start: ADMIN_OBJECTION, del: () => jsonResponse({ error: 'not_admin_source' }, 409) });
    await click(buttonIn(box(), 'Abbestellung aufheben'));
    await flush();
    expect(box()?.querySelector('[aria-live="assertive"]')?.textContent).toBe(
      'Das Mitglied hat selbst abbestellt. Nur das Mitglied kann das wieder aufheben.',
    );
  });

  it('speaks English', async () => {
    await page({ rights: CLUB_WRITER, start: ADMIN_OBJECTION, language: 'en' });
    expect(buttonIn(box(), 'Withdraw the unsubscription')).not.toBeNull();
    expect(box()?.textContent).not.toMatch(/broadcast\./);
  });
});

describe('invitation by mail (API)', () => {
  const ISSUED = {
    id: 'i1',
    member_id: 'm1',
    created_at: '2026-11-19T09:00:00Z',
    expires_at: '2026-11-26T09:00:00Z',
    link: 'https://verein.example.org/einladung#tok',
    qr: { size: 21, modules: '0'.repeat(441) },
  };

  it('reads the wait time of rate_limited', async () => {
    stubApi({
      routes: {
        'POST /api/v1/accounts/invites': () =>
          new Response(JSON.stringify({ ...ISSUED, mail: 'rate_limited', fields: { retry_after: 120 } }), {
            status: 201,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '120' },
          }),
      },
    });
    const issued = await createInvite('m1', { lang: 'de' });
    expect(issued.mail).toBe('rate_limited');
    expect(issued.retryAfter).toBe(120);
  });

  it('knows the reason password_missing', async () => {
    stubApi({
      routes: { 'GET /api/v1/accounts/invites/mail': () => jsonResponse({ available: false, reason: 'password_missing' }) },
    });
    expect(await inviteMailStatus('m1')).toEqual({ available: false, reason: 'password_missing', addressFromScope: false });
  });
});
