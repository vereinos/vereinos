import { describe, expect, it } from 'vitest';
import { MAX_INVITE_ROLES } from './accounts';
import type { MemberGroup } from './groups';
import { copyPlan } from './person-copy';
import { roleCards } from './person-wizard';
import type { RoleTemplate } from './role-templates';
import type { Grants, HeldRole, Role, ScopedAssignment } from './roles';

const role = (id: string, name: string, rights: string[] = [], builtin = false): Role => ({ id, name, builtin, rights });
const held = (r: Role, direct = true, groupIds: string[] = []): HeldRole => ({ ...r, direct, groupIds });
const scoped = (r: string, department: string): ScopedAssignment => ({ role: r, principal: 'acc-source', department });
const group = (id: string, kind: 'manual' | 'rule'): MemberGroup => ({ id, key: id, name: `Gruppe ${id}`, kind });

const tpl = (id: string, over: Partial<RoleTemplate> = {}): RoleTemplate => ({
  id,
  scoped: false,
  rights: ['core.members.read'],
  state: 'present',
  missing: [],
  roleName: id,
  roleRights: ['core.members.read'],
  holders: 1,
  allowed: true,
  reason: '',
  ...over,
});

const ADMIN = role('admin', 'Administration', [], true);
const KASSE = role('kassenwart', 'Kassenwart', ['core.members.read', 'finanzen.buchen']);
const LEITUNG = role('abteilungsleitung', 'Abteilungsleitung', ['core.members.read', 'core.members.write']);
const ZEUG = role('zeugwart', 'Zeugwart', ['core.members.read']);
const ROLES = [ADMIN, KASSE, LEITUNG, ZEUG];
const TEMPLATES = [tpl('kassenwart', { rights: KASSE.rights }), tpl('abteilungsleitung', { scoped: true, rights: LEITUNG.rights })];
const ADMIN_GRANTS: Grants = { admin: true, rights: new Set() };
const FB = 'dept-fb';
const TENNIS = 'dept-tennis';

const cardsFor = (grants: Grants, roles = ROLES) => roleCards(TEMPLATES, roles, grants, true, 'de');

describe('copyPlan', () => {
  it('takes direct and department roles and groups kept by hand', () => {
    const plan = copyPlan(
      [held(KASSE), held(ZEUG)],
      [scoped('abteilungsleitung', FB)],
      [group('g1', 'manual')],
      cardsFor(ADMIN_GRANTS),
      new Set(['g1']),
    );
    expect(plan.roles).toEqual([{ role: 'kassenwart' }, { role: 'abteilungsleitung', department: FB }, { role: 'zeugwart' }]);
    expect(plan.groups).toEqual(['g1']);
    expect(plan.skippedRoles).toEqual([]);
    expect(plan.skippedGroups).toEqual([]);
  });

  it('leaves out, each with its reason: administration, roles through groups, rule groups and what step 2 does not offer', () => {
    const plan = copyPlan(
      [held(ADMIN), held(ZEUG, false, ['g1']), held(KASSE, false, ['g2'])],
      [],
      [group('g1', 'manual'), group('g2', 'rule'), group('g3', 'manual')],
      cardsFor(ADMIN_GRANTS),
      new Set(['g1']),
    );
    expect(plan.roles).toEqual([]);
    expect(plan.skippedRoles).toEqual([
      { role: 'kassenwart', reason: 'ruleGroup' },
      { role: 'zeugwart', reason: 'viaGroup' },
      { role: 'admin', reason: 'admin' },
    ]);
    expect(plan.groups).toEqual(['g1']);
    expect(plan.skippedGroups).toEqual([
      { id: 'g2', name: 'Gruppe g2', reason: 'rule' },
      { id: 'g3', name: 'Gruppe g3', reason: 'notOffered' },
    ]);
  });

  it('takes no group at all when step 2 offers none', () => {
    const plan = copyPlan([], [], [group('g1', 'manual')], cardsFor(ADMIN_GRANTS), null);
    expect(plan.groups).toEqual([]);
    expect(plan.skippedGroups.map((g) => g.reason)).toEqual(['notOffered']);
  });

  it('never takes a role the account may not give (restricted grants)', () => {
    // May give roles and read members, but has no right of the money module.
    const writer: Grants = { admin: false, rights: new Set(['core.roles.read', 'core.roles.write', 'core.members.read', 'core.members.write']) };
    const plan = copyPlan([held(KASSE), held(ZEUG), held(ADMIN)], [scoped('abteilungsleitung', FB)], null, cardsFor(writer));
    expect(plan.roles).toEqual([{ role: 'abteilungsleitung', department: FB }, { role: 'zeugwart' }]);
    expect(plan.skippedRoles).toEqual([
      { role: 'kassenwart', reason: 'notGrantable', cardReason: 'missingRights' },
      { role: 'admin', reason: 'admin' },
    ]);
  });

  it('never takes a role whose template the core refuses', () => {
    const cards = roleCards([tpl('vorstand', { state: 'create', allowed: false, reason: 'escalation' })], [], ADMIN_GRANTS, true, 'de');
    const plan = copyPlan([held(role('vorstand', 'Vorsitz', ['core.roles.write']))], [], null, cards);
    expect(plan.roles).toEqual([]);
    expect(plan.skippedRoles).toEqual([{ role: 'vorstand', reason: 'notGrantable', cardReason: 'escalation' }]);
  });

  it('takes each role once and only in the form step 3 can hold', () => {
    const plan = copyPlan(
      [held(LEITUNG), held(role('weg', 'Gelöscht'))],
      [scoped('abteilungsleitung', FB), scoped('abteilungsleitung', TENNIS), scoped('zeugwart', FB)],
      null,
      cardsFor(ADMIN_GRANTS),
    );
    expect(plan.roles).toEqual([{ role: 'abteilungsleitung', department: FB }]);
    expect(plan.skippedRoles).toEqual([
      { role: 'abteilungsleitung', reason: 'scopeMismatch' },
      { role: 'abteilungsleitung', department: TENNIS, reason: 'duplicate' },
      { role: 'zeugwart', department: FB, reason: 'scopeMismatch' },
      { role: 'weg', reason: 'notOffered' },
    ]);
  });

  it(`takes at most ${MAX_INVITE_ROLES} roles`, () => {
    const many = Array.from({ length: MAX_INVITE_ROLES + 2 }, (_, i) => role(`r${String(i).padStart(2, '0')}`, `Funktion ${String(i).padStart(2, '0')}`));
    const plan = copyPlan(many.map((r) => held(r)), [], null, roleCards([], many, ADMIN_GRANTS, true, 'de'));
    expect(plan.roles).toHaveLength(MAX_INVITE_ROLES);
    expect(plan.skippedRoles).toEqual([
      { role: 'r10', reason: 'limit' },
      { role: 'r11', reason: 'limit' },
    ]);
  });
});
