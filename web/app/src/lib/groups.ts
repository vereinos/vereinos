// Groups of members (/api/v1/groups, docs/gruppen.md): by hand, or by a
// rule over departments and fee types. Names of groups can hint at special
// categories of personal data once tied to a member: they stay in memory
// and never go into URLs, storage or logs; URLs carry ids only.
import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';
import { useApiError } from './use-api-error';

const BASE = '/api/v1/groups';

export const GROUPS_PATH = `${ADMIN_PATH}/gruppen`;
export const GROUPS_WIZARD_PATH = `${GROUPS_PATH}/assistent`;
/** The print view of a group (route pattern and link). */
export const GROUP_PRINT_SEGMENT = 'druck';
export const groupPrintPath = (id: string) => `${GROUPS_PATH}/${encodeURIComponent(id)}/${GROUP_PRINT_SEGMENT}`;
export const RIGHT_GROUPS_READ = 'core.groups.read';
export const RIGHT_GROUPS_WRITE = 'core.groups.write';
/** Search parameter of the member list: the group. */
/** The group filter of the list of people in its URL. */
export const GROUP_PARAM = 'gruppe';
/** Lines of a rule (groups.MaxRuleLines). */
export const MAX_RULE_LINES = 20;
/** Length of names and keys (departments.MaxNameLen, MaxKeyLen). */
export const MAX_NAME = 64;
export const MAX_KEY = 64;

export type GroupKind = 'manual' | 'rule';

export interface RuleLine {
  departmentId: string;
  subtree: boolean;
  feeTypeId: string | null;
}

export interface Group {
  id: string;
  key: string;
  name: string;
  kind: GroupKind;
  /** The rule of a rule group; empty for a manual group. */
  rule: RuleLine[];
  /** Members today. */
  count: number;
}

/** One group as GET /api/v1/groups/{id} answers it: with the roles bound to it. */
export interface GroupDetail extends Group {
  /** Ids of the roles bound to the group; never who holds them. */
  roleIds: string[];
}

export interface GroupMember {
  id: string;
  givenName: string;
  familyName: string;
  /** How the member is in the group: the kind of the group. */
  source: GroupKind;
}

/** A group a member is in, as GET /api/v1/members/{id}/groups lists it. */
export interface MemberGroup {
  id: string;
  key: string;
  name: string;
  kind: GroupKind;
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isString = (v: unknown): v is string => typeof v === 'string';
const isKind = (v: unknown): v is GroupKind => v === 'manual' || v === 'rule';
const invalid = () => new ApiError(200, 'invalid_response');
const enc = encodeURIComponent;

function toLine(v: unknown): RuleLine {
  if (!isRecord(v) || !isString(v.department_id) || typeof v.subtree !== 'boolean' || !(v.fee_type_id === null || v.fee_type_id === undefined || isString(v.fee_type_id))) {
    throw invalid();
  }
  return { departmentId: v.department_id, subtree: v.subtree, feeTypeId: v.fee_type_id ?? null };
}

function toGroup(v: unknown): Group {
  if (!isRecord(v) || !isString(v.id) || !isString(v.key) || !isString(v.name) || !isKind(v.kind) || typeof v.count !== 'number') throw invalid();
  if (!(v.rule === undefined || v.rule === null || Array.isArray(v.rule))) throw invalid();
  return { id: v.id, key: v.key, name: v.name, kind: v.kind, rule: Array.isArray(v.rule) ? v.rule.map(toLine) : [], count: v.count };
}

function toGroupMember(v: unknown): GroupMember {
  if (!isRecord(v) || !isString(v.id) || !isString(v.given_name) || !isString(v.family_name) || !isKind(v.source)) throw invalid();
  return { id: v.id, givenName: v.given_name, familyName: v.family_name, source: v.source };
}

function toMemberGroup(v: unknown): MemberGroup {
  if (!isRecord(v) || !isString(v.id) || !isString(v.key) || !isString(v.name) || !isKind(v.kind)) throw invalid();
  return { id: v.id, key: v.key, name: v.name, kind: v.kind };
}

function ruleOut(rule: readonly RuleLine[]) {
  return rule.map((l) => ({ department_id: l.departmentId, subtree: l.subtree, fee_type_id: l.feeTypeId }));
}

/** All groups with their number of members today, sorted by name. */
export async function listGroups(signal?: AbortSignal): Promise<Group[]> {
  const body = await apiCall('GET', BASE, undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.groups)) throw invalid();
  return body.groups.map(toGroup);
}

/** One group with its count today and the ids of its roles. */
export async function getGroup(id: string, signal?: AbortSignal): Promise<GroupDetail> {
  const body = await apiCall('GET', `${BASE}/${enc(id)}`, undefined, signal);
  const group = toGroup(body);
  const roleIds = isRecord(body) ? body.role_ids : undefined;
  // A core before roles over groups sends none.
  if (roleIds !== undefined && !(Array.isArray(roleIds) && roleIds.every(isString))) throw invalid();
  return { ...group, roleIds: roleIds ?? [] };
}

/** A new group; key '' lets the core suggest one. */
export async function createGroup(input: { name: string; key: string; kind: GroupKind; rule?: readonly RuleLine[] }): Promise<Group> {
  const body: Record<string, unknown> = { name: input.name, kind: input.kind };
  if (input.key) body.key = input.key;
  if (input.kind === 'rule') body.rule = ruleOut(input.rule ?? []);
  return toGroup(await apiCall('POST', BASE, body));
}

/** PATCH with exactly the given fields. */
export async function updateGroup(id: string, changes: { name?: string; key?: string; rule?: readonly RuleLine[] }): Promise<Group> {
  const body: Record<string, unknown> = {};
  if (changes.name !== undefined) body.name = changes.name;
  if (changes.key !== undefined) body.key = changes.key;
  if (changes.rule !== undefined) body.rule = ruleOut(changes.rule);
  return toGroup(await apiCall('PATCH', `${BASE}/${enc(id)}`, body));
}

export async function deleteGroup(id: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/${enc(id)}`);
}

/** The members of a group today with their names. */
export async function listGroupMembers(id: string, signal?: AbortSignal): Promise<GroupMember[]> {
  return (await getGroupMembers(id, signal)).members;
}

/** The members of a group with the day (YYYY-MM-DD) the core counted them for, today. */
export async function getGroupMembers(id: string, signal?: AbortSignal): Promise<{ on: string; members: GroupMember[] }> {
  const body = await apiCall('GET', `${BASE}/${enc(id)}/members`, undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.members) || !isString(body.on)) throw invalid();
  return { on: body.on, members: body.members.map(toGroupMember) };
}

export async function addGroupMember(id: string, memberId: string): Promise<void> {
  await apiCall('POST', `${BASE}/${enc(id)}/members`, { member_id: memberId });
}

export async function removeGroupMember(id: string, memberId: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/${enc(id)}/members/${enc(memberId)}`);
}

/** The groups a member is in today. */
export async function listMemberGroups(memberId: string, signal?: AbortSignal): Promise<MemberGroup[]> {
  const body = await apiCall('GET', `/api/v1/members/${enc(memberId)}/groups`, undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.groups)) throw invalid();
  return body.groups.map(toMemberGroup);
}

/** How many members a rule gives today, without saving it (needs core.groups.write). */
export async function previewRule(rule: readonly RuleLine[], signal?: AbortSignal): Promise<number> {
  const body = await apiCall('POST', `${BASE}/preview`, { rule: ruleOut(rule) }, signal);
  if (!isRecord(body) || typeof body.count !== 'number') throw invalid();
  return body.count;
}

const PAGE = 500;
const MAX_PAGES = 20;

/** The ids of the members of the group today, whatever their status. */
export async function memberIdsInGroup(groupId: string, signal?: AbortSignal): Promise<Set<string>> {
  const ids = new Set<string>();
  for (let page = 0; page < MAX_PAGES; page++) {
    const query = new URLSearchParams({ status: 'all', group: groupId, limit: String(PAGE), offset: String(page * PAGE) });
    const body = await apiCall('GET', `/api/v1/members?${query.toString()}`, undefined, signal);
    if (!isRecord(body) || !Array.isArray(body.members)) throw invalid();
    for (const m of body.members) if (isRecord(m) && isString(m.id)) ids.add(m.id);
    if (body.members.length < PAGE) break;
  }
  return ids;
}

// The letters of the European languages the UI offers that do not reduce
// to a-z by themselves, as departments.transliteration in the core.
const TRANSLITERATION: Record<string, string> = {
  ä: 'ae', ö: 'oe', ü: 'ue', ß: 'ss', æ: 'ae', ø: 'oe', å: 'aa', œ: 'oe', þ: 'th', ð: 'd', ł: 'l', đ: 'd', ı: 'i',
  à: 'a', á: 'a', â: 'a', ã: 'a', ā: 'a', ă: 'a', ą: 'a',
  ç: 'c', ć: 'c', č: 'c', ď: 'd',
  è: 'e', é: 'e', ê: 'e', ë: 'e', ē: 'e', ė: 'e', ę: 'e', ě: 'e',
  ì: 'i', í: 'i', î: 'i', ï: 'i', ī: 'i', į: 'i',
  ñ: 'n', ń: 'n', ň: 'n', ņ: 'n',
  ò: 'o', ó: 'o', ô: 'o', õ: 'o', ō: 'o', ő: 'o',
  ř: 'r', ŕ: 'r', ś: 's', š: 's', ș: 's', ş: 's', ť: 't', ț: 't', ţ: 't',
  ù: 'u', ú: 'u', û: 'u', ū: 'u', ů: 'u', ű: 'u', ų: 'u',
  ý: 'y', ÿ: 'y', ź: 'z', ż: 'z', ž: 'z', ģ: 'g', ķ: 'k', ļ: 'l',
};

/**
 * The key the core would derive from a name (departments.SuggestKeyOr with
 * "group"): lower case, common letters transliterated, everything else a
 * hyphen, at most MAX_KEY characters.
 */
export function suggestKey(name: string): string {
  let out = '';
  let dash = false;
  for (const ch of name.toLowerCase()) {
    if (/^[a-z0-9]$/.test(ch)) {
      out += ch;
      dash = false;
    } else if (TRANSLITERATION[ch]) {
      out += TRANSLITERATION[ch];
      dash = false;
    } else if (!dash && out.length > 0) {
      out += '-';
      dash = true;
    }
  }
  out = out.replace(/-+$/, '');
  if (out.length > MAX_KEY) out = out.slice(0, MAX_KEY).replace(/-+$/, '');
  return out || 'group';
}

/** base, or base with -2, -3, … appended until no group has it (departments.UniqueKey). */
export function uniqueKey(base: string, taken: ReadonlySet<string>): string {
  if (!taken.has(base)) return base;
  for (let i = 2; ; i++) {
    const suffix = `-${i}`;
    const k = base.length + suffix.length > MAX_KEY ? base.slice(0, MAX_KEY - suffix.length).replace(/-+$/, '') : base;
    if (!taken.has(k + suffix)) return k + suffix;
  }
}

/** Whether a key is one the core takes: a-z, 0-9 and hyphens. */
export function validKey(key: string): boolean {
  return /^[a-z0-9-]+$/.test(key) && key.length <= MAX_KEY;
}

/**
 * The hint for the assistant on the empty groups page, per browser: "later"
 * shows it again on the next visit, "dismissed" ("Not now") no more. It
 * holds no personal data; without storage the hint simply shows.
 */
let startName = '';

/**
 * Hands the name typed in "New group" to the assistant. It stays in
 * memory: router state ends up in the browser's session history, and a
 * group name can hint at health (Art. 9 GDPR).
 */
export function handOverGroupName(name: string): void {
  startName = name;
}

/** The name handed over last with handOverGroupName, once: a reload starts without it. */
export function handedOverGroupName(): string {
  const name = startName;
  startName = '';
  return name;
}

export const WIZARD_STORAGE_KEY = 'vos.groupsWizard';
export type GroupsWizardState = 'open' | 'later' | 'dismissed';

export function readGroupsWizard(): GroupsWizardState {
  try {
    const v = window.localStorage.getItem(WIZARD_STORAGE_KEY);
    return v === 'later' || v === 'dismissed' ? v : 'open';
  } catch {
    return 'open';
  }
}

export function saveGroupsWizard(state: GroupsWizardState): void {
  try {
    if (state === 'open') window.localStorage.removeItem(WIZARD_STORAGE_KEY);
    else window.localStorage.setItem(WIZARD_STORAGE_KEY, state);
  } catch {
    // Without storage the hint shows again next time; nothing is lost.
  }
}

/** Which kind of field of the core a field name is, for the text of its code. */
function fieldKind(field: string): { kind: string; line?: number } {
  const m = /^rule\.(\d+)(?:\.(department_id|fee_type_id|subtree))?$/.exec(field);
  if (m) {
    const line = Number(m[1]) + 1;
    const kind = m[2] === 'department_id' ? 'department' : m[2] === 'fee_type_id' ? 'feeType' : m[2] === 'subtree' ? 'subtree' : 'line';
    return { kind, line };
  }
  switch (field) {
    case 'name':
    case 'key':
    case 'kind':
    case 'rule':
    case 'groups':
      return { kind: field };
    case 'member_id':
      return { kind: 'member' };
    case 'on':
      return { kind: 'day' };
  }
  return { kind: 'other' };
}

/**
 * Turns a failed request on groups into one sentence: 409 exists (name or
 * key taken), 409 rule_group, 404, 400 invalid with the code of the first
 * field (rule lines named by their number), and a general text for
 * anything else. It never repeats the input or a raw code.
 */
export function useGroupErrorText(): (err: unknown) => string {
  const { t } = useTranslation();
  const handleError = useApiError();
  return useCallback(
    (err: unknown) => {
      const problem = handleError(err);
      if (problem === 'unauthenticated') return '';
      if (err instanceof ApiError) {
        if (err.status === 409 && err.code === 'exists') {
          if (err.fields.name) return t('groups.errors.exists_name');
          if (err.fields.key) return t('groups.errors.exists_key');
          return t('groups.errors.exists');
        }
        if (err.status === 409 && err.code === 'rule_group') return t('groups.errors.rule_group');
        const first = Object.entries(err.fields)[0];
        if (err.status === 400 && err.code === 'invalid' && first) {
          const [field, code] = first;
          const { kind, line } = fieldKind(field);
          const fallback = t([`groups.errors.code.${code}`, 'groups.errors.invalid'], { line });
          return t(`groups.errors.field.${kind}.${code}`, { line, defaultValue: fallback });
        }
      }
      if (problem === 'forbidden') return t('groups.errors.forbidden');
      if (problem === 'notFound') return t('groups.errors.notFound');
      return t('groups.errors.generic');
    },
    [handleError, t],
  );
}

/** The field of name and key a failed request names, so its text can go there. */
export function groupErrorField(err: unknown): 'name' | 'key' | undefined {
  if (!(err instanceof ApiError)) return undefined;
  const first = Object.keys(err.fields)[0];
  return first === 'name' || first === 'key' ? first : undefined;
}
