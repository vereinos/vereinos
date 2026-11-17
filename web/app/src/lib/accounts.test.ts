import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { deleteAccount, listAccounts, listNotices, lockAccount, unlockAccount } from './accounts';
import { ApiError } from './auth';

const ACTIVE = {
  id: 'acc-2',
  display_name: 'Klaus',
  created_at: '2026-10-20T08:00:00Z',
  member_id: 'm-1',
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  member_left_on: '2026-12-31',
};
const LOCKED = {
  ...ACTIVE,
  status: 'disabled',
  disabled_at: '2026-10-22T09:00:00Z',
  disabled_reason: 'admin',
  locked_roles: ['kassenwart'],
};

function stubFetch(answer: () => Response) {
  const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => answer());
  vi.stubGlobal('fetch', mock);
  return mock;
}

async function failure(p: Promise<unknown>): Promise<ApiError> {
  try {
    await p;
  } catch (e) {
    if (e instanceof ApiError) return e;
  }
  throw new Error('no ApiError');
}

describe('listAccounts', () => {
  it('reads status, lock time, reason and remembered roles', async () => {
    stubFetch(() => jsonResponse({ accounts: [ACTIVE, LOCKED] }));
    expect(await listAccounts()).toEqual([
      {
        id: 'acc-2',
        displayName: 'Klaus',
        createdAt: '2026-10-20T08:00:00Z',
        memberId: 'm-1',
        status: 'active',
        disabledAt: null,
        disabledReason: null,
        lockedRoles: [],
        memberLeftOn: '2026-12-31',
        kind: 'regular',
        hostCount: null,
      },
      {
        id: 'acc-2',
        displayName: 'Klaus',
        createdAt: '2026-10-20T08:00:00Z',
        memberId: 'm-1',
        status: 'disabled',
        disabledAt: '2026-10-22T09:00:00Z',
        disabledReason: 'admin',
        lockedRoles: ['kassenwart'],
        memberLeftOn: '2026-12-31',
        kind: 'regular',
        hostCount: null,
      },
    ]);
  });

  it('reads kind and the number of hosts of a guest', async () => {
    const guest = { ...ACTIVE, member_id: null, member_left_on: null, kind: 'guest', host_count: 2 };
    stubFetch(() => jsonResponse({ accounts: [guest, { ...ACTIVE, kind: 'regular', host_count: null }] }));
    const [g, r] = await listAccounts();
    expect([g?.kind, g?.hostCount]).toEqual(['guest', 2]);
    expect([r?.kind, r?.hostCount]).toEqual(['regular', null]);
  });

  it.each([
    ['status missing', { status: undefined }],
    ['unknown status', { status: 'locked' }],
    ['disabled_at missing', { disabled_at: undefined }],
    ['disabled_at a number', { disabled_at: 1 }],
    ['disabled_reason missing', { disabled_reason: undefined }],
    ['unknown disabled_reason', { disabled_reason: 'other' }],
    ['locked_roles missing', { locked_roles: undefined }],
    ['locked_roles not a list', { locked_roles: 'admin' }],
    ['locked_roles with a number', { locked_roles: [1] }],
    ['member_left_on a number', { member_left_on: 20261231 }],
    ['member_left_on not a date', { member_left_on: '31.12.2026' }],
  ])('rejects an account with %s', async (_, change) => {
    stubFetch(() => jsonResponse({ accounts: [{ ...LOCKED, ...change }] }));
    const err = await failure(listAccounts());
    expect(err.code).toBe('invalid_response');
  });

  it.each([
    ['null', null],
    ['missing (older core)', undefined],
  ])('reads member_left_on %s as null', async (_, value) => {
    stubFetch(() => jsonResponse({ accounts: [{ ...ACTIVE, member_left_on: value }] }));
    expect((await listAccounts())[0]?.memberLeftOn).toBeNull();
  });
});

describe('lock, unlock, delete', () => {
  it('locks and returns the account from the answer', async () => {
    const mock = stubFetch(() => jsonResponse(LOCKED));
    const acc = await lockAccount('acc 2/x');
    expect(acc.status).toBe('disabled');
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/accounts/acc%202%2Fx/lock');
    expect(mock.mock.calls[0]![1]?.method).toBe('POST');
  });

  it.each([[['kassenwart', 'leser']], [[]]])('unlocks and always sends restore_roles %j', async (restore) => {
    const mock = stubFetch(() => jsonResponse(ACTIVE));
    const acc = await unlockAccount('acc-2', restore);
    expect(acc.status).toBe('active');
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/accounts/acc-2/unlock');
    expect(mock.mock.calls[0]![1]?.method).toBe('POST');
    expect(JSON.parse(String(mock.mock.calls[0]![1]?.body))).toEqual({ restore_roles: restore });
  });

  it('rejects an odd answer to lock', async () => {
    stubFetch(() => jsonResponse({ ...LOCKED, locked_roles: null }));
    expect((await failure(lockAccount('acc-2'))).code).toBe('invalid_response');
  });

  it('deletes', async () => {
    const mock = stubFetch(() => new Response(null, { status: 204 }));
    await deleteAccount('acc-2');
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/accounts/acc-2');
    expect(mock.mock.calls[0]![1]?.method).toBe('DELETE');
  });

  it('passes on the error code of the core', async () => {
    stubFetch(() => jsonResponse({ error: 'last_admin' }, 409));
    const err = await failure(deleteAccount('acc-2'));
    expect([err.status, err.code]).toEqual([409, 'last_admin']);
  });
});

describe('listNotices', () => {
  it('reads id, account and reason', async () => {
    const mock = stubFetch(() =>
      jsonResponse({ notices: [{ id: 'last_admin_left', account_id: 'acc-1', reason: 'member_erased' }] }),
    );
    expect(await listNotices()).toEqual([{ id: 'last_admin_left', accountId: 'acc-1', reason: 'member_erased' }]);
    expect(String(mock.mock.calls[0]?.[0])).toBe('/api/v1/accounts/notices');
  });

  it.each([
    [{}],
    [{ notices: [{ id: 'other', account_id: 'a', reason: 'member_left' }] }],
    [{ notices: [{ id: 'last_admin_left', account_id: 'a', reason: 'other' }] }],
    [{ notices: [{ id: 'last_admin_left', reason: 'member_left' }] }],
  ])('rejects %j', async (body) => {
    stubFetch(() => jsonResponse(body));
    expect((await failure(listNotices())).code).toBe('invalid_response');
  });
});
