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
  rebaseDraft,
  retryPlan,
  rolesAfter,
  sameRoles,
  writeChangeDraft,
  type Current,
  type Wanted,
} from './person-change';
import { runTasks, type RoleChoice } from './person-wizard';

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
      "someone else's role swapped: take first, then give",
      current(),
      want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }),
      ['unassign:kassenwart', 'assign:pruefer'],
    ],
    [
      'another department is two writes',
      current(),
      want({ roles: [{ role: 'kassenwart' }, { role: 'leitung', department: TENNIS }] }),
      [`unassign:leitung@${FB}`, `assign:leitung@${TENNIS}`],
    ],
    ['groups before roles', current(), want({ groupIds: ['g2'], roles: [{ role: 'kassenwart' }] }), ['groupAdd:g2', 'groupRemove:g1', `unassign:leitung@${FB}`]],
    ['a locked account keeps its roles', current({ state: 'locked' }), want({ roles: [] }), []],
    ['without the right to change roles only groups', current(), want({ roles: [], groupIds: [], rolesAllowed: false }), ['groupRemove:g1']],
    ['invited, same roles: the invitation stays', current({ state: 'invited', accountId: null }), want({ access: 'link' }), []],
    ['invited, other roles: a new invitation', current({ state: 'invited', accountId: null }), want({ roles: [{ role: 'kassenwart' }], access: 'link' }), [`invite:invited:kassenwart,leitung@${FB}`]],
    ['no access, link chosen', current({ state: 'none', accountId: null, roles: [] }), want({ roles: [{ role: 'kassenwart' }], access: 'link' }), ['invite:none:']],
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

  it('gives the own roles first, so one keeps the right to give', () => {
    expect(planChange(current(), want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }), new Set(), true).map(changeTaskKey)).toEqual([
      'assign:pruefer',
      'unassign:kassenwart',
    ]);
  });

  it('asks for a confirmation for everything but groups', () => {
    expect(changeNeedsConfirmation(planChange(current(), want({ groupIds: [] }), new Set()))).toBe(false);
    expect(changeNeedsConfirmation(planChange(current(), want({ roles: [] }), new Set()))).toBe(true);
  });

  it('writes nothing twice: after a partial failure the plan from the new state holds only the rest', async () => {
    const w = want({ groupIds: ['g2'], roles: [{ role: 'pruefer' }] });
    const first = planChange(current(), w, new Set());
    const ran: string[] = [];
    const result = await runTasks(
      first,
      new Set(),
      async (t) => {
        if (t.kind === 'unassign') throw new Error('offline');
        ran.push(changeTaskKey(t));
      },
      changeTaskKey,
    );
    expect(ran).toEqual(['groupAdd:g2', 'groupRemove:g1']);
    expect(result.failed?.task).toEqual({ kind: 'unassign', role: { role: 'kassenwart' } });
    // The state read again: the groups are done.
    const again = planChange(current({ groupIds: ['g2'] }), w, new Set()).map(changeTaskKey);
    expect(again).toEqual(['unassign:kassenwart', `unassign:leitung@${FB}`, 'assign:pruefer']);
    expect(retryPlan(planChange(current({ groupIds: ['g2'] }), w, new Set()), first)?.map(changeTaskKey)).toEqual(again);
  });
});

describe('retryPlan', () => {
  const shown = planChange(current(), want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }), new Set());

  it('writes only what is left of the confirmed plan', () => {
    const fresh = planChange(current({ roles: [{ role: 'leitung', department: FB }] }), want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }), new Set());
    expect(retryPlan(fresh, shown)?.map(changeTaskKey)).toEqual(['assign:pruefer']);
    expect(retryPlan([], shown)).toEqual([]);
  });

  it('refuses a plan that writes more than was confirmed', () => {
    // A role taken meanwhile would be given back by the absolute draft: not without asking.
    const fresh = planChange(current({ roles: [{ role: 'kassenwart' }] }), want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }), new Set());
    expect(fresh.map(changeTaskKey)).toContain(`assign:leitung@${FB}`);
    expect(retryPlan(fresh, shown)).toBeNull();
    // A role given meanwhile would be taken.
    const more = planChange(current({ roles: [...current().roles, { role: 'leser' }] }), want({ roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] }), new Set());
    expect(retryPlan(more, shown)).toBeNull();
    // The invitation was redeemed meanwhile: roles of an account instead of an invitation.
    const invited = current({ state: 'invited', accountId: null, roles: [{ role: 'kassenwart' }] });
    const w = want({ roles: [{ role: 'pruefer' }], access: 'link' });
    expect(retryPlan(planChange(current({ roles: [{ role: 'kassenwart' }] }), w, new Set()), planChange(invited, w, new Set()))).toBeNull();
  });

  describe('a new invitation', () => {
    const w = want({ roles: [{ role: 'pruefer' }], access: 'link' });
    const none = current({ state: 'none', accountId: null, roles: [] });
    const invited = (roles: RoleChoice[]) => current({ state: 'invited', accountId: null, roles });

    it('is written again on the same state', () => {
      expect(retryPlan(planChange(none, w, new Set()), planChange(none, w, new Set()))?.map(changeTaskKey)).toEqual(['invite:none:']);
      const open = invited([{ role: 'kassenwart' }, { role: 'leitung', department: FB }]);
      // The order of the roles of the open invitation does not matter.
      const reordered = invited([{ role: 'leitung', department: FB }, { role: 'kassenwart' }]);
      expect(retryPlan(planChange(reordered, w, new Set()), planChange(open, w, new Set()))?.map(changeTaskKey)).toEqual([`invite:invited:kassenwart,leitung@${FB}`]);
    });

    it('needs a new confirmation when someone invited the person meanwhile', () => {
      // Shown: no access, a link. Meanwhile another invitation was issued: the new one would replace it.
      expect(retryPlan(planChange(invited([{ role: 'kassenwart' }]), w, new Set()), planChange(none, w, new Set()))).toBeNull();
    });

    it('needs a new confirmation when the roles of the open invitation changed meanwhile', () => {
      expect(retryPlan(planChange(invited([{ role: 'leser' }]), w, new Set()), planChange(invited([{ role: 'kassenwart' }]), w, new Set()))).toBeNull();
    });
  });
});

describe('rebaseDraft', () => {
  const draft = () => ({ ...newChangeDraft('m1', current(), 4), groupIds: ['g1', 'g2'], roles: [{ role: 'pruefer' }, { role: 'leitung', department: FB }] });

  it('keeps the draft as it is when nothing changed meanwhile', () => {
    const out = rebaseDraft(draft(), current());
    expect(out.changed).toBe(false);
    expect(out.draft.roles).toEqual([{ role: 'leitung', department: FB }, { role: 'pruefer' }]);
    expect(out.draft.groupIds).toEqual(['g1', 'g2']);
  });

  it('neither gives back a role taken meanwhile nor takes one given meanwhile', () => {
    const now = current({ roles: [{ role: 'kassenwart' }, { role: 'leser' }], groupIds: [] });
    const out = rebaseDraft(draft(), now);
    expect(out.changed).toBe(true);
    // leitung@FB was taken meanwhile, leser given: the draft only adds pruefer and takes kassenwart.
    expect(out.draft.roles).toEqual([{ role: 'leser' }, { role: 'pruefer' }]);
    // g1 was left meanwhile, g2 the draft adds.
    expect(out.draft.groupIds).toEqual(['g2']);
    expect(out.draft.base).toEqual({ groupIds: [], roles: ['kassenwart', 'leser'] });
    expect(keys(now, want({ groupIds: out.draft.groupIds, roles: out.draft.roles }))).toEqual(['groupAdd:g2', 'unassign:kassenwart', 'assign:pruefer']);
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
    const tasks = planChange(c, want({ groupIds: [], roles: [{ role: 'leitung', department: FB }] }), new Set(), true);
    const after = `leitung@${FB}`;
    expect(ownLoss(c, tasks, 'me', new Set([after]), groupRoles)).toEqual([{ role: 'zeugwart' }, { role: 'kassenwart' }]);
    expect(ownLoss(c, tasks, 'me', new Set([after, 'zeugwart']), groupRoles)).toEqual([{ role: 'kassenwart' }]);
    expect(ownLoss(c, tasks, 'someone-else', new Set(), groupRoles)).toEqual([]);
  });

  it('counts a role for one department apart from the same role club-wide', () => {
    const c = current({ accountId: 'me', groupIds: [] });
    // Club-wide Kassenwart goes, Kassenwart for Fußball comes: rights are lost all the same.
    const w = want({ groupIds: [], roles: [{ role: 'kassenwart', department: FB }, { role: 'leitung', department: FB }] });
    const tasks = planChange(c, w, new Set(), true);
    expect(ownLoss(c, tasks, 'me', new Set([`kassenwart@${FB}`, `leitung@${FB}`]), groupRoles)).toEqual([{ role: 'kassenwart' }]);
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
