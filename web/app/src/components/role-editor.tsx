// What the role pages share: the mapping of errors of the role API, the
// check of the fields and how a right and a group are named. The editor
// itself is the page pages/role-edit.tsx.
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { ApiError } from '@/lib/auth';
import { IdDetails, IdList } from './id-details';
import {
  CORE_GROUP,
  localText,
  RESERVED_ROLE_ID,
  rightShortKey,
  ROLE_ID_PATTERN,
  ROLE_NAME_MAX,
  type RightGroup,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { ReachCancelled } from './reach-confirm-dialog';
import { ReauthCancelled } from './reauth-dialog';

/** Fields of a role a write can fail on. */
export type RoleField = 'id' | 'name';

/**
 * What a failed write of the role API means for the dialog: i18n keys for
 * fields and for the whole form, whether "try again" helps and what to
 * load again. Never the input or the raw code.
 */
export interface RoleProblem {
  fields: Partial<Record<RoleField, string>>;
  message?: string;
  retry?: boolean;
  /** The message is followed by scopeRuleText. */
  scopeRule?: boolean;
  /** roles: the role is gone (404); catalog: a right is gone (unknown_right). */
  stale?: 'roles' | 'catalog';
}

const FIELD_CODES: Record<RoleField, readonly string[]> = {
  id: ['required', 'invalid', 'reserved', 'exists'],
  name: ['required', 'too_long', 'invalid_chars'],
};

const fieldKey = (field: RoleField, code: string) =>
  `roles.field.${field}.${FIELD_CODES[field].includes(code) ? code : field === 'id' ? 'invalid' : 'invalid_chars'}`;

/** Maps an error of the role API to a RoleProblem (docs/rollen.md, "Fehler"). */
export function roleProblem(err: unknown): RoleProblem {
  if (err instanceof ApiError) {
    if (err.status === 409 && err.code === 'exists') return { fields: { id: fieldKey('id', 'exists') } };
    if (err.status === 409 && err.code === 'builtin') return { fields: {}, message: 'roles.editor.error.builtin' };
    if (err.status === 403 && err.code === 'forbidden') return { fields: {}, message: 'roles.editor.error.forbidden' };
    if (err.status === 404) return { fields: {}, message: 'roles.error.roleGone', stale: 'roles' };
    if (err.status === 400 && err.code === 'invalid') {
      const p: RoleProblem = { fields: {} };
      for (const field of ['id', 'name'] as const) {
        const code = err.fields[field];
        if (code) p.fields[field] = fieldKey(field, code);
      }
      if (err.fields.rights === 'unknown_right') {
        p.message = 'roles.editor.error.unknownRight';
        p.stale = 'catalog';
      } else if (err.fields.rights === 'missing_requirement') {
        p.message = 'roles.editor.error.missingRequirement';
      } else if (err.fields.rights === 'not_scopable') {
        p.message = 'roles.editor.error.notScopable';
        p.scopeRule = true;
      }
      if (Object.keys(p.fields).length > 0 || p.message) return p;
    }
  }
  return { fields: {}, message: 'roles.error.general', retry: true };
}

/** Checks the fields like the core does, so most mistakes need no request. */
export function checkRoleFields(fields: { id?: string; name?: string }): Partial<Record<RoleField, string>> {
  const out: Partial<Record<RoleField, string>> = {};
  if (fields.id !== undefined) {
    if (fields.id === '') out.id = fieldKey('id', 'required');
    else if (!ROLE_ID_PATTERN.test(fields.id)) out.id = fieldKey('id', 'invalid');
    else if (fields.id === RESERVED_ROLE_ID) out.id = fieldKey('id', 'reserved');
  }
  if (fields.name !== undefined) {
    const name = fields.name.trim();
    if (name === '') out.name = fieldKey('name', 'required');
    else if ([...name].length > ROLE_NAME_MAX) out.name = fieldKey('name', 'too_long');
  }
  return out;
}

/**
 * Runs a write of the role API and turns its failure into a RoleProblem;
 * null when it worked, was cancelled at a confirmation (of the person or
 * of the reach) or the session
 * is gone (the guard then sends to the sign-in page).
 */
export function useRoleWrite(withReauth: <T>(action: () => Promise<T>) => Promise<T>) {
  const handleError = useApiError();
  return async function run<T>(action: () => Promise<T>): Promise<{ ok: T } | { problem: RoleProblem | null }> {
    try {
      return { ok: await withReauth(action) };
    } catch (err) {
      if (err instanceof ReauthCancelled || err instanceof ReachCancelled || handleError(err) === 'unauthenticated') return { problem: null };
      return { problem: roleProblem(err) };
    }
  };
}

/** The name of a right: the short core title, the name from the manifest, or null for the bare id. */
export function rightName(right: string, groups: readonly RightGroup[], t: TFunction, lang: string): string | null {
  const key = rightShortKey(right);
  if (key) return t(key);
  for (const g of groups) {
    const r = g.rights.find((x) => x.id === right);
    if (r) return localText(r.name, lang) ?? null;
  }
  return null;
}

/** The group (core or module) a right belongs to, if the catalog knows it. */
export function rightGroup(right: string, groups: readonly RightGroup[]): RightGroup | undefined {
  return groups.find((g) => g.rights.some((r) => r.id === right));
}

/**
 * A right without a name as text that still tells it from the others:
 * numbered among the unnamed rights of its module (or of pool, for rights
 * of modules no longer installed). Its ID stands under its own "Details".
 */
export function otherRightText(right: string, groups: readonly RightGroup[], t: TFunction, lang: string, pool: readonly string[] = []): string {
  const group = rightGroup(right, groups);
  if (group) {
    const unnamed = group.rights.map((r) => r.id).filter((id) => rightName(id, groups, t, lang) === null);
    const module = localText(group.name, lang) ?? group.module;
    if (unnamed.length < 2) return t('roles.editor.otherRightOf', { module });
    return t('roles.editor.otherRightOfN', { module, n: unnamed.indexOf(right) + 1, count: unnamed.length });
  }
  if (pool.length < 2 || !pool.includes(right)) return t('modules.wizard.otherRight');
  return t('roles.editor.otherRightN', { n: pool.indexOf(right) + 1, count: pool.length });
}

/** The name of a right, or for one without a name otherRightText. */
export function rightText(right: string, groups: readonly RightGroup[], t: TFunction, lang: string, pool?: readonly string[]): string {
  return rightName(right, groups, t, lang) ?? otherRightText(right, groups, t, lang, pool);
}

/** "Details" with the ID of just this one right. */
export function RightIdDetails({ right, className }: { right: string; className?: string }) {
  return (
    <IdDetails className={className} data-right-id={right}>
      <IdList ids={[right]} />
    </IdDetails>
  );
}

/**
 * A right as text; one without a name (or of a module no longer installed)
 * as otherRightText with its own "Details" holding its ID. A named module
 * right shows its module below it, so a module cannot pass its right off
 * as one of the core.
 */
export function RightLabel({ right, groups, pool }: { right: string; groups: readonly RightGroup[]; pool?: readonly string[] }) {
  const { t, i18n } = useTranslation();
  const name = rightName(right, groups, t, i18n.language);
  if (name === null) {
    return (
      <span className="inline-flex min-w-0 flex-col">
        <span className="wrap-anywhere">{otherRightText(right, groups, t, i18n.language, pool)}</span>
        <RightIdDetails right={right} />
      </span>
    );
  }
  if (rightShortKey(right)) return name;
  const group = rightGroup(right, groups);
  return (
    <span className="inline-flex min-w-0 flex-col">
      <span className="wrap-anywhere">{name}</span>
      {group && (
        <span className="text-body-small wrap-anywhere text-on-surface-variant" data-right-module={group.module}>
          {localText(group.name, i18n.language) ?? group.module}
        </span>
      )}
    </span>
  );
}

/** The heading of a group: the core, or the module name in the current language with the module id. */
export function groupTitle(group: RightGroup, t: TFunction, lang: string): string {
  if (group.module === CORE_GROUP) return t('roles.editor.coreGroup');
  const name = localText(group.name, lang);
  return name ? t('roles.editor.moduleGroup', { name, id: group.module }) : group.module;
}
