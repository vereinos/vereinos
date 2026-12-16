import type { FakeServer } from './fake-server';

/** Fills the server with one of everything, so every page has rows with buttons. */
export function fill(server: FakeServer) {
  server.rates = [{ id: 'rate-1', fee_type_id: 'ft-erw', valid_from: '2020-01-01', amount_cents: 12000, period_kind: 'YEAR', due_offset_days: 30 }];
  server.reductions = [{ id: 'red-1', name: 'Schüler', kind: 'PERCENT', value: 50, needs_proof: true }];
  server.memberReductions = [
    { id: 'mr-1', member: 'm-anna', reduction_id: 'red-1', valid_from: '2027-01-01', valid_to: null, proof_checked_on: '2026-12-01' },
  ];
  server.payers = [{ member: 'm-bernd', payer_member: 'm-anna', method: 'DEBIT' }];
  server.openItems = [
    {
      member: 'm-anna',
      fee_type_id: 'ft-erw',
      period: '2027',
      department_id: 'dep-haupt',
      due_on: '2027-01-31',
      charged_cents: 12000,
      paid_cents: 2000,
      balance_cents: 10000,
      current_charge_id: 'c-1',
    },
  ];
}

/** A valid German IBAN of the examples of the standard, and a second one. */
export const IBAN = 'DE89370400440532013000';
export const IBAN2 = 'DE02120300000000202051';

/**
 * Ready for direct debits: prefix and creditor, the mandate TSV-1 of Anna
 * for Anna and Bernd (full IBAN known only to the server), a preview with
 * one debit and two skipped charges, and a collection CREATED.
 */
export function fillCollect(server: FakeServer) {
  server.settings.mandate_prefix = 'TSV';
  server.settings.creditor = {
    name: 'TSV Musterstadt',
    address: 'Weg 1\n12345 Musterstadt',
    creditor_id: 'DE98ZZZ09999999999',
    iban: 'DE02 •••• 2051',
    changed_at: '2026-11-01T09:00:00Z',
  };
  server.mandates = [
    {
      id: 'mandate-1',
      reference: 'TSV-1',
      holder_name: 'Anna Ahorn',
      holder_member: 'm-anna',
      iban: 'DE89 •••• 3000',
      status: 'ACTIVE',
      signed_on: '2026-10-01',
      ended_on: null,
      payers: ['m-anna', 'm-bernd'],
      amend_pending: false,
      iban_changed_on: null,
      expires_on: '2029-11-30',
    },
    {
      id: 'mandate-0',
      reference: 'TSV-0',
      holder_name: 'Clara Ceder',
      holder_member: null,
      iban: 'DE02 •••• 2051',
      status: 'REVOKED',
      signed_on: '2025-01-10',
      ended_on: '2026-02-01',
      payers: [],
      amend_pending: false,
      iban_changed_on: null,
      expires_on: null,
    },
  ];
  server.ibans.set('mandate-1', IBAN);
  server.ibans.set('mandate-0', IBAN2);
  server.prenotices.set('mandate-1', [{ id: 'pn-1', created_at: '2026-10-02T08:00:00Z', amount_cents: 12000, due_on: '2027-01-31', source: 'FORM' }]);
  server.collectionPreview = {
    earliest_date: '2026-11-26',
    collection_date: '2026-11-26',
    nb_of_txs: 1,
    ctrl_sum_cents: 24000,
    creditor_iban: 'DE02 •••• 2051',
    items: [{ mandate_reference: 'TSV-1', iban: '••••3000', amount_cents: 24000, charges: 2 }],
    skipped: [
      { charge_id: 'c-9', member: 'm-clara', fee_type_id: 'ft-erw', period: '2026', open_cents: 12000, reason: 'no_mandate' },
      { charge_id: 'c-8', member: 'm-bernd', fee_type_id: 'ft-tennis', period: '2026-Q1', open_cents: 3000, reason: 'credit' },
    ],
    creditor_change: null,
    restore_locked: false,
  };
  server.collections = [
    {
      id: 'coll-1',
      collection_date: '2026-11-26',
      state: 'CREATED',
      nb_of_txs: 1,
      ctrl_sum_cents: 24000,
      creditor_iban: '••••2051',
      file_sha256_prefix: '9f86d081884c',
      file_sha256_hint: 'collections.compareHash',
      created_at: '2026-11-23T09:00:00Z',
      state_at: '2026-11-23T09:00:00Z',
      items: [{ id: 'item-1', mandate_reference: 'TSV-1', iban: '••••3000', amount_cents: 24000, members: ['m-anna', 'm-bernd'] }],
    },
  ];
}
