import { beforeAll, describe, expect, it } from 'vitest';
import { createInvite, inviteMailStatus } from '@/lib/accounts';
import { MY_DATA_PATH } from '@/lib/data-export';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, warmUp } from '@/test/render';

const OWN = '/api/v1/me/mail-objection';
const OBJECTION = { since: '2026-11-01T10:00:00Z', source: 'link' };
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
    const mock = await memberPage(() => jsonResponse(OBJECTION));
    const hint = main().querySelector('[data-mail-objection]');
    expect(hint?.textContent).toBe(`Hat Rundmails abbestellt seit ${day(OBJECTION.since)}.`);
    expect(hint?.querySelector('button, input')).toBeNull();
    expect(calls(mock)).toContain('GET /api/v1/mail/objections/m-1');
  });

  it.each([
    ['null', () => jsonResponse(null)],
    ['403', () => jsonResponse({ error: 'forbidden' }, 403)],
    ['404', () => jsonResponse({ error: 'not_found' }, 404)],
  ])('says nothing for %s', async (_, answer) => {
    await memberPage(answer);
    expect(main().querySelector('h1')?.textContent).toBeTruthy();
    expect(main().querySelector('[data-mail-objection]')).toBeNull();
    expect(main().querySelector('[data-forbidden]')).toBeNull();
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
