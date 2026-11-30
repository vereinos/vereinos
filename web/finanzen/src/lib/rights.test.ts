import { describe, expect, it } from 'vitest';
import { type Me, RIGHT_BOOK, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from '@/types';
import { permissionsOf } from './rights';

type Case = [name: string, rights: string[], subCash: Me['sub_cash'], bookAccounts: 'all' | string[], book: boolean, scoped: boolean];

describe('permissionsOf', () => {
  it.each<Case>([
    ['lesen + buchen', [RIGHT_READ, RIGHT_BOOK], undefined, 'all', true, false],
    ['lesen + buchen + teilkasse', [RIGHT_READ, RIGHT_BOOK, RIGHT_SUB_CASH], { account_ids: ['K1'] }, 'all', true, false],
    ['lesen + teilkasse with [K1]', [RIGHT_READ, RIGHT_SUB_CASH], { account_ids: ['K1'] }, ['K1'], true, true],
    ['lesen + teilkasse with []', [RIGHT_READ, RIGHT_SUB_CASH], { account_ids: [] }, [], false, true],
    ['lesen + teilkasse without sub_cash', [RIGHT_READ, RIGHT_SUB_CASH], undefined, [], false, true],
    ['teilkasse alone', [RIGHT_SUB_CASH], { account_ids: ['K1', 'K3'] }, ['K1', 'K3'], true, true],
    ['teilkasse alone without sub_cash', [RIGHT_SUB_CASH], undefined, [], false, true],
    ['lesen alone', [RIGHT_READ], { account_ids: ['K1'] }, [], false, false],
  ])('%s', (_, rights, subCash, bookAccounts, book, scoped) => {
    const may = permissionsOf(rights, subCash);
    expect(may.bookAccounts).toEqual(bookAccounts);
    expect(may.book).toBe(book);
    expect(may.scoped).toBe(scoped);
    expect(may.mayBook('K1')).toBe(bookAccounts === 'all' || bookAccounts.includes('K1'));
    expect(may.mayBook('B1')).toBe(bookAccounts === 'all');
  });

  it.each<[string, string[], boolean, boolean]>([
    ['lesen alone', [RIGHT_READ], false, false],
    ['lesen + buchen', [RIGHT_READ, RIGHT_BOOK], true, true],
    ['lesen + bestaetigen', [RIGHT_READ, RIGHT_CONFIRM], true, true],
    ['teilkasse alone', [RIGHT_SUB_CASH], true, false],
    ['lesen + teilkasse', [RIGHT_READ, RIGHT_SUB_CASH], true, false],
    ['buchen without access', [RIGHT_BOOK], false, false],
  ])('approvals: %s', (_, rights, approvals, decide) => {
    expect(permissionsOf(rights, { account_ids: ['K1'] })).toMatchObject({ approvals, decide });
  });

  it('the mixed form keeps the rest of finanzen.lesen: no sub cash box alone, the overview but no audit', () => {
    const may = permissionsOf([RIGHT_READ, RIGHT_SUB_CASH], { account_ids: ['K1'] });
    expect(may).toMatchObject({ read: true, subCash: false, access: true, close: false, confirm: false, audit: false, setup: false });
  });

  type Rev = [name: string, rights: string[], subCash: Me['sub_cash'], account: string, pair: string | null, transfer: boolean, want: boolean];
  it.each<Rev>([
    ['not scoped: entry on B1', [RIGHT_READ, RIGHT_BOOK], undefined, 'B1', null, false, true],
    ['not scoped: transfer with an unknown half', [RIGHT_READ, RIGHT_BOOK], undefined, 'K1', null, true, true],
    ['not scoped, with teilkasse: transfer K1↔B1', [RIGHT_READ, RIGHT_BOOK, RIGHT_SUB_CASH], { account_ids: ['K1'] }, 'K1', 'B1', true, true],
    ['scoped: income on K1', [RIGHT_SUB_CASH], { account_ids: ['K1', 'K2'] }, 'K1', null, false, true],
    ['scoped: transfer K1↔K2', [RIGHT_SUB_CASH], { account_ids: ['K1', 'K2'] }, 'K1', 'K2', true, true],
    ['scoped: transfer K1↔B1', [RIGHT_READ, RIGHT_SUB_CASH], { account_ids: ['K1', 'K2'] }, 'K1', 'B1', true, false],
    ['scoped: transfer with pair_account_id null', [RIGHT_SUB_CASH], { account_ids: ['K1', 'K2'] }, 'K1', null, true, false],
    ['scoped: income on B1', [RIGHT_READ, RIGHT_SUB_CASH], { account_ids: ['K1', 'K2'] }, 'B1', null, false, false],
    ['scoped without sub_cash: transfer K1↔K2', [RIGHT_SUB_CASH], undefined, 'K1', 'K2', true, false],
    ['scoped without sub_cash: income on K1', [RIGHT_READ, RIGHT_SUB_CASH], undefined, 'K1', null, false, false],
  ])('mayReverse, %s', (_, rights, subCash, account, pair, transfer, want) => {
    const may = permissionsOf(rights, subCash);
    expect(may.mayReverse({ account_id: account, transfer_pair_id: transfer ? 'p' : null, pair_account_id: pair })).toBe(want);
  });

  it.each<[string, string[], boolean]>([
    ['einrichten + buchen', [RIGHT_READ, RIGHT_SETUP, RIGHT_BOOK], true],
    ['einrichten alone', [RIGHT_READ, RIGHT_SETUP], false],
    ['buchen alone', [RIGHT_READ, RIGHT_BOOK], false],
    ['einrichten + teilkasse', [RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH], false],
  ])('cashBox, %s', (_, rights, want) => {
    expect(permissionsOf(rights, { account_ids: ['K1'] }).cashBox).toBe(want);
  });
});
