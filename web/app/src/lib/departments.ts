// Departments, fee types and the department memberships of members
// (/api/v1/departments, docs/abteilungen.md). Names of departments can hint
// at special categories of personal data once tied to a member: they stay
// in memory and never go into URLs, storage or logs; URLs carry ids only.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/departments';

export const DEPARTMENTS_PATH = `${ADMIN_PATH}/abteilungen`;
export const DEPARTMENTS_WIZARD_PATH = `${DEPARTMENTS_PATH}/einrichten`;
export const RIGHT_DEPARTMENTS_WRITE = 'core.departments.write';
/** Levels of the tree (departments.MaxDepth). */
export const MAX_DEPTH = 5;
/** Search parameters of the member list: the department and whether its sub-departments count. */
export const DEPARTMENT_PARAM = 'abteilung';
export const SUBTREE_PARAM = 'unter';

export interface FeeType {
  id: string;
  key: string;
  name: string;
}

export interface Department {
  id: string;
  key: string;
  parentId: string | null;
  name: string;
  feeTypes: FeeType[];
  /** Members in it today (directly); only with core.members.read. */
  currentMembers?: number;
}

export type MembershipStatus = 'current' | 'future' | 'past';

export interface Membership {
  id: string;
  departmentId: string;
  feeTypeId: string | null;
  /** YYYY-MM-DD */
  startedOn: string;
  /** YYYY-MM-DD, null while open */
  endedOn: string | null;
  status: MembershipStatus;
}

export const WIZARD_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type WizardState = (typeof WIZARD_STATES)[number];

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isString = (v: unknown): v is string => typeof v === 'string';
const isDate = (v: unknown): v is string => isString(v) && /^\d{4}-\d{2}-\d{2}$/.test(v);
const invalid = () => new ApiError(200, 'invalid_response');

function toFeeType(v: unknown): FeeType {
  if (!isRecord(v) || !isString(v.id) || !isString(v.key) || !isString(v.name)) throw invalid();
  return { id: v.id, key: v.key, name: v.name };
}

function toDepartment(v: unknown): Department {
  if (!isRecord(v) || !isString(v.id) || !isString(v.key) || !isString(v.name) || !Array.isArray(v.fee_types)) throw invalid();
  if (!(v.parent_id === null || isString(v.parent_id))) throw invalid();
  const d: Department = { id: v.id, key: v.key, parentId: v.parent_id, name: v.name, feeTypes: v.fee_types.map(toFeeType) };
  if (typeof v.current_members === 'number') d.currentMembers = v.current_members;
  return d;
}

function toMembership(v: unknown): Membership {
  if (
    !isRecord(v) ||
    !isString(v.id) ||
    !isString(v.department_id) ||
    !(v.fee_type_id === null || isString(v.fee_type_id)) ||
    !isDate(v.started_on) ||
    !(v.ended_on === null || isDate(v.ended_on)) ||
    (v.status !== 'current' && v.status !== 'future' && v.status !== 'past')
  ) {
    throw invalid();
  }
  return {
    id: v.id,
    departmentId: v.department_id,
    feeTypeId: v.fee_type_id,
    startedOn: v.started_on,
    endedOn: v.ended_on,
    status: v.status,
  };
}

const enc = encodeURIComponent;

/** All departments, flat, sorted by name. */
export async function listDepartments(signal?: AbortSignal): Promise<Department[]> {
  const body = await apiCall('GET', BASE, undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.departments)) throw invalid();
  return body.departments.map(toDepartment);
}

export async function createDepartment(input: { name: string; parentId: string | null }): Promise<Department> {
  return toDepartment(await apiCall('POST', BASE, { name: input.name, parent_id: input.parentId }));
}

/** PATCH with exactly the given fields; parentId null moves to the top. */
export async function updateDepartment(id: string, changes: { name?: string; parentId?: string | null }): Promise<Department> {
  const body: Record<string, unknown> = {};
  if (changes.name !== undefined) body.name = changes.name;
  if (changes.parentId !== undefined) body.parent_id = changes.parentId;
  return toDepartment(await apiCall('PATCH', `${BASE}/${enc(id)}`, body));
}

export async function deleteDepartment(id: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/${enc(id)}`);
}

export async function createFeeType(departmentId: string, name: string): Promise<FeeType> {
  return toFeeType(await apiCall('POST', `${BASE}/${enc(departmentId)}/fee-types`, { name }));
}

export async function updateFeeType(id: string, name: string): Promise<FeeType> {
  return toFeeType(await apiCall('PATCH', `/api/v1/fee-types/${enc(id)}`, { name }));
}

export async function deleteFeeType(id: string): Promise<void> {
  await apiCall('DELETE', `/api/v1/fee-types/${enc(id)}`);
}

export async function getDepartmentsWizard(signal?: AbortSignal): Promise<WizardState> {
  const body = await apiCall('GET', `${BASE}/wizard`, undefined, signal);
  if (!isRecord(body) || !WIZARD_STATES.includes(body.state as WizardState)) throw invalid();
  return body.state as WizardState;
}

export async function saveDepartmentsWizard(state: WizardState): Promise<WizardState> {
  const body = await apiCall('PUT', `${BASE}/wizard`, { state });
  if (!isRecord(body) || !WIZARD_STATES.includes(body.state as WizardState)) throw invalid();
  return body.state as WizardState;
}

const membershipsPath = (memberId: string) => `/api/v1/members/${enc(memberId)}/departments`;

export async function listMemberships(memberId: string, signal?: AbortSignal): Promise<Membership[]> {
  const body = await apiCall('GET', membershipsPath(memberId), undefined, signal);
  if (!isRecord(body) || !Array.isArray(body.memberships)) throw invalid();
  return body.memberships.map(toMembership);
}

export async function addMembership(
  memberId: string,
  input: { departmentId: string; feeTypeId: string | null; startedOn: string },
): Promise<Membership> {
  return toMembership(
    await apiCall('POST', membershipsPath(memberId), {
      department_id: input.departmentId,
      fee_type_id: input.feeTypeId,
      started_on: input.startedOn,
    }),
  );
}

/** A correction or the end; null removes fee type or end. */
export async function updateMembership(
  memberId: string,
  id: string,
  changes: { feeTypeId?: string | null; startedOn?: string; endedOn?: string | null },
): Promise<Membership> {
  const body: Record<string, unknown> = {};
  if (changes.feeTypeId !== undefined) body.fee_type_id = changes.feeTypeId;
  if (changes.startedOn !== undefined) body.started_on = changes.startedOn;
  if (changes.endedOn !== undefined) body.ended_on = changes.endedOn;
  return toMembership(await apiCall('PATCH', `${membershipsPath(memberId)}/${enc(id)}`, body));
}

/** Deletes an entry made by mistake; an ended membership is ended, not deleted. */
export async function removeMembership(memberId: string, id: string): Promise<void> {
  await apiCall('DELETE', `${membershipsPath(memberId)}/${enc(id)}`);
}

/** Ends the membership the day before on and starts one with the new fee type on that day. */
export async function changeFee(memberId: string, id: string, feeTypeId: string, on: string): Promise<Membership> {
  return toMembership(await apiCall('POST', `${membershipsPath(memberId)}/${enc(id)}/fee-change`, { fee_type_id: feeTypeId, on }));
}

const PAGE = 500;
const MAX_PAGES = 20;

/**
 * The ids of the members with a membership effective today in the
 * department (and, with subtree, below it); status 'active' leaves former
 * members out, as a scope must (they need core.members.read club-wide).
 */
export async function memberIdsIn(
  departmentId: string,
  subtree: boolean,
  signal?: AbortSignal,
  status: 'all' | 'active' = 'all',
): Promise<Set<string>> {
  const ids = new Set<string>();
  for (let page = 0; page < MAX_PAGES; page++) {
    const query = new URLSearchParams({ status, department: departmentId, limit: String(PAGE), offset: String(page * PAGE) });
    if (subtree) query.set('subtree', '1');
    const body = await apiCall('GET', `/api/v1/members?${query.toString()}`, undefined, signal);
    if (!isRecord(body) || !Array.isArray(body.members)) throw invalid();
    for (const m of body.members) if (isRecord(m) && isString(m.id)) ids.add(m.id);
    if (body.members.length < PAGE) break;
  }
  return ids;
}

/** A department in the tree: its level (1 at the top), the names down to it and its children. */
export interface TreeNode {
  department: Department;
  depth: number;
  path: string[];
  children: TreeNode[];
}

/** The tree, siblings in the order of the UI language. */
export function buildTree(list: readonly Department[], language: string): TreeNode[] {
  const collator = new Intl.Collator(language, { sensitivity: 'base', numeric: true });
  const byParent = new Map<string | null, Department[]>();
  const ids = new Set(list.map((d) => d.id));
  for (const d of list) {
    // A parent the list lacks puts the department at the top rather than losing it.
    const parent = d.parentId !== null && ids.has(d.parentId) ? d.parentId : null;
    byParent.set(parent, [...(byParent.get(parent) ?? []), d]);
  }
  const build = (parent: string | null, depth: number, path: string[]): TreeNode[] =>
    (byParent.get(parent) ?? [])
      .sort((a, b) => collator.compare(a.name, b.name) || (a.id < b.id ? -1 : 1))
      .map((d) => {
        const p = [...path, d.name];
        // The depth bound keeps a broken answer with a cycle finite.
        return { department: d, depth, path: p, children: depth < MAX_DEPTH * 2 ? build(d.id, depth + 1, p) : [] };
      });
  return build(null, 1, []);
}

/** The nodes of the tree in reading order. */
export function flatten(tree: readonly TreeNode[]): TreeNode[] {
  return tree.flatMap((n) => [n, ...flatten(n.children)]);
}

/** Levels below and including node: 1 for a leaf. */
export function height(node: TreeNode): number {
  return 1 + Math.max(0, ...node.children.map(height));
}

/** Why a department cannot be deleted, or null. Past memberships the list does not show; the core refuses them. */
export function deleteBlocker(node: TreeNode): 'sub_departments' | 'fee_types' | 'memberships' | null {
  if (node.children.length > 0) return 'sub_departments';
  if (node.department.feeTypes.length > 0) return 'fee_types';
  if ((node.department.currentMembers ?? 0) > 0) return 'memberships';
  return null;
}

export type MoveBlock = 'current' | 'self' | 'too_deep';

/**
 * The targets of moving node: the top (null) and every department, each
 * with why it is not possible: where it is now, inside its own branch, or
 * too deep for the branch.
 */
export function moveTargets(node: TreeNode, all: readonly TreeNode[]): { target: TreeNode | null; blocked: MoveBlock | null }[] {
  const own = new Set(flatten([node]).map((n) => n.department.id));
  const h = height(node);
  const top = { target: null, blocked: node.department.parentId === null ? ('current' as const) : null };
  return [
    top,
    ...all.map((t) => ({
      target: t,
      blocked: own.has(t.department.id)
        ? ('self' as const)
        : t.department.id === node.department.parentId
          ? ('current' as const)
          : t.depth + h > MAX_DEPTH
            ? ('too_deep' as const)
            : null,
    })),
  ];
}

/** "A / B" as the core and the export write a path. */
export function pathText(path: readonly string[]): string {
  return path.join(' / ');
}
