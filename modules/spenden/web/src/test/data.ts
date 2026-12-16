import type { FakeServer } from './fake-server';

/** The address of the made-up external donor, which only the server holds. */
export const ERIKA_ADDRESS = { street: 'Lindenweg 7', postcode: '09111', city: 'Chemnitz', country: null };

/**
 * Fills the server with one of everything: complete settings, a notice,
 * the member Anna and the external Erika as donors, a donation of each
 * in 2026 and a cancelled one of Anna with its cancellation.
 */
export function fill(server: FakeServer) {
  server.settings = {
    ...server.settings,
    club_name: 'TSV Musterstadt e. V.',
    club_address: { street: 'Sportweg 1', postcode: '09111', city: 'Chemnitz' },
    tax_office: 'Chemnitz-Süd',
    tax_number: '215/123/45678',
    signer_name: 'Kassenwartin Muster',
    fee_clause: true,
    backup_confirmed_at: '2026-11-01T09:00:00Z',
    updated_at: '2026-11-01T09:00:00Z',
  };
  server.exemptions = [
    { id: 'ex-1', kind: 'FREISTELLUNG', office: 'Chemnitz-Süd', issued_on: '2025-03-01', period_to: 2023, purposes: ['des Sports'], created_at: '2026-11-01T09:00:00Z' },
  ];
  server.status = { state: 'ok', valid_until: '2030-03-01', warn_from: '2029-09-01', basis_id: 'ex-1' };
  server.addDonor({ id: 'donor-anna', kind: 'member', member: 'm-anna' });
  server.addDonor({ id: 'donor-erika', kind: 'external', name: 'Erika Muster' }, ERIKA_ADDRESS);
  server.addDonation({ id: 'don-1', donor_id: 'donor-anna', received_on: '2026-02-01', amount_cents: 5000, member_obligation: false });
  server.addDonation({ id: 'don-2', donor_id: 'donor-erika', received_on: '2026-03-15', amount_cents: 12000, method: 'CASH', earmark: 'Jugendarbeit' });
}

/**
 * Adds receipts to fill: Erika's donation of 01.05.2026 (30,00 €) is in
 * 2026-0001 (valid); 2026-0002 of Anna (20,00 € of 01.06.2026) is revoked,
 * not replaced, its donation open again.
 */
export function fillReceipts(server: FakeServer) {
  server.addDonation({ id: 'don-3', donor_id: 'donor-erika', received_on: '2026-05-01', amount_cents: 3000 });
  server.addDonation({ id: 'don-4', donor_id: 'donor-anna', received_on: '2026-06-01', amount_cents: 2000, member_obligation: false });
  server.addReceipt({ id: 'rec-1', number: '2026-0001', donor_id: 'donor-erika', total_cents: 3000, issued_on: '2026-05-02' }, ['don-3']);
  server.addReceipt({ id: 'rec-2', number: '2026-0002', donor_id: 'donor-anna', total_cents: 2000, issued_on: '2026-06-02', state: 'REVOKED', address_source: 'MANUAL' }, ['don-4']);
  server.printed.add('rec-1');
  server.settings.next_numbers = { '2026': 3 };
}
