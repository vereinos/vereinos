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
