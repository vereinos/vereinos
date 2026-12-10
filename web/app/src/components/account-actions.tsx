import { useCallback, useEffect, useId, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { FileArchive, Lock, LockOpen, Trash2 } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { accountDataPath, accountDataState, deleteAccount, lockAccount, unlockAccount, type AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { ADMIN_ROLE, hasRight, RIGHT_ACCOUNTS_MANAGE, type Role } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { reasonFor, type RoleAssignments } from './account-roles';
import { Dialog } from './dialog';
import { Hint } from './hint';
import { ReauthCancelled } from './reauth-dialog';

type Kind = 'lock' | 'unlock' | 'delete';

/** A remembered role; reason is why the actor may not give it back, or null. */
type Locked = { role: Role; reason: ReturnType<typeof reasonFor> };

/** Why the core would refuse an action; the page says so before anyone tries. */
export type ActionReason = 'self' | 'memberLeft' | 'roles' | 'lastAdmin';

type Action =
  | { kind: 'lock' | 'delete'; account: AdminAccount }
  | { kind: 'unlock'; account: AdminAccount; restore: string[] };

type Open =
  | { kind: 'none' }
  | { kind: 'lock' | 'delete'; account: AdminAccount }
  | { kind: 'unlock'; account: AdminAccount; selected: string[] };

export interface AccountActionsOptions {
  /** All accounts on the page, to find the only active administration. */
  accounts: readonly AdminAccount[];
  roles: RoleAssignments;
  /** The core's answer replaces the account in the list. */
  onUpdated: (account: AdminAccount) => void;
  onDeleted: (id: string) => void;
  /** The list is out of date (404, roles no longer remembered): read it again. */
  onStale: () => void;
  /** Takes the focus after deleting, when the account's buttons are gone. */
  heading: RefObject<HTMLElement | null>;
}

export interface AccountActions {
  /** Own rights are known and include core.accounts.manage. */
  enabled: boolean;
  /** The own rights include core.privacy.manage: the access report of an account. */
  report: boolean;
  busy: boolean;
  /** Messages and the three dialogs; render once on the page. */
  output: ReactNode;
  reasons: (account: AdminAccount) => Record<Kind, ActionReason | null>;
  request: (kind: Kind, account: AdminAccount) => void;
  /** The lock or unlock button of an account, for the focus after a change. */
  register: (id: string, el: HTMLElement | null) => void;
}

/**
 * Locking, unlocking and deleting accounts on the accounts page. Every call
 * runs through the page's one confirmation dialog (roles.withReauth). The
 * checks before a call only explain; the core decides.
 */
export function useAccountActions({ accounts, roles, onUpdated, onDeleted, onStale, heading }: AccountActionsOptions): AccountActions {
  const { t } = useTranslation();
  const handleError = useApiError();
  const { view, grants, me, withReauth, reload } = roles;
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState<{ text: string; retry?: Action } | null>(null);
  const buttons = useRef(new Map<string, HTMLElement>());
  const [focus, setFocus] = useState<string | null>(null);

  const enabled = view.state === 'ready' && grants !== null && hasRight(grants, RIGHT_ACCOUNTS_MANAGE);
  const report = grantsHave(useGrants(), RIGHT_PRIVACY_MANAGE);
  const roleById = new Map(view.state === 'ready' ? view.roles.map((r) => [r.id, r]) : []);
  const heldBy = (id: string) => (view.state === 'ready' ? (view.held.get(id) ?? []) : []);

  // The new button exists only after the list has rendered the core's answer.
  useEffect(() => {
    if (focus === null) return;
    buttons.current.get(focus)?.focus();
    setFocus(null);
  }, [focus]);

  function reasons(account: AdminAccount): Record<Kind, ActionReason | null> {
    if (account.id === me) return { lock: 'self', unlock: 'self', delete: 'self' };
    const held = heldBy(account.id);
    const admins = accounts.filter((a) => a.status === 'active' && heldBy(a.id).includes(ADMIN_ROLE)).length;
    let remove: ActionReason | null = null;
    if (account.status === 'active' && held.includes(ADMIN_ROLE) && admins === 1) remove = 'lastAdmin';
    else if (grants && held.some((id) => {
      const role = roleById.get(id);
      return role !== undefined && reasonFor(grants, role) !== null;
    })) remove = 'roles';
    return { lock: remove, unlock: account.disabledReason === 'member_left' ? 'memberLeft' : null, delete: remove };
  }

  /** Remembered roles that still exist, with why one cannot be given back. */
  function lockedRoles(account: AdminAccount): Locked[] {
    return account.lockedRoles
      .map((id) => roleById.get(id))
      .filter((r): r is Role => r !== undefined)
      .map((role) => ({ role, reason: grants ? reasonFor(grants, role) : 'missingRights' }));
  }

  function failure(err: unknown, action: Action): { text: string; retry?: Action } | null {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return null;
      }
      if (err.status === 409 && err.code === 'self') return { text: t('accounts.error.self') };
      if (err.status === 409 && err.code === 'last_admin') return { text: t('accounts.error.lastAdmin') };
      if (err.status === 409 && err.code === 'member_left') return { text: t('accounts.error.unlockLeft') };
      if (err.status === 403 && err.code === 'forbidden') return { text: t('roles.error.forbidden') };
      if (err.status === 404) {
        onStale();
        reload();
        return { text: t('accounts.error.gone') };
      }
      if (err.status === 400 && err.fields.restore_roles === 'member_leaving') return { text: t('accounts.error.unlockLeaving') };
      if (err.status === 400 && err.fields.restore_roles === 'not_locked') {
        onStale();
        reload();
        return { text: t('accounts.error.notLocked') };
      }
    }
    return { text: t('accounts.error.general'), retry: action };
  }

  async function run(action: Action) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setStatus('');
    setError(null);
    const { account } = action;
    const vars = { name: account.displayName };
    try {
      if (action.kind === 'delete') {
        await withReauth(() => deleteAccount(account.id));
        onDeleted(account.id);
        setStatus(t('accounts.notice.deleted', vars));
        heading.current?.focus();
      } else {
        const updated = await withReauth(() =>
          action.kind === 'unlock' ? unlockAccount(account.id, action.restore) : lockAccount(account.id),
        );
        onUpdated(updated);
        setStatus(t(action.kind === 'lock' ? 'accounts.notice.locked' : 'accounts.notice.unlocked', vars));
        setFocus(account.id);
      }
      // Locking and deleting take roles, unlocking may give some back.
      reload();
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(failure(err, action));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const register = useCallback((id: string, el: HTMLElement | null) => {
    if (el) buttons.current.set(id, el);
    else buttons.current.delete(id);
  }, []);

  function request(kind: Kind, account: AdminAccount) {
    if (busy || reasons(account)[kind] !== null) return;
    setStatus('');
    setError(null);
    if (kind === 'unlock') {
      const selected = lockedRoles(account).filter((l) => l.reason === null).map((l) => l.role.id);
      setOpen({ kind, account, selected });
    } else {
      setOpen({ kind, account });
    }
  }

  const close = () => setOpen({ kind: 'none' });
  function confirm() {
    if (open.kind === 'none') return;
    close();
    void run(open.kind === 'unlock' ? { kind: 'unlock', account: open.account, restore: open.selected } : open);
  }

  const name = open.kind === 'none' ? '' : open.account.displayName;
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
      <ConfirmDialog
        open={open.kind === 'lock'}
        title={t('accounts.lock.title')}
        confirm={t('accounts.lock.confirm')}
        onClose={close}
        onConfirm={confirm}
      >
        <p className="text-body-medium">{t('accounts.lock.text', { name })}</p>
        <ul className="list-disc pl-6 text-body-medium">
          <li>{t('accounts.lock.roles')}</li>
          <li>{t('accounts.lock.sessions')}</li>
          <li>{t('accounts.lock.signIn')}</li>
        </ul>
        <p className="text-body-medium">{t('accounts.lock.undo')}</p>
      </ConfirmDialog>
      <ConfirmDialog
        open={open.kind === 'unlock'}
        title={t('accounts.unlock.title')}
        confirm={t('accounts.unlock.confirm')}
        onClose={close}
        onConfirm={confirm}
      >
        {open.kind === 'unlock' && (
          <RestoreChoice
            name={name}
            locked={lockedRoles(open.account)}
            selected={open.selected}
            onChange={(selected) => setOpen({ ...open, selected })}
          />
        )}
      </ConfirmDialog>
      <ConfirmDialog
        open={open.kind === 'delete'}
        title={t('accounts.delete.title')}
        confirm={t('accounts.delete.confirm')}
        onClose={close}
        onConfirm={confirm}
      >
        <p className="text-body-medium">{t('accounts.delete.text', { name })}</p>
        {open.kind === 'delete' && open.account.kind === 'guest' ? (
          <>
            <ul className="list-disc pl-6 text-body-medium">
              <li>{t('accounts.delete.guestDevices')}</li>
              <li>{t('accounts.delete.guestHosts')}</li>
              <li>{t('accounts.delete.modules')}</li>
            </ul>
            {report && (
              <p className="text-body-medium">
                {t('accounts.delete.reportQuestion')}{' '}
                <Link
                  to={accountDataPath(open.account.id)}
                  state={accountDataState(open.account)}
                  className="rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
                >
                  {t('accounts.delete.reportLink')}
                </Link>
              </p>
            )}
          </>
        ) : (
          <>
            <ul className="list-disc pl-6 text-body-medium">
              <li>{t('accounts.delete.passkeys')}</li>
              <li>{t('accounts.delete.totp')}</li>
              <li>{t('accounts.delete.sessions')}</li>
              <li>{t('accounts.delete.roles')}</li>
              <li>{t('accounts.delete.modules')}</li>
            </ul>
            {open.kind === 'delete' && open.account.memberId !== null && (
              <p className="text-body-medium">
                {t(open.account.disabledReason === 'member_left' ? 'accounts.delete.memberLeft' : 'accounts.delete.reinvite')}
              </p>
            )}
          </>
        )}
      </ConfirmDialog>
    </>
  );

  return { enabled, report, busy, output, reasons, request, register };
}

/**
 * The buttons of one account: locking and deleting with core.accounts.manage,
 * the access report with core.privacy.manage.
 */
export function AccountActionButtons({ account, actions }: { account: AdminAccount; actions: AccountActions }) {
  const { t } = useTranslation();
  const baseId = useId();
  const { register } = actions;
  const ref = useCallback((el: HTMLElement | null) => register(account.id, el), [register, account.id]);
  if (!actions.enabled && !actions.report) return null;

  const reasons = actions.reasons(account);
  const primary: Kind = account.status === 'active' ? 'lock' : 'unlock';
  const shown: Kind[] = actions.enabled ? [primary, 'delete'] : [];
  const reasonId = (r: ActionReason) => `${baseId}-${r}`;
  const texts = [...new Set(shown.map((k) => reasons[k]).filter((r): r is ActionReason => r !== null))];
  const vars = { name: account.displayName };

  function button(kind: Kind) {
    const reason = reasons[kind];
    const off = reason !== null || actions.busy;
    const Icon = kind === 'lock' ? Lock : kind === 'unlock' ? LockOpen : Trash2;
    return (
      <Hint key={kind} name={`accounts.${kind}`} blocked={reason && t(`accounts.reason.${reason}`)}>
        <Button
          ref={kind === primary ? ref : undefined}
          variant="outline"
          className={cn(kind === 'delete' && 'text-error', off && 'opacity-38')}
          aria-label={t(`accounts.actions.${kind}Label`, vars)}
          aria-disabled={off || undefined}
          aria-describedby={reason ? reasonId(reason) : undefined}
          onClick={() => {
            if (!off) actions.request(kind, account);
          }}
        >
          <Icon aria-hidden="true" />
          {t(`accounts.actions.${kind}`)}
        </Button>
      </Hint>
    );
  }

  return (
    <div className="flex flex-col gap-2 pt-1">
      <div className="flex flex-wrap gap-2">
        {shown.map(button)}
        {actions.report && (
          <Link
            to={accountDataPath(account.id)}
            state={accountDataState(account)}
            className={buttonVariants({ variant: 'outline' })}
            aria-label={t('accounts.actions.reportLabel', vars)}
          >
            <FileArchive aria-hidden="true" />
            {t('accounts.actions.report')}
          </Link>
        )}
      </div>
      {texts.map((r) => (
        <p key={r} id={reasonId(r)} className="text-body-small text-on-surface-variant">
          {t(`accounts.reason.${r}`)}
        </p>
      ))}
    </div>
  );
}

/** Asks before an action; Cancel has the focus, Escape closes without a call. */
function ConfirmDialog({
  open,
  title,
  confirm,
  onClose,
  onConfirm,
  children,
}: {
  open: boolean;
  title: string;
  confirm: string;
  onClose: () => void;
  onConfirm: () => void;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);

  // Runs after Dialog has focused its heading (child effects run first).
  useEffect(() => {
    if (open) cancel.current?.focus();
  }, [open]);

  return (
    <Dialog open={open} title={title} onClose={onClose}>
      {children}
      <div className="flex flex-wrap justify-end gap-2">
        <Button ref={cancel} variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        <Button variant="destructive" onClick={onConfirm}>
          {confirm}
        </Button>
      </div>
    </Dialog>
  );
}

/** Checkboxes of the remembered roles; those the actor may not give are off. */
function RestoreChoice({
  name,
  locked,
  selected,
  onChange,
}: {
  name: string;
  locked: Locked[];
  selected: string[];
  onChange: (selected: string[]) => void;
}) {
  const { t } = useTranslation();
  const baseId = useId();

  const text = <p className="text-body-medium">{t('accounts.unlock.text', { name })}</p>;
  if (locked.length === 0) {
    return (
      <>
        {text}
        <p className="text-body-medium">{t('accounts.unlock.none')}</p>
      </>
    );
  }
  return (
    <>
      {text}
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-2 text-body-medium">{t('accounts.unlock.choose')}</legend>
        {locked.map(({ role, reason }) => {
          const assignable = reason === null;
          const hint = `${baseId}-${role.id}`;
          const checked = assignable && selected.includes(role.id);
          return (
            <div key={role.id} className="flex flex-col">
              <label
                className={cn(
                  'flex min-h-12 items-center gap-3 rounded-small px-2 text-body-large',
                  assignable ? 'hover:bg-on-surface/8' : 'text-on-surface-variant',
                )}
              >
                <input
                  type="checkbox"
                  name="restore"
                  value={role.id}
                  checked={checked}
                  aria-disabled={!assignable || undefined}
                  aria-describedby={assignable ? undefined : hint}
                  onChange={() => {
                    if (!assignable) return;
                    onChange(checked ? selected.filter((id) => id !== role.id) : [...selected, role.id]);
                  }}
                  className={cn('size-5 accent-primary', !assignable && 'opacity-38')}
                />
                <span className="wrap-anywhere">{role.name}</span>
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
    </>
  );
}
