import { describe, expect, it } from 'vitest';
import { type Me, RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH } from '@/types';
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

  it('the mixed form keeps the rest of finanzen.lesen: no sub cash box alone, the overview but no audit', () => {
    const may = permissionsOf([RIGHT_READ, RIGHT_SUB_CASH], { account_ids: ['K1'] });
    expect(may).toMatchObject({ read: true, subCash: false, access: true, close: false, confirm: false, audit: false, setup: false });
  });
});
