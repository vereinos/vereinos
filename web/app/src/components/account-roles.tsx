import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Select } from '@vereinos/ui/components/select';
import type { AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { buildTree, flatten, listDepartments, pathText, type Department, type TreeNode } from '@/lib/departments';
import { RIGHT_GROUPS_READ } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { formatDate } from '@/lib/members';
import { reloadPage } from '@/lib/reload';
import { useRightSentences } from '@/lib/right-sentences';
import {
  ADMIN_ROLE,
  assignRole,
  assignScoped,
  effectiveGrants,
  hasRight,
  isAdminRole,
  listRoles,
  mayManage,
  personRoles,
  principalsOf,
  RIGHT_MEMBERS_READ,
  RIGHT_MEMBERS_WRITE,
  RIGHT_ROLES_WRITE,
  rolesOf,
  scopedOfRole,
  scopeRuleText,
  unassignRole,
  unassignScoped,
  type Grants,
  type PersonRoles,
  type Role,
  type ScopedAssignment,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { BlockedHint, Hint } from './hint';
import { ReauthCancelled, useReauth } from './reauth-dialog';
import { RoleOrigins, useStaysThroughGroups, type Origins } from './role-origins';

/**
 * The account as this component needs it. `status` comes with account
 * locking (#42); a missing status means active. An active account with
 * `memberLeftOn` gets no new role: the core refuses it (member_leaving).
 */
export type RoleAccount = Pick<AdminAccount, 'id' | 'displayName'> & {
  status?: string;
  memberLeftOn?: string | null;
};

type View =
  | { state: 'loading' }
  /** No core.roles.read (or no role API): the page shows no roles at all. */
  | { state: 'hidden' }
  | { state: 'error' }
  | {
      state: 'ready';
      roles: Role[];
      held: Map<string, string[]>;
      own: Role[];
      /** Roles given for one department, of the roles that can be (scopable). */
      scoped: ScopedAssignment[];
      /** null when the departments cannot be read (403) or no role is scopable. */
      departments: Department[] | null;
      /** For one account only: its roles with their origins, as the core counts them. */
      person?: PersonRoles;
    };

/** department set: the role for that department and its sub-departments only. */
type Action = { kind: 'assign' | 'unassign'; account: RoleAccount; role: Role; department?: string };

type Open =
  | { kind: 'none' }
  | { kind: 'assign'; account: RoleAccount }
  | { kind: 'unassign'; account: RoleAccount; role: Role; department?: string };

/** Why a role cannot be given or taken; null if it can. */
type Reason = 'onlyAdmin' | 'missingRights';

export interface RoleAssignments {
  view: View;
  /** Effective rights of the signed-in account; null until loaded. */
  grants: Grants | null;
  /** May give and take roles at all (core.roles.write). */
  canWrite: boolean;
  /** Reads roles and assignments again; the current view stays until then. */
  reload: () => void;
  /**
   * Runs a sensitive action with the page's one confirmation dialog (useReauth);
   * other actions on the page use it too.
   */
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  /** Messages, the load error and every dialog; render once on the page. */
  output: ReactNode;
  /** For AccountRoles. */
  me: string | undefined;
  busy: boolean;
  requestAssign: (account: RoleAccount) => void;
  /** department set: takes the role given for that department only. */
  requestUnassign: (account: RoleAccount, role: Role, department?: string) => void;
  /** The path of a department, or "Department (not visible)". */
  departmentName: (id: string) => string;
  register: (principal: string, el: HTMLElement | null) => void;
  /** May see the names of groups in the origins of roles (core.groups.read). */
  canReadGroups: boolean;
  /** Changes after every change of a role: open origins load again. */
  originsRefresh: number;
  /** Keeps the origins an account's disclosure loaded, for the question before taking a role. */
  rememberOrigins: (principal: string, origins: Origins) => void;
}

export function reasonFor(grants: Grants, role: Role): Reason | null {
  if (mayManage(grants, role)) return null;
  return isAdminRole(role) ? 'onlyAdmin' : 'missingRights';
}

const isDisabled = (account: RoleAccount) => account.status === 'disabled';

/** The departments, or null when the account may not read them. */
async function readableDepartments(signal: AbortSignal): Promise<Department[] | null> {
  try {
    return await listDepartments(signal);
  } catch (err) {
    if (err instanceof ApiError && err.status === 403) return null;
    throw err;
  }
}

/**
 * Reads all roles once, then who holds each of them (in parallel), and turns
 * that around into "account → roles": roles + 2 requests for any number of
 * accounts. Roles that can be given for one department add one request
 * each for those assignments, and one for the departments.
 */
async function loadView(me: string | undefined, signal: AbortSignal): Promise<View> {
  const [roles, own] = await Promise.all([listRoles(signal), me ? rolesOf(me, signal) : Promise.resolve([])]);
  const scopable = roles.filter((r) => r.scopable);
  const [lists, scopedLists, departments] = await Promise.all([
    Promise.all(roles.map((r) => principalsOf(r.id, signal))),
    Promise.all(scopable.map((r) => scopedOfRole(r.id, signal))),
    scopable.length > 0 ? readableDepartments(signal) : Promise.resolve(null),
  ]);
  const held = new Map<string, string[]>();
  roles.forEach((role, i) => {
    for (const p of lists[i] ?? []) held.set(p, [...(held.get(p) ?? []), role.id]);
  });
  return { state: 'ready', roles, held, own, scoped: scopedLists.flat(), departments };
}

/**
 * The same view for one account: its roles with their origins in one
 * request instead of the holders of every role. held also names the
 * holders of admin, so the actions can tell the only administration.
 */
async function loadPersonView(me: string | undefined, principal: string, signal: AbortSignal): Promise<View> {
  const [roles, own, person, admins] = await Promise.all([
    listRoles(signal),
    me ? rolesOf(me, signal) : Promise.resolve([]),
    personRoles(principal, signal),
    principalsOf(ADMIN_ROLE, signal),
  ]);
  const departments = roles.some((r) => r.scopable) ? await readableDepartments(signal) : null;
  const held = new Map<string, string[]>(admins.map((p) => [p, [ADMIN_ROLE]]));
  held.set(
    principal,
    person.roles.filter((r) => r.direct).map((r) => r.id),
  );
  return { state: 'ready', roles, held, own, scoped: person.scoped, departments, person };
}

/** The departments in reading order with their paths ("Fußball / Jugend"). */
export function useDepartmentNodes(departments: Department[] | null): TreeNode[] | null {
  const { i18n } = useTranslation();
  return useMemo(() => (departments ? flatten(buildTree(departments, i18n.language)) : null), [departments, i18n.language]);
}

/** The path of a department, or the text for one the account cannot see. */
export function departmentLabel(nodes: readonly TreeNode[] | null, id: string, hidden: string): string {
  const node = nodes?.find((n) => n.department.id === id);
  return node ? pathText(node.path) : hidden;
}

/**
 * Roles of the accounts on a page, with assigning and unassigning. Every
 * change runs through useReauth, so a fresh confirmation the core may ask
 * for later needs no change here. `onAccountsStale` reloads the page's
 * account list when the core says an account is gone. With `principal`
 * it reads only that account (the person page) and reads it again after
 * every change, so its origins stay right. enabled false asks nothing
 * (no core.roles.read): the view stays hidden.
 */
export function useRoleAssignments(
  onAccountsStale?: () => void,
  { principal, enabled = true }: { principal?: string; enabled?: boolean } = {},
): RoleAssignments {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const handleError = useApiError();
  const me = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);

  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState<{ text: string; retry?: Action } | null>(null);
  const groups = useRef(new Map<string, HTMLElement>());
  // Only in the state of the page: the origins the disclosures loaded.
  const [origins, setOrigins] = useState<ReadonlyMap<string, Origins>>(new Map());
  const [originsRefresh, setOriginsRefresh] = useState(0);
  const staysVia = useStaysThroughGroups();
  const stale = useRef(onAccountsStale);
  stale.current = onAccountsStale;

  useEffect(() => {
    if (!enabled) {
      setView({ state: 'hidden' });
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    (principal === undefined ? loadView(me, signal) : loadPersonView(me, principal, signal)).then(
      (v) => !signal.aborted && setView(v),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        setView(problem === 'error' || problem === 'invalid' ? { state: 'error' } : { state: 'hidden' });
      },
    );
    return () => controller.abort();
  }, [me, principal, enabled, attempt, handleError]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  const grants = useMemo(() => (view.state === 'ready' ? effectiveGrants(view.own) : null), [view]);
  const canWrite = grants !== null && hasRight(grants, RIGHT_ROLES_WRITE);
  const canReadGroups = grants !== null && hasRight(grants, RIGHT_GROUPS_READ);
  const rememberOrigins = useCallback((principal: string, o: Origins) => setOrigins((m) => new Map(m).set(principal, o)), []);

  function changed(action: Action) {
    setView((v) => {
      if (v.state !== 'ready') return v;
      const { account, role, department } = action;
      if (department !== undefined) {
        const others = v.scoped.filter((a) => !(a.role === role.id && a.principal === account.id && a.department === department));
        const scoped = action.kind === 'assign' ? [...others, { role: role.id, principal: account.id, department }] : others;
        return { ...v, scoped };
      }
      const held = new Map(v.held);
      const ids = (held.get(account.id) ?? []).filter((id) => id !== role.id);
      held.set(account.id, action.kind === 'assign' ? [...ids, role.id] : ids);
      // A role given to oneself adds rights; taking one away reloads the page.
      const own = account.id === me && action.kind === 'assign' ? [...v.own, role] : v.own;
      return { ...v, held, own };
    });
  }

  function failure(err: unknown, action: Action): { text: string; retry?: Action } | null {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return null;
      }
      if (err.status === 409 && err.code === 'last_admin') return { text: t('roles.error.lastAdmin') };
      if (action.department !== undefined) {
        if (err.status === 400 && err.code === 'not_scopable') return { text: `${t('roles.error.notScopable', { role: action.role.name })} ${scopeRuleText(t)}` };
        if (err.status === 400 && err.code === 'admin_not_allowed') return { text: t('roles.error.adminNotAllowed') };
        if (err.status === 400 && err.fields.department === 'unknown') {
          reload();
          return { text: t('roles.error.departmentUnknown') };
        }
        if (err.status === 403 && err.code === 'forbidden') return { text: t('roles.error.forbiddenScoped') };
      }
      if (err.status === 400 && err.fields.principal === 'unknown_account') {
        reload();
        stale.current?.();
        return { text: t('roles.error.unknownAccount') };
      }
      if (err.status === 400 && err.fields.principal === 'member_leaving') return { text: t('roles.error.memberLeaving') };
      if (err.status === 403 && err.code === 'forbidden') return { text: t('roles.error.forbidden') };
      if (err.status === 404) {
        reload();
        return { text: t('roles.error.roleGone') };
      }
    }
    return { text: t('roles.error.general'), retry: action };
  }

  async function run(action: Action) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setStatus('');
    setError(null);
    const { kind, account, role, department } = action;
    try {
      await withReauth(() => {
        if (department !== undefined) {
          return kind === 'assign' ? assignScoped(role.id, account.id, department) : unassignScoped(role.id, account.id, department);
        }
        return kind === 'assign' ? assignRole(role.id, account.id) : unassignRole(role.id, account.id);
      });
      changed(action);
      setOriginsRefresh((n) => n + 1);
      if (principal !== undefined) reload();
      if (department === undefined) {
        const vars = { role: role.name, name: account.displayName };
        setStatus(t(kind === 'assign' ? 'roles.notice.assigned' : 'roles.notice.unassigned', vars));
      } else {
        const vars = { role: role.name, name: account.displayName, department: departmentName(department) };
        setStatus(t(kind === 'assign' ? 'roles.notice.assignedScoped' : 'roles.notice.unassignedScoped', vars));
      }
      // The button with the focus goes away (a chip, or "assign" once the
      // account has every role); the account's roles take it.
      const all =
        department === undefined && view.state === 'ready' && (view.held.get(account.id) ?? []).length + 1 >= view.roles.length;
      if (kind === 'unassign' || all) groups.current.get(account.id)?.focus();
      // Own rights are fewer now: start over with what the core allows.
      if (kind === 'unassign' && account.id === me) reloadPage();
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(failure(err, action));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const register = useCallback((principal: string, el: HTMLElement | null) => {
    if (el) groups.current.set(principal, el);
    else groups.current.delete(principal);
  }, []);

  const nodes = useDepartmentNodes(view.state === 'ready' ? view.departments : null);
  const departmentName = (id: string) => departmentLabel(nodes, id, t('roles.account.departmentHidden'));
  const scopedName = (role: string, department: string) => t('roles.account.scopedName', { role, department });

  const close = () => setOpen({ kind: 'none' });
  const output = (
    <>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error?.text}
      </div>
      {error?.retry && (
        <Button variant="outline" className="self-start" onClick={() => void run(error.retry!)}>
          {t('roles.error.retry')}
        </Button>
      )}
      {view.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('roles.account.loadError')}
          </p>
          <Button
            variant="outline"
            onClick={() => {
              setView({ state: 'loading' });
              reload();
            }}
          >
            {t('roles.error.retry')}
          </Button>
        </div>
      )}
      {view.state === 'ready' && grants && (
        <AssignDialog
          account={open.kind === 'assign' ? open.account : null}
          roles={open.kind === 'assign' ? view.roles.filter((r) => !(view.held.get(open.account.id) ?? []).includes(r.id)) : []}
          grants={grants}
          departments={nodes}
          onClose={close}
          onAssign={(role, department) => {
            if (open.kind !== 'assign') return;
            const account = open.account;
            close();
            void run(department === undefined ? { kind: 'assign', account, role } : { kind: 'assign', account, role, department });
          }}
        />
      )}
      <UnassignDialog
        open={
          open.kind === 'unassign'
            ? {
                account: open.account,
                role: open.department === undefined ? open.role.name : scopedName(open.role.name, departmentName(open.department)),
              }
            : null
        }
        self={open.kind === 'unassign' && open.account.id === me}
        stays={open.kind === 'unassign' && open.department === undefined ? staysVia(origins.get(open.account.id), open.role.id) : ''}
        onClose={close}
        onConfirm={() => {
          if (open.kind !== 'unassign') return;
          const { account, role, department } = open;
          close();
          void run(department === undefined ? { kind: 'unassign', account, role } : { kind: 'unassign', account, role, department });
        }}
      />
      {reauthDialog}
    </>
  );

  return {
    view,
    grants,
    canWrite,
    reload,
    withReauth,
    output,
    me,
    busy,
    requestAssign: (account) => {
      setStatus('');
      setError(null);
      setOpen({ kind: 'assign', account });
    },
    requestUnassign: (account, role, department) => {
      setStatus('');
      setError(null);
      setOpen(department === undefined ? { kind: 'unassign', account, role } : { kind: 'unassign', account, role, department });
    },
    departmentName,
    register,
    canReadGroups,
    originsRefresh,
    rememberOrigins,
  };
}

const unassignClass =
  '-m-3 inline-flex size-12 shrink-0 items-center justify-center rounded-full focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

const chipClass =
  'inline-flex min-h-8 items-center gap-1 rounded-small border border-outline-variant bg-surface-container-low py-1 pl-3 text-label-large text-on-surface-variant';

/**
 * The roles of one account as chips; with core.roles.write a button per
 * chip to take the role and one to give another. Nothing while loading or
 * without the right to read roles.
 */
export function AccountRoles({ account, roles }: { account: RoleAccount; roles: RoleAssignments }) {
  const { t, i18n } = useTranslation();
  const baseId = useId();
  const { view, grants, canWrite, busy, register, canReadGroups, originsRefresh, rememberOrigins, departmentName } = roles;
  const remember = useCallback((o: Origins) => rememberOrigins(account.id, o), [rememberOrigins, account.id]);
  const ref = useCallback((el: HTMLElement | null) => register(account.id, el), [register, account.id]);
  if (view.state !== 'ready' || !grants) return null;

  const byId = new Map(view.roles.map((r) => [r.id, r]));
  const held = (view.held.get(account.id) ?? []).map((id) => byId.get(id)).filter((r): r is Role => r !== undefined);
  const scoped = view.scoped
    .filter((a) => a.principal === account.id)
    .map((a) => ({ role: byId.get(a.role), department: a.department }))
    .filter((a): a is { role: Role; department: string } => a.role !== undefined);
  const editable = canWrite && !isDisabled(account);
  const reasons = editable
    ? [...new Set([...held, ...scoped.map((a) => a.role)].map((r) => reasonFor(grants, r)).filter((r): r is Reason => r !== null))]
    : [];
  const reasonId = (r: Reason) => `${baseId}-${r}`;
  const assignable = view.roles.some((r) => !held.includes(r));
  const leavingOn = isDisabled(account) ? null : (account.memberLeftOn ?? null);
  const leavingId = `${baseId}-leaving`;

  return (
    <>
      <div
        ref={ref}
        tabIndex={-1}
        aria-labelledby={`${baseId}-label`}
        role="group"
        className="flex flex-col gap-2 pt-1 focus:outline-hidden"
      >
        <p id={`${baseId}-label`} className="text-label-large text-on-surface-variant">
          {t('roles.account.label')}
        </p>
        {held.length === 0 && scoped.length === 0 ? (
          <p className="text-body-medium">{t('roles.account.none')}</p>
        ) : held.length === 0 ? null : (
          <ul className="flex flex-wrap gap-2">
            {held.map((role) => {
              const reason = reasonFor(grants, role);
              return (
                <li key={role.id} className={cn(chipClass, editable ? 'pr-1' : 'pr-3')}>
                  <span className="wrap-anywhere">{role.name}</span>
                  {editable && (
                    <Hint name="roles.unassign" blocked={reason && t(`roles.reason.${reason}`)}>
                      <button
                        type="button"
                        aria-label={t('roles.account.unassignLabel', { role: role.name, name: account.displayName })}
                        aria-disabled={reason !== null || busy || undefined}
                        aria-describedby={reason ? reasonId(reason) : undefined}
                        onClick={() => {
                          if (reason === null && !busy) roles.requestUnassign(account, role);
                        }}
                        className={cn(unassignClass, reason === null ? 'text-on-surface-variant hover:bg-on-surface/8' : 'opacity-38')}
                      >
                        <X aria-hidden="true" className="size-4" />
                      </button>
                    </Hint>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        {scoped.length > 0 && (
          <ul className="flex flex-wrap gap-2" aria-label={t('roles.account.scopedLabel')} data-scoped-roles="">
            {scoped.map(({ role, department }) => {
              const reason = reasonFor(grants, role);
              const name = t('roles.account.scopedName', { role: role.name, department: departmentName(department) });
              return (
                <li key={`${role.id}/${department}`} className={cn(chipClass, editable ? 'pr-1' : 'pr-3')}>
                  <span className="wrap-anywhere">{name}</span>
                  {editable && (
                    <Hint name="roles.unassign" blocked={reason && t(`roles.reason.${reason}`)}>
                      <button
                        type="button"
                        aria-label={t('roles.account.unassignLabel', { role: name, name: account.displayName })}
                        aria-disabled={reason !== null || busy || undefined}
                        aria-describedby={reason ? reasonId(reason) : undefined}
                        onClick={() => {
                          if (reason === null && !busy) roles.requestUnassign(account, role, department);
                        }}
                        className={cn(unassignClass, reason === null ? 'text-on-surface-variant hover:bg-on-surface/8' : 'opacity-38')}
                      >
                        <X aria-hidden="true" className="size-4" />
                      </button>
                    </Hint>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        {reasons.map((r) => (
          <p key={r} id={reasonId(r)} className="text-body-small text-on-surface-variant">
            {t(`roles.reason.${r}`)}
          </p>
        ))}
        {canWrite && isDisabled(account) && (
          <p className="text-body-small text-on-surface-variant">{t('roles.account.disabled')}</p>
        )}
        {editable && assignable && (
          <BlockedHint reason={leavingOn && t('roles.account.leaving', { date: formatDate(leavingOn, i18n.language) })}>
            <Button
              variant="outline"
              className={cn('self-start', leavingOn && 'opacity-38')}
              aria-label={t('roles.account.assignLabel', { name: account.displayName })}
              aria-disabled={busy || leavingOn !== null || undefined}
              aria-describedby={leavingOn ? leavingId : undefined}
              onClick={() => {
                if (!busy && !leavingOn) roles.requestAssign(account);
              }}
            >
              <Plus aria-hidden="true" />
              {t('roles.account.assign')}
            </Button>
          </BlockedHint>
        )}
        {editable && assignable && leavingOn && (
          <p id={leavingId} className="text-body-small text-on-surface-variant">
            {t('roles.account.leaving', { date: formatDate(leavingOn, i18n.language) })}
          </p>
        )}
      </div>
      <RoleOrigins
        principal={account.id}
        name={account.displayName}
        canReadGroups={canReadGroups}
        disclosure
        refresh={originsRefresh}
        onLoaded={remember}
      />
    </>
  );
}

/** Choose one of the roles the account does not have yet. */
function AssignDialog({
  account,
  roles,
  grants,
  departments,
  onClose,
  onAssign,
}: {
  account: RoleAccount | null;
  roles: Role[];
  grants: Grants;
  /** The departments to choose from; null when they cannot be read. */
  departments: TreeNode[] | null;
  onClose: () => void;
  /** department set: the role only for it and its sub-departments. */
  onAssign: (role: Role, department?: string) => void;
}) {
  const { t } = useTranslation();
  const baseId = useId();
  const [chosen, setChosen] = useState('');
  const [onlyDepartment, setOnlyDepartment] = useState(false);
  const [department, setDepartment] = useState('');
  const [message, setMessage] = useState('');
  const role = roles.find((r) => r.id === chosen);
  // Offered only where the core can give the role for one department and the departments are known.
  const scopeChoice = role?.scopable === true && !isAdminRole(role) && departments !== null && departments.length > 0;

  function reset() {
    setChosen('');
    setOnlyDepartment(false);
    setDepartment('');
    setMessage('');
  }

  function close() {
    reset();
    onClose();
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!role || reasonFor(grants, role) !== null) {
      setMessage(t('roles.assign.required'));
      return;
    }
    if (scopeChoice && onlyDepartment) {
      if (!departments.some((n) => n.department.id === department)) {
        setMessage(t('roles.assign.departmentRequired'));
        return;
      }
      reset();
      onAssign(role, department);
      return;
    }
    reset();
    onAssign(role);
  }

  return (
    <Dialog open={account !== null} title={t('roles.assign.title')} onClose={close}>
      {account && (
        <form noValidate onSubmit={submit} className="flex flex-col gap-4">
          <fieldset className="flex flex-col gap-1">
            <legend className="mb-2 text-body-medium">{t('roles.assign.intro', { name: account.displayName })}</legend>
            {roles.map((r) => {
              const reason = reasonFor(grants, r);
              const hint = `${baseId}-${r.id}`;
              return (
                <div key={r.id} className="flex flex-col">
                  <label
                    className={cn(
                      'flex min-h-12 items-center gap-3 rounded-small px-2 text-body-large',
                      reason ? 'text-on-surface-variant' : 'hover:bg-on-surface/8',
                    )}
                  >
                    <input
                      type="radio"
                      name="role"
                      value={r.id}
                      checked={chosen === r.id}
                      aria-disabled={reason !== null || undefined}
                      aria-describedby={reason ? hint : undefined}
                      onChange={() => {
                        if (reason === null) setChosen(r.id);
                      }}
                      className={cn('size-5 accent-primary', reason && 'opacity-38')}
                    />
                    <span className="wrap-anywhere">{r.name}</span>
                  </label>
                  {reason && (
                    <p id={hint} className="pb-2 pl-10 text-body-small text-on-surface-variant">
                      {t(`roles.reason.${reason}`)}
                    </p>
                  )}
                </div>
              );
            })}
          </fieldset>
          {scopeChoice && (
            <fieldset className="flex flex-col gap-1" data-scope-choice="">
              <legend className="mb-2 text-body-medium">{t('roles.assign.scopeLegend', { role: role.name })}</legend>
              {[false, true].map((only) => (
                <label key={String(only)} className="flex min-h-12 items-center gap-3 rounded-small px-2 text-body-large hover:bg-on-surface/8">
                  <input
                    type="radio"
                    name="scope"
                    checked={onlyDepartment === only}
                    onChange={() => setOnlyDepartment(only)}
                    className="size-5 accent-primary"
                  />
                  <span>{t(only ? 'roles.assign.scopeDepartment' : 'roles.assign.scopeClub')}</span>
                </label>
              ))}
              {onlyDepartment && (
                <div className="flex flex-col gap-1 pl-10">
                  <label htmlFor={`${baseId}-department`} className="text-label-large text-on-surface-variant">
                    {t('roles.assign.department')}
                  </label>
                  <Select
                    id={`${baseId}-department`}
                    value={department}
                    aria-describedby={
                      role.rights.includes(RIGHT_MEMBERS_READ) ? `${baseId}-department-hint ${baseId}-department-way` : `${baseId}-department-hint`
                    }
                    onChange={(e) => setDepartment(e.target.value)}
                  >
                    <option value="">{t('roles.assign.departmentChoose')}</option>
                    {departments.map((n) => (
                      <option key={n.department.id} value={n.department.id}>
                        {pathText(n.path)}
                      </option>
                    ))}
                  </Select>
                  <p id={`${baseId}-department-hint`} className="text-body-small text-on-surface-variant">
                    {t('roles.assign.departmentHint')}
                  </p>
                  {role.rights.includes(RIGHT_MEMBERS_READ) && (
                    <p id={`${baseId}-department-way`} className="text-body-small text-on-surface-variant">
                      {t('roles.assign.departmentWay')}
                    </p>
                  )}
                  {role.rights.includes(RIGHT_MEMBERS_WRITE) && (
                    <p role="note" className="text-body-small text-on-surface-variant" data-scope-write="">
                      {t('roles.assign.scopeWrite')}
                    </p>
                  )}
                </div>
              )}
              <HelpLink href={helpHref('rollen', 'abteilung')}>{t('roles.assign.scopeHelp')}</HelpLink>
            </fieldset>
          )}
          {role && isAdminRole(role) && (
            <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
              {t('roles.assign.adminHint')}
            </p>
          )}
          {role && !isAdminRole(role) && <RoleCan rights={role.rights} />}
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
            {message}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t('auth.cancel')}
            </Button>
            <Button type="submit">{t('roles.assign.confirm')}</Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}

/** How many sentences "Can: …" shows before "and N more". */
const CAN_MAX = 5;

/** "Can: …": what the chosen role lets someone do, in at most CAN_MAX sentences. */
function RoleCan({ rights }: { rights: readonly string[] }) {
  const { t } = useTranslation();
  const { groupedSentences } = useRightSentences();
  const sentences = groupedSentences(rights).flatMap((g) => g.sentences);
  const more = sentences.length - CAN_MAX;
  return (
    <div className="flex flex-col gap-1 rounded-medium bg-surface-container-high p-3 text-body-medium" data-role-can="">
      <p className="text-label-large">{t('people.assign.can')}</p>
      {sentences.length === 0 ? (
        <p>{t('people.assign.nothing')}</p>
      ) : (
        <ul className="flex list-disc flex-col gap-1 pl-5">
          {sentences.slice(0, CAN_MAX).map((s) => (
            <li key={s.right} className="wrap-anywhere">
              {s.text}
            </li>
          ))}
          {more > 0 && <li>{t('people.assign.more', { count: more })}</li>}
        </ul>
      )}
    </div>
  );
}

/** Asks before a role is taken; Cancel has the focus. */
function UnassignDialog({
  open,
  self,
  stays,
  onClose,
  onConfirm,
}: {
  /** role: the name to show, with its department when given for one. */
  open: { account: RoleAccount; role: string } | null;
  self: boolean;
  /** Which groups still give the role afterwards; '' when none or unknown. */
  stays: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  const isOpen = open !== null;

  // Runs after Dialog has focused its heading (child effects run first).
  useEffect(() => {
    if (isOpen) cancel.current?.focus();
  }, [isOpen]);

  return (
    <Dialog open={isOpen} title={t('roles.unassign.title')} onClose={onClose}>
      {open && (
        <>
          <p className="text-body-medium">
            {t('roles.unassign.text', { name: open.account.displayName, role: open.role })}
          </p>
          {stays && (
            <p role="note" className="rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container" data-unassign-stays="">
              {stays}
            </p>
          )}
          {self && (
            <p role="note" className="rounded-medium bg-error-container p-3 text-body-medium text-on-error-container">
              {t('roles.unassign.self')}
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            <Button ref={cancel} variant="ghost" onClick={onClose}>
              {t('auth.cancel')}
            </Button>
            <Button variant="destructive" onClick={onConfirm}>
              {t('roles.unassign.confirm')}
            </Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
