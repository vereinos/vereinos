import { afterEach, describe, expect, it } from 'vitest';
import {
  CHANGE_DRAFT_KEY,
  changeNeedsConfirmation,
  changeTaskKey,
  clearChangeDraft,
  compareEntries,
  issuesInvite,
  newChangeDraft,
  ownLoss,
  planChange,
  readChangeDraft,
  rolesAfter,
  sameRoles,
  writeChangeDraft,
  type Current,
  type Wanted,
} from './person-change';
import { runTasks } from './person-wizard';

const FB = 'dep-fb';
const TENNIS = 'dep-tennis';

function current(over: Partial<Current> = {}): Current {
  return { state: 'account', accountId: 'acc-2', invite: null, groupIds: ['g1'], roles: [{ role: 'kassenwart' }, { role: 'leitung', department: FB }], ...over };
}

function want(over: Partial<Wanted> = {}): Wanted {
  return { groupIds: ['g1'], roles: [{ role: 'kassenwart' }, { role: 'leitung', department: FB }], access: null, rolesAllowed: true, ...over };
}

const keys = (c: Current, w: Wanted, toCreate: ReadonlySet<string> = new Set()) => planChange(c, w, toCreate).map(changeTaskKey);

describe('planChange', () => {
  it.each<[string, Current, Wanted, string[]]>([
    ['nothing changes', current(), want(), []],
    ['roles in another order', current(), want({ roles: [{ role: 'leitung', department: FB }, { role: 'kassenwart' }] }), []],
    [
      'a role swapped: give first, then take',
      current(),
      want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }),
      ['assign:pruefer', 'unassign:kassenwart'],
    ],
    [
      'another department is two writes',
      current(),
      want({ roles: [{ role: 'kassenwart' }, { role: 'leitung', department: TENNIS }] }),
      [`assign:leitung@${TENNIS}`, `unassign:leitung@${FB}`],
    ],
    ['groups before roles', current(), want({ groupIds: ['g2'], roles: [{ role: 'kassenwart' }] }), ['groupAdd:g2', 'groupRemove:g1', `unassign:leitung@${FB}`]],
    ['a locked account keeps its roles', current({ state: 'locked' }), want({ roles: [] }), []],
    ['without the right to change roles only groups', current(), want({ roles: [], groupIds: [], rolesAllowed: false }), ['groupRemove:g1']],
    ['invited, same roles: the invitation stays', current({ state: 'invited', accountId: null }), want({ access: 'link' }), []],
    ['invited, other roles: a new invitation', current({ state: 'invited', accountId: null }), want({ roles: [{ role: 'kassenwart' }], access: 'link' }), ['invite']],
    ['no access, link chosen', current({ state: 'none', accountId: null, roles: [] }), want({ roles: [{ role: 'kassenwart' }], access: 'link' }), ['invite']],
    ['no access, none chosen: roles are not written', current({ state: 'none', accountId: null, roles: [] }), want({ roles: [{ role: 'kassenwart' }], access: 'none' }), []],
  ])('%s', (_name, c, w, expected) => {
    expect(keys(c, w)).toEqual(expected);
  });

  it('creates a missing template first, only once and only when the role is given', () => {
    const c = current({ roles: [] });
    expect(keys(c, want({ roles: [{ role: 'abteilungsleitung', department: FB }, { role: 'abteilungsleitung', department: TENNIS }] }), new Set(['abteilungsleitung']))).toEqual([
      'template:abteilungsleitung',
      `assign:abteilungsleitung@${FB}`,
      `assign:abteilungsleitung@${TENNIS}`,
    ]);
    expect(keys(current({ state: 'none', accountId: null, roles: [] }), want({ roles: [{ role: 'abteilungsleitung' }], access: 'none' }), new Set(['abteilungsleitung']))).toEqual([]);
  });

  it('asks for a confirmation for everything but groups', () => {
    expect(changeNeedsConfirmation(planChange(current(), want({ groupIds: [] }), new Set()))).toBe(false);
    expect(changeNeedsConfirmation(planChange(current(), want({ roles: [] }), new Set()))).toBe(true);
  });

  it('writes nothing twice: after a partial failure the plan from the new state holds only the rest', async () => {
    const w = want({ groupIds: ['g2'], roles: [{ role: 'pruefer' }] });
    const first = planChange(current(), w, new Set());
    const ran: string[] = [];
    const result = await runTasks(first, new Set(), async (t) => {
      if (t.kind === 'assign') throw new Error('offline');
      ran.push(changeTaskKey(t));
    }, changeTaskKey);
    expect(ran).toEqual(['groupAdd:g2', 'groupRemove:g1']);
    expect(result.failed?.task).toEqual({ kind: 'assign', role: { role: 'pruefer' } });
    // The state read again: the groups are done.
    const again = planChange(current({ groupIds: ['g2'] }), w, new Set()).map(changeTaskKey);
    expect(again).toEqual(['assign:pruefer', 'unassign:kassenwart', `unassign:leitung@${FB}`]);
  });
});

describe('rolesAfter and issuesInvite', () => {
  it('names the roles of the account, the new invitation, or none without access', () => {
    expect(rolesAfter(current(), want({ roles: [{ role: 'pruefer' }] }))).toEqual([{ role: 'pruefer' }]);
    expect(rolesAfter(current({ state: 'locked' }), want({ roles: [] }))).toEqual(current().roles);
    expect(rolesAfter(current({ state: 'none', roles: [] }), want({ access: 'none' }))).toEqual([]);
    expect(rolesAfter(current({ state: 'none', roles: [] }), want({ access: 'mail', roles: [{ role: 'pruefer' }] }))).toEqual([{ role: 'pruefer' }]);
    expect(issuesInvite(current({ state: 'invited' }), want({ rolesAllowed: false, roles: [] }))).toBe(false);
  });

  it('compares roles as sets', () => {
    expect(sameRoles([{ role: 'a' }, { role: 'b', department: FB }], [{ role: 'b', department: FB }, { role: 'a' }])).toBe(true);
    expect(sameRoles([{ role: 'b', department: FB }], [{ role: 'b' }])).toBe(false);
  });
});

describe('ownLoss', () => {
  const groupRoles = new Map([['g1', ['zeugwart']]]);
  it('names what the own account loses directly and through a group it leaves, unless it stays', () => {
    const c = current({ accountId: 'me' });
    const tasks = planChange(c, want({ groupIds: [], roles: [{ role: 'leitung', department: FB }] }), new Set());
    expect(ownLoss(c, tasks, 'me', new Set(['leitung']), groupRoles)).toEqual(['zeugwart', 'kassenwart']);
    expect(ownLoss(c, tasks, 'me', new Set(['leitung', 'zeugwart']), groupRoles)).toEqual(['kassenwart']);
    expect(ownLoss(c, tasks, 'someone-else', new Set(), groupRoles)).toEqual([]);
  });
});

describe('compareEntries', () => {
  it('marks what goes before and what comes after', () => {
    const out = compareEntries(
      [
        { key: 'a', text: 'Kassenwart' },
        { key: 'b', text: 'Zeugwart' },
      ],
      [
        { key: 'b', text: 'Zeugwart' },
        { key: 'c', text: 'Kassenprüfung' },
      ],
    );
    expect(out.before).toEqual([{ key: 'a', text: 'Kassenwart', mark: 'gone' }, { key: 'b', text: 'Zeugwart' }]);
    expect(out.after).toEqual([{ key: 'b', text: 'Zeugwart' }, { key: 'c', text: 'Kassenprüfung', mark: 'new' }]);
  });
});

describe('the change draft', () => {
  afterEach(() => window.sessionStorage.clear());

  it('keeps only its fields, for the same member, and is gone after clearing', () => {
    const d = newChangeDraft('m1', current(), 2);
    writeChangeDraft({ ...d, extra: 'birthday' } as typeof d);
    expect(JSON.parse(window.sessionStorage.getItem(CHANGE_DRAFT_KEY)!)).not.toHaveProperty('extra');
    expect(readChangeDraft('m1', 5)).toEqual(d);
    expect(readChangeDraft('m2', 5)).toBeNull();
    clearChangeDraft();
    expect(readChangeDraft('m1', 5)).toBeNull();
    expect(window.localStorage.length).toBe(0);
  });

  it('drops a draft that does not read as one', () => {
    window.sessionStorage.setItem(CHANGE_DRAFT_KEY, JSON.stringify({ memberId: 'm1', step: 9, groupIds: [], roles: [], access: null }));
    expect(readChangeDraft('m1', 5)).toBeNull();
    window.sessionStorage.setItem(CHANGE_DRAFT_KEY, '{');
    expect(readChangeDraft('m1', 5)).toBeNull();
  });
});
