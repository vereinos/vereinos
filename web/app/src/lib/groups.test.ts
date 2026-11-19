import { createElement } from 'react';
import { I18nextProvider } from 'react-i18next';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n, type Language } from '@/i18n';
import { jsonResponse, render, stubApi } from '@/test/render';
import { ApiError } from './auth';
import { AuthProvider } from './auth-context';
import {
  getGroup,
  handedOverGroupName,
  handOverGroupName,
  listGroups,
  memberIdsInGroup,
  previewRule,
  readGroupsWizard,
  saveGroupsWizard,
  suggestKey,
  uniqueKey,
  useGroupErrorText,
  validKey,
  WIZARD_STORAGE_KEY,
} from './groups';

describe('handing a name to the assistant', () => {
  it('gives the name once, so a reload starts without it', () => {
    handOverGroupName('Jugend Fußball');
    expect(handedOverGroupName()).toBe('Jugend Fußball');
    expect(handedOverGroupName()).toBe('');
  });
});

describe('suggestKey', () => {
  it('derives the key as the core does', () => {
    for (const [name, key] of [
      ['Übungsleiter', 'uebungsleiter'],
      ['Jugend Fußball', 'jugend-fussball'],
      ['  Vorstand & Beirat!  ', 'vorstand-beirat'],
      ['Łódź Żak', 'lodz-zak'],
      ['U-17 (2025)', 'u-17-2025'],
      ['!!!', 'group'],
      ['日本', 'group'],
      ['a'.repeat(70), 'a'.repeat(64)],
      [`${'a'.repeat(63)} b`, 'a'.repeat(63)],
    ]) {
      expect(suggestKey(name!), name).toBe(key);
      expect(validKey(suggestKey(name!))).toBe(true);
    }
  });

  it('appends a number while a key is taken', () => {
    expect(uniqueKey('trainer', new Set())).toBe('trainer');
    expect(uniqueKey('trainer', new Set(['trainer', 'trainer-2']))).toBe('trainer-3');
    expect(uniqueKey('a'.repeat(64), new Set(['a'.repeat(64)]))).toBe(`${'a'.repeat(62)}-2`);
  });

  it('checks keys', () => {
    expect(validKey('jugend-2')).toBe(true);
    expect(validKey('Jugend')).toBe(false);
    expect(validKey('ä')).toBe(false);
    expect(validKey('a'.repeat(65))).toBe(false);
  });
});

describe('the client', () => {
  it('reads groups, their rule and count, and refuses a broken answer', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        jsonResponse({
          groups: [
            { id: 'g1', key: 'k', name: 'Übungsleiter', kind: 'manual', count: 2 },
            { id: 'g2', key: 'j', name: 'Jugend', kind: 'rule', rule: [{ department_id: 'd', subtree: true, fee_type_id: null }], count: 5 },
          ],
        }),
      ),
    );
    expect(await listGroups()).toEqual([
      { id: 'g1', key: 'k', name: 'Übungsleiter', kind: 'manual', rule: [], count: 2 },
      { id: 'g2', key: 'j', name: 'Jugend', kind: 'rule', rule: [{ departmentId: 'd', subtree: true, feeTypeId: null }], count: 5 },
    ]);
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ groups: [{ id: 'g', name: 'X', kind: 'auto', count: 1 }] })));
    await expect(listGroups()).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('reads one group with the ids of its roles', async () => {
    const mock = vi.fn(async () => jsonResponse({ id: 'g1', key: 'k', name: 'Übungsleiter', kind: 'manual', rule: null, count: 2, role_ids: ['trainer'] }));
    vi.stubGlobal('fetch', mock);
    expect(await getGroup('g 1')).toEqual({ id: 'g1', key: 'k', name: 'Übungsleiter', kind: 'manual', rule: [], count: 2, roleIds: ['trainer'] });
    expect(String((mock.mock.calls[0] as unknown[])[0])).toBe('/api/v1/groups/g%201');
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ id: 'g1', key: 'k', name: 'X', kind: 'manual', count: 2 })));
    expect((await getGroup('g1')).roleIds).toEqual([]);
    vi.stubGlobal('fetch', vi.fn(async () => jsonResponse({ id: 'g1', key: 'k', name: 'X', kind: 'manual', count: 2, role_ids: [1] })));
    await expect(getGroup('g1')).rejects.toMatchObject({ code: 'invalid_response' });
  });

  it('sends the rule for the preview and reads the count only', async () => {
    const mock = vi.fn(async () => jsonResponse({ count: 7 }));
    vi.stubGlobal('fetch', mock);
    expect(await previewRule([{ departmentId: 'd', subtree: false, feeTypeId: 'f' }])).toBe(7);
    expect(mock).toHaveBeenCalledWith(
      '/api/v1/groups/preview',
      expect.objectContaining({ method: 'POST', body: '{"rule":[{"department_id":"d","subtree":false,"fee_type_id":"f"}]}' }),
    );
  });

  it('asks the member list for the members of a group, with the id only', async () => {
    const mock = vi.fn(async () => jsonResponse({ members: [{ id: 'm1' }, { id: 'm2' }], limit: 500, offset: 0 }));
    vi.stubGlobal('fetch', mock);
    expect([...(await memberIdsInGroup('g1'))]).toEqual(['m1', 'm2']);
    expect(String((mock.mock.calls[0] as unknown[])[0])).toBe('/api/v1/members?status=all&group=g1&limit=500&offset=0');
  });
});

describe('the hint of the assistant', () => {
  afterEach(() => window.localStorage.clear());

  it('remembers "later" and "not now" in this browser, and nothing else', () => {
    expect(readGroupsWizard()).toBe('open');
    saveGroupsWizard('dismissed');
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBe('dismissed');
    expect(readGroupsWizard()).toBe('dismissed');
    saveGroupsWizard('open');
    expect(window.localStorage.getItem(WIZARD_STORAGE_KEY)).toBeNull();
    window.localStorage.setItem(WIZARD_STORAGE_KEY, '{"name":"x"}');
    expect(readGroupsWizard()).toBe('open');
  });

  it('survives a blocked storage', () => {
    const spy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(readGroupsWizard()).toBe('open');
    spy.mockRestore();
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(() => saveGroupsWizard('later')).not.toThrow();
    set.mockRestore();
  });
});

/** useGroupErrorText of the given language. */
async function errorText(language: Language): Promise<(err: unknown) => string> {
  stubApi();
  let fn: ((err: unknown) => string) | undefined;
  function Probe() {
    fn = useGroupErrorText();
    return null;
  }
  await render(createElement(I18nextProvider, { i18n: createI18n(language) }, createElement(AuthProvider, null, createElement(Probe))));
  return fn!;
}

// Every code of the groups API (part 2a), each with the field it comes with.
const CASES: [string, ApiError][] = [
  ['exists name', new ApiError(409, 'exists', { name: 'exists' })],
  ['exists key', new ApiError(409, 'exists', { key: 'exists' })],
  ['exists', new ApiError(409, 'exists')],
  ['rule_group', new ApiError(409, 'rule_group')],
  ['not found', new ApiError(404, 'not_found')],
  ['name required', new ApiError(400, 'invalid', { name: 'required' })],
  ['name too_long', new ApiError(400, 'invalid', { name: 'too_long' })],
  ['name invalid_chars', new ApiError(400, 'invalid', { name: 'invalid_chars' })],
  ['key required', new ApiError(400, 'invalid', { key: 'required' })],
  ['key too_long', new ApiError(400, 'invalid', { key: 'too_long' })],
  ['key invalid_chars', new ApiError(400, 'invalid', { key: 'invalid_chars' })],
  ['kind required', new ApiError(400, 'invalid', { kind: 'required' })],
  ['kind invalid', new ApiError(400, 'invalid', { kind: 'invalid' })],
  ['kind fixed', new ApiError(400, 'invalid', { kind: 'fixed' })],
  ['rule required', new ApiError(400, 'invalid', { rule: 'required' })],
  ['rule too_many', new ApiError(400, 'invalid', { rule: 'too_many' })],
  ['rule invalid', new ApiError(400, 'invalid', { rule: 'invalid' })],
  ['line duplicate', new ApiError(400, 'invalid', { 'rule.2': 'duplicate' })],
  ['department unknown', new ApiError(400, 'invalid', { 'rule.0.department_id': 'unknown' })],
  ['fee type unknown', new ApiError(400, 'invalid', { 'rule.1.fee_type_id': 'unknown' })],
  ['fee type other_department', new ApiError(400, 'invalid', { 'rule.0.fee_type_id': 'other_department' })],
  ['subtree invalid', new ApiError(400, 'invalid', { 'rule.0.subtree': 'invalid' })],
  ['member unknown', new ApiError(400, 'invalid', { member_id: 'unknown' })],
  ['member left', new ApiError(400, 'invalid', { member_id: 'left' })],
  ['groups too_many', new ApiError(400, 'invalid', { groups: 'too_many' })],
  ['day invalid_date', new ApiError(400, 'invalid', { on: 'invalid_date' })],
  ['filter conflict', new ApiError(400, 'invalid', { group: 'conflict' })],
];

// A raw code or key: with an underscore, an i18n key or a field path. Codes of
// one word are plain words in English, so they count only as the whole text.
const RAW = /_|groups\.|errors\.|rule\.\d/;
const CODES = ['exists', 'required', 'unknown', 'duplicate', 'fixed', 'left', 'invalid', 'conflict'];

describe('useGroupErrorText', () => {
  for (const language of ['de', 'en'] as const) {
    it(`names every code of the API in its own words (${language})`, async () => {
      const text = await errorText(language);
      const seen = new Map<string, string>();
      for (const [name, err] of CASES) {
        const s = text(err);
        expect(s, name).not.toBe('');
        expect(s, name).not.toMatch(RAW);
        expect(CODES, name).not.toContain(s.toLowerCase());
        expect(seen.get(s), `${name} says the same as ${seen.get(s)}`).toBeUndefined();
        seen.set(s, name);
      }
      // Lines of a rule are named by their number, counted from one.
      expect(text(new ApiError(400, 'invalid', { 'rule.2': 'duplicate' }))).toContain('3');
    });
  }

  it('falls back to a general text for what it does not know', async () => {
    const text = await errorText('de');
    expect(text(new ApiError(400, 'invalid', { colour: 'odd_code' }))).toBe('Bitte prüfe die Angaben.');
    expect(text(new ApiError(400, 'invalid', { name: 'odd_code' }))).toBe('Bitte prüfe die Angaben.');
    expect(text(new ApiError(500, 'internal'))).toBe('Das hat nicht geklappt. Versuch es bitte noch einmal.');
    expect(text(new Error('network'))).toBe('Das hat nicht geklappt. Versuch es bitte noch einmal.');
    expect(text(new ApiError(403, 'forbidden'))).toBe('Dafür fehlt dir die Berechtigung.');
  });
});
