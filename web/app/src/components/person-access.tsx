import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react';
import { Link } from 'react-router';
import { Trans, useTranslation } from 'react-i18next';
import { Link2Off, Pencil, Plus, Send, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { AccountActionButtons, useAccountActions } from '@/components/account-actions';
import { reasonFor, useRoleAssignments } from '@/components/account-roles';
import { useDesktopOnly } from '@/components/desktop-only';
import { HelpLink } from '@/components/help-link';
import { BlockedHint, Hint } from '@/components/hint';
import { formatDateTime, InviteDialog, type InviteStep } from '@/components/invite-dialog';
import { PersonRights } from '@/components/person-rights';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { summaryClass, textLinkClass } from '@/components/text-link';
import {
  createInvite,
  inviteMailStatus,
  listAccounts,
  listInvites,
  revokeInvite,
  type AdminAccount,
  type Invite,
  type InviteMailStatus,
} from '@/lib/accounts';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { GROUPS_PATH, listGroups } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { formatDate, today, type Member } from '@/lib/members';
import { personChangePath } from '@/lib/person-change';
import { hasLeft } from '@/lib/person-rights';
import { buildTree, flatten, listDepartments, pathText } from '@/lib/departments';
import { listRoles, RIGHT_ROLES_READ, RIGHT_ROLES_WRITE, roleEditPath, type Role } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { Description } from './description';

type Access =
  | { state: 'loading' }
  | { state: 'hidden' }
  | { state: 'error' }
  | { state: 'ready'; accounts: AdminAccount[]; account?: AdminAccount; invite?: Invite };

/** The accounts (all of them, to tell the only administration) and the open invitation of a member. */
async function loadAccess(memberId: string, signal?: AbortSignal): Promise<Access> {
  const [accounts, invites] = await Promise.all([listAccounts(signal), listInvites(signal)]);
  return {
    state: 'ready',
    accounts,
    account: accounts.find((a) => a.memberId === memberId),
    invite: invites.find((i) => i.memberId === memberId),
  };
}

const chipClass = 'inline-flex min-h-8 max-w-full items-center gap-2 rounded-small px-3 py-1 text-label-large';

/**
 * "Role and access" of the person page, only for whoever may read accounts:
 * the state of the access as a chip; with an account its roles with where
 * they come from, giving and taking them, and under "More actions" locking
 * and deleting; without one the invitation. After it, with core.roles.read,
 * "What may <name> do?". Every check stays in the core; this only hides.
 */
export function PersonAccess({
  member,
  name,
  onAccount,
  onNoAccess,
}: {
  member: Member;
  /** The name of the person, for the texts. */
  name: string;
  /** Whether the member has an account; undefined while loading, false when hidden or failed. */
  onAccount: (has: boolean | undefined) => void;
  /** Whether it is known that the member has no account (false while loading, hidden or failed). */
  onNoAccess?: (none: boolean) => void;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const [access, setAccess] = useState<Access>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  // The assistant changes roles, groups and the invitation in one go; leaving people get no new role.
  const changePath = grantsHave(useGrants(), RIGHT_ROLES_WRITE) && member.status !== 'left' ? personChangePath(member.id) : null;

  const failed = useCallback(
    (err: unknown): Access => {
      const problem = handleError(err);
      // Without the right (or on a core without the account API) the section stays away.
      return problem === 'error' || problem === 'invalid' ? { state: 'error' } : { state: 'hidden' };
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setAccess({ state: 'loading' });
    loadAccess(member.id, controller.signal).then(
      (a) => !controller.signal.aborted && setAccess(a),
      (err: unknown) => !controller.signal.aborted && setAccess(failed(err)),
    );
    return () => controller.abort();
  }, [member.id, attempt, failed]);

  const reload = useCallback(async () => {
    try {
      setAccess(await loadAccess(member.id));
    } catch (err) {
      setAccess(failed(err));
    }
  }, [member.id, failed]);

  // The leaving section words its question by whether there is an account.
  const has = access.state === 'loading' ? undefined : access.state === 'ready' && access.account !== undefined;
  useEffect(() => onAccount(has), [has, onAccount]);
  const none = access.state === 'ready' && access.account === undefined;
  useEffect(() => onNoAccess?.(none), [none, onNoAccess]);

  if (access.state === 'hidden') return null;
  if (access.state === 'ready' && access.account) {
    const account = access.account;
    return (
      <AccountAccess
        key={account.id}
        account={account}
        accounts={access.accounts}
        name={name}
        heading={heading}
        changePath={changePath}
        onUpdated={(a) => setAccess((s) => (s.state === 'ready' ? { ...s, account: a, accounts: s.accounts.map((x) => (x.id === a.id ? a : x)) } : s))}
        onDeleted={() => void reload()}
        onStale={() => void reload()}
      />
    );
  }
  return (
    <Frame heading={heading} changePath={access.state === 'ready' ? changePath : null}>
      {access.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('accounts.access.loading')}
        </p>
      )}
      {access.state === 'error' && <LoadError onRetry={() => setAttempt((n) => n + 1)} />}
      {access.state === 'ready' && (
        <InviteAccess member={member} invite={access.invite} onChange={(invite) => setAccess((s) => (s.state === 'ready' ? { ...s, invite } : s))} onStale={() => void reload()} />
      )}
    </Frame>
  );
}

function LoadError({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="alert" className="text-body-medium">
        {t('accounts.access.error')}
      </p>
      <Button variant="outline" onClick={onRetry}>
        {t('members.list.retry')}
      </Button>
    </div>
  );
}

/** The section around the content, with its heading and the help. */
function Frame({ heading, changePath, children }: { heading: RefObject<HTMLHeadingElement | null>; changePath: string | null; children: ReactNode }) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-person-access="">
      <h2 ref={heading} id={titleId} tabIndex={-1} className="text-title-large focus:outline-hidden">
        {t('people.access.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('people.access.meaning')}</p>
      {children}
      {changePath && (
        <Button asChild variant="outline" className="self-start">
          <Link to={changePath} data-person-change="">
            <Pencil aria-hidden="true" />
            {t('personChange.open')}
          </Link>
        </Button>
      )}
      <HelpLink href={helpHref('personenseite', 'funktion-und-zugang')}>{t('people.access.help')}</HelpLink>
    </section>
  );
}

function StateChip({ children, tone = 'neutral' }: { children: ReactNode; tone?: 'neutral' | 'good' | 'bad' }) {
  return (
    <p
      data-access-state=""
      className={cn(
        chipClass,
        'self-start',
        tone === 'good' && 'bg-secondary-container text-on-secondary-container',
        tone === 'bad' && 'bg-error-container text-on-error-container',
        tone === 'neutral' && 'bg-surface-container-highest text-on-surface-variant',
      )}
    >
      {children}
    </p>
  );
}

/** "More actions", closed at first. */
function MoreActions({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <details className="flex flex-col gap-2 text-body-medium" data-more-actions="">
      <summary className={summaryClass}>{t('people.access.more')}</summary>
      <div className="flex flex-col gap-2 pt-1">{children}</div>
    </details>
  );
}

/**
 * "Gets with the account: Kassenwart (only Fußball)" for an invitation
 * that gives roles; with names only with the right to see roles, else the
 * number. '' without roles.
 */
function useInviteRolesText(invite: Invite | undefined): string {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  const mayRead = grantsHave(grants, RIGHT_ROLES_READ);
  const roles = invite?.roles ?? [];
  const wanted = roles.length > 0 && mayRead;
  const [names, setNames] = useState<{ roles: Map<string, string>; departments: Map<string, string> } | null>(null);

  useEffect(() => {
    if (!wanted) return;
    const controller = new AbortController();
    Promise.all([listRoles(controller.signal), listDepartments(controller.signal).catch(() => [])]).then(
      ([rs, ds]) => {
        if (controller.signal.aborted) return;
        const tree = flatten(buildTree(ds, i18n.language));
        setNames({ roles: new Map(rs.map((r) => [r.id, r.name])), departments: new Map(tree.map((n) => [n.department.id, pathText(n.path)])) });
      },
      () => undefined,
    );
    return () => controller.abort();
  }, [wanted, i18n.language]);

  if (roles.length === 0) return '';
  if (!names) return t('people.access.inviteRolesCount', { count: roles.length });
  const list = roles.map((r) => {
    const role = names.roles.get(r.role) ?? t('people.access.inviteRoleGone');
    return r.department ? t('personWizard.check.roleScoped', { role, department: names.departments.get(r.department) ?? '' }) : role;
  });
  return t('people.access.inviteRoles', { roles: list.join(', ') });
}

/** Without an account: the open invitation or the button to invite. */
function InviteAccess({
  member,
  invite,
  onChange,
  onStale,
}: {
  member: Member;
  invite: Invite | undefined;
  onChange: (invite: Invite | undefined) => void;
  onStale: () => void;
}) {
  const { t, i18n } = useTranslation();
  const { auth } = useAuth();
  const handleError = useApiError();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const grants = useGrants();
  const [inviteStep, setInviteStep] = useState<InviteStep | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const left = member.status === 'left';
  const rolesText = useInviteRolesText(invite);
  const dropsId = useId();
  // A new link keeps the roles of the open invitation, if the account may give roles.
  const keepRoles = invite && grantsHave(grants, RIGHT_ROLES_WRITE) ? invite.roles : [];
  const dropsRoles = !!invite && invite.roles.length > 0 && keepRoles.length === 0;

  function errorText(err: unknown): string {
    if (err instanceof ApiError) {
      if (err.status === 401) {
        handleError(err);
        return '';
      }
      if (err.status === 403) return t('accounts.error.forbidden');
      if (err.code === 'member_left') return t('accounts.error.memberLeft');
      if (err.code === 'has_account') return t('accounts.error.hasAccount');
      if (err.code === 'invalid' || err.code === 'not_found') return t('accounts.error.gone');
    }
    return t(`auth.error.${errorKind(err)}`);
  }

  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await action();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      setError(errorText(err));
      if (err instanceof ApiError && (err.status === 404 || err.status === 409)) onStale();
    } finally {
      setBusy(false);
    }
  }

  // Without a mailbox or an address the link is created at once; else the
  // dialog first asks whether it goes by mail.
  const create = () =>
    run(async () => {
      let mail: InviteMailStatus | null = null;
      try {
        mail = await inviteMailStatus(member.id);
      } catch {
        // An older core or a failed query: no offer, the link as before.
      }
      if (mail?.available) {
        setInviteStep({ step: 'ask', addressFromScope: mail.addressFromScope });
        return;
      }
      const created = await withReauth(() => createInvite(member.id, undefined, keepRoles));
      setInviteStep({ step: 'issued', invite: created, reason: mail?.reason ?? null });
      onChange(created);
    });

  const send = (sendMail: boolean) =>
    run(async () => {
      try {
        const created = await withReauth(() => createInvite(member.id, sendMail ? { lang: i18n.language } : undefined, keepRoles));
        setInviteStep({ step: 'issued', invite: created });
        onChange(created);
      } catch (err) {
        // The error shows in the section; a cancelled confirmation keeps the question open.
        if (!(err instanceof ReauthCancelled)) setInviteStep(null);
        throw err;
      }
    });

  const revoke = (id: string) =>
    run(async () => {
      await revokeInvite(id);
      onChange(undefined);
      setStatus(t('accounts.notice.revoked'));
    });

  return (
    <>
      {invite ? (
        <>
          <StateChip>{t('people.access.state.invited', { date: formatDateTime(invite.expiresAt, i18n.language) })}</StateChip>
          {rolesText && (
            <p className="text-body-medium wrap-anywhere" data-invite-roles="">
              {rolesText}
            </p>
          )}
        </>
      ) : (
        <StateChip>{t('people.access.state.none')}</StateChip>
      )}
      {left && !invite ? (
        <p className="text-body-medium text-on-surface-variant">{t('accounts.access.leftHint')}</p>
      ) : (
        <p role="note" className="rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container" data-roles-need-access="">
          {t('people.access.rolesNeedAccess')}
        </p>
      )}
      {!invite && !left && (
        <>
          <Description className="text-body-medium text-on-surface-variant">{t('accounts.access.intro')}</Description>
          <Hint name="accounts.invite">
            <Button className="self-start" aria-disabled={busy || undefined} onClick={() => void create()}>
              <Send aria-hidden="true" />
              {t('accounts.access.invite')}
            </Button>
          </Hint>
        </>
      )}
      {invite && (
        <MoreActions>
          <div className="flex flex-wrap gap-2">
            {!left && (
              <Hint name="accounts.newLink">
                <Button variant="outline" aria-disabled={busy || undefined} aria-describedby={dropsRoles ? dropsId : undefined} onClick={() => void create()}>
                  <Send aria-hidden="true" />
                  {t('accounts.access.newLink')}
                </Button>
              </Hint>
            )}
            {!left && dropsRoles && (
              <p id={dropsId} className="text-body-small text-on-surface-variant" data-new-link-drops-roles="">
                {t('people.access.newLinkDropsRoles')}
              </p>
            )}
            <Hint name="accounts.revoke">
              <Button variant="ghost" aria-disabled={busy || undefined} onClick={() => void revoke(invite.id)}>
                <Link2Off aria-hidden="true" />
                {t('accounts.access.revoke')}
              </Button>
            </Hint>
          </div>
        </MoreActions>
      )}
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <InviteDialog
        state={inviteStep}
        busy={busy}
        canSetupMail={grantsHave(grants, RIGHT_CLUB_WRITE)}
        onCreate={(sendMail) => void send(sendMail)}
        onClose={() => setInviteStep(null)}
      />
      {dialog}
    </>
  );
}

/** Links in a chip: a 48 px target that reaches past the chip, which stays small. */
const chipLinkClass = '-my-2 inline-flex min-h-12 items-center wrap-anywhere';

const unassignClass =
  '-my-3 -mr-2 inline-flex size-12 shrink-0 items-center justify-center rounded-full focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/**
 * With an account: its state, its roles with their origins and, with
 * core.roles.write on a computer, giving and taking them; locking and
 * deleting under "More actions". Then "What may <name> do?".
 */
function AccountAccess({
  account,
  accounts,
  name,
  heading,
  changePath,
  onUpdated,
  onDeleted,
  onStale,
}: {
  account: AdminAccount;
  accounts: AdminAccount[];
  name: string;
  heading: RefObject<HTMLHeadingElement | null>;
  changePath: string | null;
  onUpdated: (account: AdminAccount) => void;
  onDeleted: () => void;
  onStale: () => void;
}) {
  const { t, i18n } = useTranslation();
  const baseId = useId();
  const roles = useRoleAssignments(onStale, { principal: account.id, enabled: grantsHave(useGrants(), RIGHT_ROLES_READ) });
  const actions = useAccountActions({ accounts, roles, onUpdated, onDeleted, onStale, heading });
  // On a phone the roles stay readable, without the buttons to change them.
  const desktop = useDesktopOnly('accounts');
  const { view, grants, busy, canReadGroups, register, rememberOrigins, departmentName } = roles;
  const canWrite = roles.canWrite && !desktop.blocked;
  const shownActions = desktop.blocked ? { ...actions, enabled: false } : actions;
  const disabled = account.status === 'disabled';
  const editable = canWrite && !disabled;
  const ref = useCallback((el: HTMLElement | null) => register(account.id, el), [register, account.id]);

  // Group names, only with core.groups.read; in the state of the page only.
  const [groupNames, setGroupNames] = useState<Map<string, string> | null>(null);
  useEffect(() => {
    if (!canReadGroups) return;
    const controller = new AbortController();
    listGroups(controller.signal).then(
      (gs) => !controller.signal.aborted && setGroupNames(new Map(gs.map((g) => [g.id, g.name]))),
      () => undefined,
    );
    return () => controller.abort();
  }, [canReadGroups]);

  const person = view.state === 'ready' ? view.person : undefined;
  useEffect(() => {
    if (person) rememberOrigins(account.id, { roles: person.roles, groups: groupNames });
  }, [person, groupNames, rememberOrigins, account.id]);

  const byId = useMemo(() => new Map(view.state === 'ready' ? view.roles.map((r) => [r.id, r]) : []), [view]);
  const scoped = useMemo(
    () =>
      (person?.scoped ?? [])
        .map((a) => ({ role: byId.get(a.role), department: a.department }))
        .filter((a): a is { role: Role; department: string } => a.role !== undefined),
    [person, byId],
  );

  const date = (iso: string) => formatDateTime(iso, i18n.language);
  const stateChip = disabled ? (
    <StateChip tone="bad">{account.disabledAt ? t('people.access.state.locked', { date: date(account.disabledAt) }) : t('people.access.state.lockedNoDate')}</StateChip>
  ) : (
    <StateChip tone="good">{t('people.access.state.yes')}</StateChip>
  );

  const heldRoles = person?.roles ?? [];
  const reasons =
    editable && grants
      ? [...new Set([...heldRoles.filter((r) => r.direct), ...scoped.map((a) => a.role)].map((r) => reasonFor(grants, r)).filter((r): r is NonNullable<typeof r> => r !== null))]
      : [];
  const reasonId = (r: string) => `${baseId}-${r}`;
  const directIds = heldRoles.filter((r) => r.direct).map((r) => r.id);
  const assignable = view.state === 'ready' && view.roles.some((r) => !directIds.includes(r.id));
  const leavingOn = disabled ? null : account.memberLeftOn;
  const leavingId = `${baseId}-leaving`;
  // Roles for a department end with leaving; the core no longer counts them.
  const left = hasLeft(account.memberLeftOn, today());

  function unassignButton(role: Role, label: string, department?: string) {
    if (!editable || !grants) return null;
    const reason = reasonFor(grants, role);
    return (
      <Hint name="roles.unassign" blocked={reason && t(`roles.reason.${reason}`)}>
        <button
          type="button"
          aria-label={t('roles.account.unassignLabel', { role: label, name })}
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
    );
  }

  const roleLink = (role: Role) => (
    <Link to={roleEditPath(role.id)} className={cn(textLinkClass, chipLinkClass, 'text-label-large')}>
      {role.name}
    </Link>
  );

  return (
    <>
      <Frame heading={heading} changePath={changePath}>
        {stateChip}
        {roles.output}
        {view.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('people.access.rolesLoading')}
          </p>
        )}
        {view.state === 'ready' && grants && (
          <div ref={ref} tabIndex={-1} role="group" aria-labelledby={`${baseId}-label`} className="flex flex-col gap-2 focus:outline-hidden" data-person-roles="">
            <p id={`${baseId}-label`} className="text-label-large text-on-surface-variant">
              {t('people.access.roles')}
            </p>
            {heldRoles.length === 0 && scoped.length === 0 ? (
              <p className="text-body-medium">{t('people.access.noRoles')}</p>
            ) : (
              <ul className="flex flex-wrap gap-2">
                {heldRoles.map((role) => (
                  <li
                    key={role.id}
                    data-person-role={role.id}
                    className={cn(chipClass, 'flex-wrap border border-outline-variant bg-surface-container-low text-on-surface-variant')}
                  >
                    {roleLink(role)}
                    {role.direct && <span data-origin="direct" className="wrap-anywhere">{t('roles.origins.direct')}</span>}
                    {groupNames
                      ? role.groupIds.map((id) => {
                          const group = groupNames.get(id);
                          return (
                            <span key={id} data-origin={`group:${id}`} className="min-w-0 wrap-anywhere">
                              {group ? (
                                <Trans
                                  i18nKey="roles.origins.viaGroup"
                                  values={{ group }}
                                  components={{ a: <Link to={`${GROUPS_PATH}/${encodeURIComponent(id)}`} className={cn(textLinkClass, chipLinkClass)} /> }}
                                />
                              ) : (
                                t('roles.origins.viaHidden', { count: 1 })
                              )}
                            </span>
                          );
                        })
                      : role.groupIds.length > 0 && <span data-origin="groups" className="wrap-anywhere">{t('roles.origins.viaHidden', { count: role.groupIds.length })}</span>}
                    {role.direct && unassignButton(role, role.name)}
                  </li>
                ))}
                {scoped.map(({ role, department }) => {
                  const where = departmentName(department);
                  return (
                    <li
                      key={`${role.id}/${department}`}
                      data-person-role={role.id}
                      data-scoped={department}
                      className={cn(chipClass, 'flex-wrap border border-outline-variant bg-surface-container-low text-on-surface-variant')}
                    >
                      {roleLink(role)}
                      <span data-origin="scoped" className="wrap-anywhere">
                        {t('people.access.onlyFor', { department: where })}
                      </span>
                      {left && (
                        <span data-origin="left" className="wrap-anywhere">
                          {t('people.access.leftScoped')}
                        </span>
                      )}
                      {unassignButton(role, t('roles.account.scopedName', { role: role.name, department: where }), department)}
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
            {roles.canWrite && disabled && <p className="text-body-small text-on-surface-variant">{t('roles.account.disabled')}</p>}
            {editable && assignable && (
              <BlockedHint reason={leavingOn && t('roles.account.leaving', { date: formatDate(leavingOn, i18n.language) })}>
                <Button
                  variant="outline"
                  className={cn('self-start', leavingOn && 'opacity-38')}
                  aria-disabled={busy || leavingOn !== null || undefined}
                  aria-describedby={leavingOn ? leavingId : undefined}
                  onClick={() => {
                    if (!busy && !leavingOn) roles.requestAssign(account);
                  }}
                >
                  <Plus aria-hidden="true" />
                  {t('people.access.assign')}
                </Button>
              </BlockedHint>
            )}
            {editable && assignable && leavingOn && (
              <p id={leavingId} className="text-body-small text-on-surface-variant">
                {t('roles.account.leaving', { date: formatDate(leavingOn, i18n.language) })}
              </p>
            )}
          </div>
        )}
        {(roles.canWrite || actions.enabled) && desktop.line}
        {(shownActions.enabled || shownActions.report) && (
          <MoreActions>
            <AccountActionButtons account={account} actions={shownActions} />
          </MoreActions>
        )}
        {actions.output}
      </Frame>
      {person && (
        <PersonRights
          name={name}
          principal={account.id}
          person={person}
          locked={disabled}
          left={left}
          scoped={scoped.map(({ role, department }) => ({ role, department: departmentName(department) }))}
          groupName={(id) => groupNames?.get(id) ?? null}
          mayReadGroups={canReadGroups}
        />
      )}
    </>
  );
}
