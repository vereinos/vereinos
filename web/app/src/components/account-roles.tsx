import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import type { AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_GROUPS_READ } from '@/lib/groups';
import { formatDate } from '@/lib/members';
import { reloadPage } from '@/lib/reload';
import {
  assignRole,
  effectiveGrants,
  hasRight,
  isAdminRole,
  listRoles,
  mayManage,
  principalsOf,
  RIGHT_ROLES_WRITE,
  rolesOf,
  unassignRole,
  type Grants,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { Dialog } from './dialog';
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
  | { state: 'ready'; roles: Role[]; held: Map<string, string[]>; own: Role[] };

type Action = { kind: 'assign' | 'unassign'; account: RoleAccount; role: Role };

type Open =
  | { kind: 'none' }
  | { kind: 'assign'; account: RoleAccount }
  | { kind: 'unassign'; account: RoleAccount; role: Role };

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
  requestUnassign: (account: RoleAccount, role: Role) => void;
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

/**
 * Reads all roles once, then who holds each of them (in parallel), and turns
 * that around into "account → roles": roles + 2 requests for any number of
 * accounts.
 */
async function loadView(me: string | undefined, signal: AbortSignal): Promise<View> {
  const [roles, own] = await Promise.all([listRoles(signal), me ? rolesOf(me, signal) : Promise.resolve([])]);
  const lists = await Promise.all(roles.map((r) => principalsOf(r.id, signal)));
  const held = new Map<string, string[]>();
  roles.forEach((role, i) => {
    for (const p of lists[i] ?? []) held.set(p, [...(held.get(p) ?? []), role.id]);
  });
  return { state: 'ready', roles, held, own };
}

/**
 * Roles of the accounts on a page, with assigning and unassigning. Every
 * change runs through useReauth, so a fresh confirmation the core may ask
 * for later needs no change here. `onAccountsStale` reloads the page's
 * account list when the core says an account is gone.
 */
export function useRoleAssignments(onAccountsStale?: () => void): RoleAssignments {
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
    const controller = new AbortController();
    const { signal } = controller;
    loadView(me, signal).then(
      (v) => !signal.aborted && setView(v),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        setView(problem === 'error' || problem === 'invalid' ? { state: 'error' } : { state: 'hidden' });
      },
    );
    return () => controller.abort();
  }, [me, attempt, handleError]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  const grants = useMemo(() => (view.state === 'ready' ? effectiveGrants(view.own) : null), [view]);
  const canWrite = grants !== null && hasRight(grants, RIGHT_ROLES_WRITE);
  const canReadGroups = grants !== null && hasRight(grants, RIGHT_GROUPS_READ);
  const rememberOrigins = useCallback((principal: string, o: Origins) => setOrigins((m) => new Map(m).set(principal, o)), []);

  function changed(action: Action) {
    setView((v) => {
      if (v.state !== 'ready') return v;
      const { account, role } = action;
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
    const { kind, account, role } = action;
    try {
      await withReauth(() => (kind === 'assign' ? assignRole(role.id, account.id) : unassignRole(role.id, account.id)));
      changed(action);
      setOriginsRefresh((n) => n + 1);
      const vars = { role: role.name, name: account.displayName };
      setStatus(t(kind === 'assign' ? 'roles.notice.assigned' : 'roles.notice.unassigned', vars));
      // The button with the focus goes away (a chip, or "assign" once the
      // account has every role); the account's roles take it.
      const all = view.state === 'ready' && (view.held.get(account.id) ?? []).length + 1 >= view.roles.length;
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
          onClose={close}
          onAssign={(role) => {
            if (open.kind !== 'assign') return;
            const account = open.account;
            close();
            void run({ kind: 'assign', account, role });
          }}
        />
      )}
      <UnassignDialog
        open={open.kind === 'unassign' ? open : null}
        self={open.kind === 'unassign' && open.account.id === me}
        stays={open.kind === 'unassign' ? staysVia(origins.get(open.account.id), open.role.id) : ''}
        onClose={close}
        onConfirm={() => {
          if (open.kind !== 'unassign') return;
          const { account, role } = open;
          close();
          void run({ kind: 'unassign', account, role });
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
    requestUnassign: (account, role) => {
      setStatus('');
      setError(null);
      setOpen({ kind: 'unassign', account, role });
    },
    register,
    canReadGroups,
    originsRefresh,
    rememberOrigins,
  };
}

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
  const { view, grants, canWrite, busy, register, canReadGroups, originsRefresh, rememberOrigins } = roles;
  const remember = useCallback((o: Origins) => rememberOrigins(account.id, o), [rememberOrigins, account.id]);
  const ref = useCallback((el: HTMLElement | null) => register(account.id, el), [register, account.id]);
  if (view.state !== 'ready' || !grants) return null;

  const byId = new Map(view.roles.map((r) => [r.id, r]));
  const held = (view.held.get(account.id) ?? []).map((id) => byId.get(id)).filter((r): r is Role => r !== undefined);
  const editable = canWrite && !isDisabled(account);
  const reasons = editable ? [...new Set(held.map((r) => reasonFor(grants, r)).filter((r): r is Reason => r !== null))] : [];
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
        {held.length === 0 ? (
          <p className="text-body-medium">{t('roles.account.none')}</p>
        ) : (
          <ul className="flex flex-wrap gap-2">
            {held.map((role) => {
              const reason = reasonFor(grants, role);
              return (
                <li key={role.id} className={cn(chipClass, editable ? 'pr-1' : 'pr-3')}>
                  <span className="wrap-anywhere">{role.name}</span>
                  {editable && (
                    <button
                      type="button"
                      aria-label={t('roles.account.unassignLabel', { role: role.name, name: account.displayName })}
                      aria-disabled={reason !== null || busy || undefined}
                      aria-describedby={reason ? reasonId(reason) : undefined}
                      onClick={() => {
                        if (reason === null && !busy) roles.requestUnassign(account, role);
                      }}
                      className={cn(
                        '-m-3 inline-flex size-12 items-center justify-center rounded-full focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
                        reason === null ? 'text-on-surface-variant hover:bg-on-surface/8' : 'opacity-38',
                      )}
                    >
                      <X aria-hidden="true" className="size-4" />
                    </button>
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
  onClose,
  onAssign,
}: {
  account: RoleAccount | null;
  roles: Role[];
  grants: Grants;
  onClose: () => void;
  onAssign: (role: Role) => void;
}) {
  const { t } = useTranslation();
  const baseId = useId();
  const [chosen, setChosen] = useState('');
  const [message, setMessage] = useState('');
  const role = roles.find((r) => r.id === chosen);

  function close() {
    setChosen('');
    setMessage('');
    onClose();
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!role || reasonFor(grants, role) !== null) {
      setMessage(t('roles.assign.required'));
      return;
    }
    setChosen('');
    setMessage('');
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
          {role && isAdminRole(role) && (
            <p role="note" className="rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container">
              {t('roles.assign.adminHint')}
            </p>
          )}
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

/** Asks before a role is taken; Cancel has the focus. */
function UnassignDialog({
  open,
  self,
  stays,
  onClose,
  onConfirm,
}: {
  open: { account: RoleAccount; role: Role } | null;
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
            {t('roles.unassign.text', { name: open.account.displayName, role: open.role.name })}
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
