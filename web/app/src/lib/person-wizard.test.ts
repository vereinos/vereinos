import { afterEach, describe, expect, it } from 'vitest';
import {
  clearDraft,
  DRAFT_KEY,
  handlesMoney,
  inviteRoles,
  moveStep,
  needsConfirmation,
  newDraft,
  planTasks,
  readDraft,
  roleCards,
  runTasks,
  skippedSteps,
  taskKey,
  writeDraft,
  type PersonDraft,
  type Task,
} from './person-wizard';
import type { RoleTemplate } from './role-templates';
import type { Grants, Role } from './roles';

const draft = (over: Partial<PersonDraft> = {}): PersonDraft => ({ ...newDraft('2026-12-09'), givenName: 'Anna', familyName: 'Muster', ...over });

const tpl = (id: string, over: Partial<RoleTemplate> = {}): RoleTemplate => ({
  id,
  scoped: false,
  rights: ['core.members.read'],
  state: 'create',
  missing: ['core.members.read'],
  roleName: '',
  roleRights: [],
  holders: 0,
  allowed: true,
  reason: '',
  ...over,
});
const role = (id: string, name: string, rights: string[] = [], builtin = false): Role => ({ id, name, builtin, rights });
const ADMIN_GRANTS: Grants = { admin: true, rights: new Set() };
const WRITER: Grants = { admin: false, rights: new Set(['core.roles.read', 'core.roles.write', 'core.members.read']) };

afterEach(() => window.sessionStorage.clear());

describe('the draft', () => {
  it('round-trips through sessionStorage with only its own fields', () => {
    const d = draft({ step: 2, groupIds: ['g1'], roles: [{ role: 'kassenwart' }, { role: 'leitung', department: 'd1' }], access: 'link', memberId: 'm1' });
    writeDraft({ ...d, birthDate: '1990-01-01', street: 'Weg 1', link: 'https://x/einladung#tok' } as PersonDraft);
    const raw = JSON.parse(window.sessionStorage.getItem(DRAFT_KEY)!) as Record<string, unknown>;
    expect(Object.keys(raw).sort()).toEqual(
      ['access', 'departmentId', 'familyName', 'feeTypeId', 'givenName', 'groupIds', 'joinedOn', 'memberId', 'number', 'roles', 'step'].sort(),
    );
    expect(window.localStorage.length).toBe(0);
    expect(readDraft()).toEqual(d);
  });

  it.each([
    ['no draft', null],
    ['no JSON', '{'],
    ['a step out of range', JSON.stringify({ ...draft(), step: 9 })],
    ['an unknown access', JSON.stringify({ ...draft(), access: 'phone' })],
    ['a role without id', JSON.stringify({ ...draft(), roles: [{ department: 'd1' }] })],
  ])('reads as none with %s', (_, raw) => {
    if (raw !== null) window.sessionStorage.setItem(DRAFT_KEY, raw);
    expect(readDraft()).toBeNull();
  });

  it('is gone after clearDraft', () => {
    writeDraft(draft());
    clearDraft();
    expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
  });

  it('takes department and group of the entry', () => {
    expect(newDraft('2026-12-09', { departmentId: 'd1', groupId: 'g1' })).toMatchObject({ departmentId: 'd1', groupIds: ['g1'], roles: [], access: null, step: 0 });
  });
});

describe('the steps', () => {
  it('leaves out roles without core.roles.write and roles and access without core.accounts.invite', () => {
    expect(skippedSteps({ rolesWrite: true, invite: true })).toEqual({});
    expect(skippedSteps({ rolesWrite: false, invite: true })).toEqual({ roles: 'noRolesWrite' });
    expect(skippedSteps({ rolesWrite: true, invite: false })).toEqual({ roles: 'noInvite', access: 'noInvite' });
  });

  it('jumps over skipped steps both ways', () => {
    const skipped = { roles: 'noInvite', access: 'noInvite' } as const;
    expect(moveStep(1, 1, skipped)).toBe(4);
    expect(moveStep(4, -1, skipped)).toBe(1);
    expect(moveStep(0, 1, {})).toBe(1);
    expect(moveStep(0, -1, {})).toBe(0);
  });
});

describe('roleCards', () => {
  it('shows templates first, an existing role for a template, then the other roles with administration last', () => {
    const cards = roleCards(
      [tpl('vorstand'), tpl('kassenwart', { state: 'present' })],
      [role('admin', 'Administration', [], true), role('kassenwart', 'Kasse'), role('zeugwart', 'Zeugwart', ['core.members.read'])],
      ADMIN_GRANTS,
      true,
      'de',
    );
    expect(cards.map((c) => [c.id, c.roleName, c.reason])).toEqual([
      ['vorstand', '', null],
      ['kassenwart', 'Kasse', null],
      ['zeugwart', 'Zeugwart', null],
      ['admin', 'Administration', null],
    ]);
    expect(cards[3]!.admin).toBe(true);
  });

  it('says why a card cannot be chosen', () => {
    const cards = roleCards(
      [tpl('kassenwart', { allowed: false, reason: 'escalation' }), tpl('abteilungsleitung', { scoped: true }), tpl('kassenpruefer', { allowed: false, reason: 'empty', rights: [] })],
      [role('admin', 'Administration', [], true), role('geld', 'Geld', ['finanzen.buchen'])],
      WRITER,
      false,
      'de',
    );
    expect(Object.fromEntries(cards.map((c) => [c.id, c.reason]))).toEqual({
      kassenwart: 'escalation',
      abteilungsleitung: 'noDepartments',
      kassenpruefer: 'empty',
      geld: 'missingRights',
      admin: 'onlyAdmin',
    });
  });
});

describe('the plan', () => {
  const create = new Set(['kassenwart']);

  it('runs templates, member, groups, invitation in this order', () => {
    const d = draft({ groupIds: ['g1', 'g2'], roles: [{ role: 'kassenwart' }, { role: 'leitung', department: 'd1' }], access: 'link' });
    const tasks = planTasks(d, inviteRoles(d, true), create);
    expect(tasks.map(taskKey)).toEqual(['template:kassenwart', 'member', 'group:g1', 'group:g2', 'invite']);
    expect(needsConfirmation(tasks)).toBe(true);
  });

  it('never creates the member again once it exists', () => {
    expect(planTasks(draft({ memberId: 'm1' }), [], create).map(taskKey)).toEqual([]);
  });

  it('gives roles only with access and when roles may be given', () => {
    const d = draft({ roles: [{ role: 'kassenwart' }], access: 'none' });
    expect(inviteRoles(d, true)).toEqual([]);
    expect(planTasks(d, inviteRoles(d, true), create).map(taskKey)).toEqual(['member']);
    expect(needsConfirmation(planTasks(d, [], create))).toBe(false);
    expect(inviteRoles({ ...d, access: 'mail' }, false)).toEqual([]);
    expect(inviteRoles({ ...d, access: 'mail' }, true)).toEqual([{ role: 'kassenwart' }]);
  });

  it('stops at the first failure and resumes with what is open', async () => {
    const tasks: Task[] = [{ kind: 'member' }, { kind: 'group', id: 'g1' }, { kind: 'invite' }];
    const ran: string[] = [];
    let fail = true;
    const exec = async (t: Task) => {
      ran.push(taskKey(t));
      if (t.kind === 'group' && fail) throw new Error('nope');
    };
    const first = await runTasks(tasks, new Set(), exec, taskKey);
    expect([...first.done]).toEqual(['member']);
    expect(first.failed?.task).toEqual({ kind: 'group', id: 'g1' });
    fail = false;
    const second = await runTasks(tasks, first.done, exec, taskKey);
    expect(second.failed).toBeNull();
    expect(ran).toEqual(['member', 'group:g1', 'group:g1', 'invite']);
  });
});

describe('handlesMoney', () => {
  it.each([
    [['finanzen.buchen'], true],
    [['beitraege.lesen'], true],
    [['spenden.quittieren'], true],
    [['core.members.read', 'imkerei.staende.lesen'], false],
    [['finanzenx.y'], false],
  ])('%j → %s', (rights, want) => expect(handlesMoney(rights)).toBe(want));
});
