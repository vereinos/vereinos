import { describe, expect, it } from 'vitest';
import { jsonResponse, stubApi } from '@/test/render';
import { ApiError } from './auth';
import { getRegister } from './records';

const API = 'GET /api/v1/privacy/records';
const text = (s: string) => ({ de: `${s} (de)`, en: `${s} (en)` });
const record = {
  id: 'notes',
  storage: 'notes',
  purpose: text('Zweck'),
  data_categories: text('Datenarten'),
  data_subjects: text('Mitglieder'),
  legal_basis: text('Art. 6'),
  retention: text('Frist'),
  retention_days: null,
  recipients: text('Niemand'),
};
const register = (core: unknown, modules: unknown[] = []) => ({
  generated_at: '2026-11-04T09:30:00Z',
  lang: 'de',
  controller: { club_name: 'TSV', address: '', representation: '', contact: '', dpo_appointed: null, dpo_contact: '', missing: [] },
  core,
  modules,
  toms: [],
});

async function load(body: unknown) {
  stubApi({ routes: { [API]: () => jsonResponse(body) } });
  return getRegister('de');
}

describe('getRegister', () => {
  it('reads a part in v1 without the fields of v2', async () => {
    const r = await load(
      register({ contract: 'vos-records.v1', module: 'core', records: [record] }, [
        { id: 'imkerei', name: 'Imkerei', status: 'ok', contract: 'vos-records.v1', toms: [], records: [record] },
        { id: 'chat', name: 'Chat', status: 'unreachable', toms: [], records: [] },
      ]),
    );
    expect(r.coreContract).toBe('v1');
    expect(r.core[0]!.recipientCategories).toBeUndefined();
    expect(r.core[0]!.thirdCountryTransfers).toBeUndefined();
    expect('recipientCategories' in r.core[0]!).toBe(false);
    expect(r.modules[0]!).toMatchObject({ contract: 'v1', toms: [] });
    expect(r.modules[0]!.records[0]!.recipientCategories).toBeUndefined();
    expect(r.modules[1]!).toMatchObject({ contract: null, toms: [], records: [] });
  });

  it('reads a part in v2 completely and keeps unknown values as text', async () => {
    const transfer = { country: 'US', recipient: text('Anbieter'), safeguard: 'later', details: text('DPF') };
    const r = await load(
      register({ contract: 'vos-records.v2', module: 'core', toms: [], records: [{ ...record, recipient_categories: [], third_country_transfers: [] }] }, [
        {
          id: 'karte',
          name: 'Karte',
          status: 'ok',
          contract: 'vos-records.v2',
          toms: [text('Klick')],
          records: [{ ...record, recipient_categories: ['third_party', 'robots'], third_country_transfers: [transfer] }],
        },
      ]),
    );
    expect(r.coreContract).toBe('v2');
    expect(r.core[0]!.recipientCategories).toEqual([]);
    expect(r.core[0]!.thirdCountryTransfers).toEqual([]);
    expect(r.modules[0]!.contract).toBe('v2');
    expect(r.modules[0]!.toms).toEqual([text('Klick')]);
    expect(r.modules[0]!.records[0]!.recipientCategories).toEqual(['third_party', 'robots']);
    expect(r.modules[0]!.records[0]!.thirdCountryTransfers).toEqual([transfer]);
  });

  it.each([
    ['transfers not an array', { third_country_transfers: 'x' }],
    ['transfers null', { third_country_transfers: null }],
    ['a category not a string', { recipient_categories: [1] }],
    ['a transfer without details', { third_country_transfers: [{ country: 'US', recipient: text('A'), safeguard: 'scc' }] }],
    ['a country not a string', { third_country_transfers: [{ country: 1, recipient: text('A'), safeguard: 'scc', details: text('D') }] }],
  ])('refuses %s', async (_, fields) => {
    const body = register({ contract: 'vos-records.v2', module: 'core', toms: [], records: [{ ...record, ...fields }] });
    await expect(load(body)).rejects.toEqual(new ApiError(200, 'invalid_response'));
  });

  it.each([
    ['an unknown contract', { contract: 'vos-records.v9' }],
    ['measures not a list', { toms: 'x' }],
    ['a measure not a text', { toms: ['x'] }],
  ])('refuses a module with %s', async (_, fields) => {
    const mod = { id: 'karte', name: 'Karte', status: 'ok', contract: 'vos-records.v2', toms: [], records: [], ...fields };
    const body = register({ contract: 'vos-records.v2', module: 'core', toms: [], records: [] }, [mod]);
    await expect(load(body)).rejects.toEqual(new ApiError(200, 'invalid_response'));
  });
});
