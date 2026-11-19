import { describe, expect, it, vi } from 'vitest';
import { jsonResponse, stubApi } from '@/test/render';
import { ApiError, errorKind, fetchStatus, parseRetryAfter } from './auth';
import { beginExternal, callbackError, listIdentities, listProviders, secondBegin } from './external';
import { goTo } from './reload';

vi.mock('./reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

describe('callbackError', () => {
  it.each([
    ['external_failed', 'externalFailed'],
    ['external_unknown', 'externalUnknown'],
    ['external_in_use', 'externalInUse'],
    ['external_exists', 'externalExists'],
    ['invalid_token', 'invalidToken'],
    ['invite_rights_changed', 'inviteRightsChanged'],
    ['toString', 'general'],
    ['__proto__', 'general'],
    ['<script>', 'general'],
    ['', 'general'],
  ])('%s → %s', (code, want) => {
    expect(callbackError(code)).toBe(want);
  });
});

describe('external API', () => {
  it('keeps only well-formed providers and identities', async () => {
    stubApi({
      routes: {
        'GET /api/v1/auth/external/providers': () => jsonResponse([{ id: 'g', name: 'Google' }, { id: 1 }, null]),
        'GET /api/v1/auth/external/identities': () =>
          jsonResponse({
            identities: [
              { provider: 'g', name: 'Google', created_at: '2026-10-01T08:00:00Z', last_used_at: null },
              { provider: 'x', created_at: '2026-10-01T08:00:00Z' },
            ],
          }),
      },
    });
    expect(await listProviders()).toEqual([{ id: 'g', name: 'Google' }]);
    expect(await listIdentities()).toEqual([
      { provider: 'g', name: 'Google', createdAt: '2026-10-01T08:00:00Z', lastUsedAt: undefined },
    ]);
  });

  it('rejects a provider list that is no array', async () => {
    stubApi({ routes: { 'GET /api/v1/auth/external/providers': () => jsonResponse({ providers: [] }) } });
    await expect(listProviders()).rejects.toEqual(new ApiError(200, 'invalid_response'));
  });

  it('sends only the given fields and maps 404 to a provider that is off', async () => {
    let answer = jsonResponse({ url: '/relative/ok' });
    const mock = stubApi({ routes: { 'POST /api/v1/auth/external/begin': () => answer } });
    await beginExternal({ provider: 'g', purpose: 'login' });
    expect(JSON.parse(String(mock.mock.calls[0]?.[1]?.body))).toEqual({ provider: 'g', purpose: 'login' });
    expect(goTo).toHaveBeenCalledWith('/relative/ok');

    answer = jsonResponse({ error: 'not_found' }, 404);
    const err = await beginExternal({ provider: 'g', purpose: 'login' }).catch((e: unknown) => e);
    expect(errorKind(err)).toBe('providerOff');
  });

  it('reads the second step without passkey options', async () => {
    stubApi({
      routes: { 'POST /api/v1/auth/external/second/begin': () => jsonResponse({ ceremony: 'c', options: null, totp: true }) },
    });
    expect(await secondBegin('c')).toEqual({ ceremony: 'c', options: null, totp: true });
  });
});

describe('status with a second factor', () => {
  it('reads second_factor into the account', async () => {
    stubApi({
      status: {
        setup_required: false,
        authenticated: true,
        account: { id: 'a', display_name: 'E' },
        second_factor: { required: true, enforced: false, logins_left: 4, notice: true },
      },
    });
    expect((await fetchStatus()).account?.secondFactor).toEqual({
      required: true,
      enforced: false,
      loginsLeft: 4,
      notice: true,
    });
  });

  it.each([
    ['external_failed', 'externalFailed'],
    ['external_unknown', 'externalUnknown'],
    ['external_in_use', 'externalInUse'],
    ['external_exists', 'externalExists'],
    ['invalid_token', 'invalidLink'],
    ['invite_rights_changed', 'inviteRightsChanged'],
    ['provider_unavailable', 'providerUnavailable'],
    ['last_sign_in', 'lastSignIn'],
    ['last_factor', 'lastFactor'],
    ['second_factor_required', 'secondFactorRequired'],
    ['ceremony_expired', 'expired'],
  ])('errorKind(%s) → %s', (code, kind) => {
    expect(errorKind(new ApiError(400, code))).toBe(kind);
  });
});

describe('parseRetryAfter', () => {
  it.each([
    ['900', 900],
    [' 60 ', 60],
    ['0', undefined],
    ['-5', undefined],
    ['1.5', undefined],
    ['Wed, 21 Oct 2026 07:28:00 GMT', undefined],
    [null, undefined],
  ])('reads %s', (value, want) => {
    expect(parseRetryAfter(value)).toBe(want);
  });
});
