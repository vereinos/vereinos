import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, Circle, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useDesktopOnly } from '@/components/desktop-only';
import { HelpLink } from '@/components/help-link';
import { IssuedInvitePanel } from '@/components/invite-dialog';
import { PageHeading } from '@/components/page-heading';
import { noteClass } from '@/components/person-wizard/card';
import { StepAccess, type MailBlock } from '@/components/person-wizard/step-access';
import { StepCompare, type CompareRow } from '@/components/person-wizard/step-compare';
import { StepRoles, useCardName } from '@/components/person-wizard/step-roles';
import { GroupChoice } from '@/components/person-wizard/step-where';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { createInvite, inviteMailStatus, listAccounts, listInvites, type IssuedInvite } from '@/lib/accounts';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import { buildTree, flatten, listDepartments, listMemberships, pathText, type TreeNode } from '@/lib/departments';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { addGroupMember, getGroup, listGroups, listMemberGroups, removeGroupMember, RIGHT_GROUPS_READ, RIGHT_GROUPS_WRITE, useGroupErrorText, type Group } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { getMember, MEMBERS_PATH, type Member } from '@/lib/members';
import {
  changeNeedsConfirmation,
  changeTaskKey,
  clearChangeDraft,
  compareEntries,
  diff,
  inviteRolesOf,
  issuesInvite,
  newChangeDraft,
  ownLoss,
  planChange,
  readChangeDraft,
  rebaseDraft,
  retryPlan,
  roleKey,
  rolesAfter,
  writeChangeDraft,
  type ChangeDraft,
  type ChangeTask,
  type CompareEntry,
  type Current,
  type Wanted,
} from '@/lib/person-change';
import { personRights, type ScopedRole } from '@/lib/person-rights';
import { handlesMoney, roleCards, runTasks, STEP_COUNT, STEP_KEYS, type RoleChoice } from '@/lib/person-wizard';
import { reloadPage } from '@/lib/reload';
import { makeRightSentences } from '@/lib/right-sentences';
import { applyRoleTemplate, listRoleTemplates, type RoleTemplate } from '@/lib/role-templates';
import {
  ADMIN_ROLE,
  assignRole,
  assignScoped,
  listRightGroups,
  listRoles,
  personRoles,
  principalsOf,
  RIGHT_ROLES_READ,
  RIGHT_ROLES_WRITE,
  scopeRuleText,
  unassignRole,
  unassignScoped,
  type HeldRole,
  type RightGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { Description } from '@/components/description';

const RIGHT_ACCOUNTS_INVITE = 'core.accounts.invite';
/** Changing starts at step 2: who the person is, is known. */
const FIRST_STEP = STEP_KEYS.indexOf('where');

const optional = <T,>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

/** The state of the person as the core says it today; also read again before a retry. */
async function fetchCurrent(memberId: string, rolesRead: boolean, signal?: AbortSignal): Promise<{ current: Current; ruleGroupIds: string[]; activeAccounts: string[] }> {
  const [accounts, invites, groups] = await Promise.all([listAccounts(signal), listInvites(signal), optional(listMemberGroups(memberId, signal))]);
  const account = accounts.find((a) => a.memberId === memberId);
  const invite = invites.find((i) => i.memberId === memberId) ?? null;
  let roles: RoleChoice[] = [];
  if (account && rolesRead) {
    const held = await personRoles(account.id, signal);
    roles = [...held.roles.filter((r) => r.direct).map((r) => ({ role: r.id })), ...held.scoped.map((s) => ({ role: s.role, department: s.department }))];
  } else if (!account && invite) roles = invite.roles.map((r) => (r.department ? { role: r.role, department: r.department } : { role: r.role }));
  return {
    current: {
      state: account ? (account.status === 'disabled' ? 'locked' : 'account') : invite ? 'invited' : 'none',
      accountId: account?.id ?? null,
      invite: account ? null : invite,
      groupIds: (groups ?? []).filter((g) => g.kind === 'manual').map((g) => g.id),
      roles,
    },
    ruleGroupIds: (groups ?? []).filter((g) => g.kind === 'rule').map((g) => g.id),
    activeAccounts: accounts.filter((a) => a.status === 'active').map((a) => a.id),
  };
}

interface Loaded {
  member: Member;
  current: Current;
  /** Rule groups the member is in: their roles come along whatever the assistant does. */
  ruleGroupIds: string[];
  /** The account is the only active one with administration. */
  lastAdmin: boolean;
  tree: TreeNode[];
  /** Departments the member is in today. */
  departmentIds: string[];
  /** Groups kept by hand; null without core.groups.write. */
  groups: Group[] | null;
  /** Group names, of every group the page knows. */
  groupNames: Map<string, string>;
  groupRoleIds: Map<string, string[]>;
  roles: Role[];
  templates: RoleTemplate[];
  /** The roles or the templates could not be loaded: step 3 may lack cards. */
  rolesFailed: boolean;
  catalog: RightGroup[] | null;
}

type Failure = { task: ChangeTask; text: string };

/**
 * The assistant "Funktion und Zugang ändern" (docs/hilfe/de/person-einrichten.md#aendern):
 * the steps of "Person einrichten" from step 2 for a person who exists,
 * prefilled with what she has today, and "Vorher / Nachher" in step 5.
 * One confirmation, then only the difference: groups, roles, invitation.
 * A retry reads the state again and writes what is still missing of the
 * confirmed plan; if someone else changed the person so that more would be
 * written, step 5 shows the new state for a new confirmation. The core
 * checks every write; this page only explains.
 */
export function PersonChangePage() {
  const { id = '' } = useParams();
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const grantsState = useGrants();
  const grants = grantsState.state === 'ready' ? grantsState.grants : null;
  const { auth } = useAuth();
  const me = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, confirm, dialog } = useReauth(totp, t('personChange.confirmDetail'));
  const handleError = useApiError();
  const groupErrorText = useGroupErrorText();
  const cardName = useCardName();
  const rolesWrite = grantsHave(grantsState, RIGHT_ROLES_WRITE);
  const rolesRead = grantsHave(grantsState, RIGHT_ROLES_READ);
  const groupsWrite = grantsHave(grantsState, RIGHT_GROUPS_WRITE);
  const groupsRead = grantsHave(grantsState, RIGHT_GROUPS_READ) || groupsWrite;
  const mayInvite = grantsHave(grantsState, RIGHT_ACCOUNTS_INVITE);
  const desk = useDesktopOnly('roles');
  const personPath = `${MEMBERS_PATH}/${encodeURIComponent(id)}`;

  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [draft, setDraft] = useState<ChangeDraft | null>(null);
  const draftRef = useRef(draft);
  draftRef.current = draft;
  const update = useCallback((patch: Partial<ChangeDraft>) => setDraft((d) => (d ? { ...d, ...patch } : d)), []);
  const [stepError, setStepError] = useState('');
  /** The state changed since the draft was kept or the plan was shown. */
  const [changedMeanwhile, setChangedMeanwhile] = useState(false);
  const [mailBlock, setMailBlock] = useState<MailBlock>('loading');
  const [ownConfirmed, setOwnConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<Set<string>>(new Set());
  const [shown, setShown] = useState<ChangeTask[]>([]);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [issued, setIssued] = useState<IssuedInvite | null>(null);
  const [finished, setFinished] = useState(false);
  const confirmed = useRef(false);
  const failureRef = useRef<HTMLDivElement>(null);
  const [focusFailure, setFocusFailure] = useState(0);
  useEffect(() => {
    if (focusFailure > 0) failureRef.current?.focus();
  }, [focusFailure]);
  const hintId = useId();

  useEffect(() => {
    if (grantsState.state !== 'ready' || !id) return;
    const controller = new AbortController();
    const signal = controller.signal;
    setLoaded(null);
    setLoadError(false);
    (async () => {
      const [member, state, departments, memberships, groups, roles, templates, catalog, admins] = await Promise.all([
        getMember(id, signal),
        fetchCurrent(id, rolesRead, signal),
        optional(listDepartments(signal)),
        optional(listMemberships(id, signal)),
        groupsWrite ? optional(listGroups(signal)) : Promise.resolve(null),
        rolesRead ? optional(listRoles(signal)) : Promise.resolve(null),
        rolesWrite ? optional(listRoleTemplates(signal)) : Promise.resolve(null),
        rolesRead ? optional(listRightGroups(signal)) : Promise.resolve(null),
        rolesRead ? optional(principalsOf(ADMIN_ROLE, signal)) : Promise.resolve(null),
      ]);
      const manual = groups?.filter((g) => g.kind === 'manual') ?? null;
      // The roles of every group that matters here: those to choose and those the member is in.
      const groupIds = [...new Set([...(manual ?? []).map((g) => g.id), ...state.current.groupIds, ...state.ruleGroupIds])];
      const groupRoleIds = new Map<string, string[]>();
      const groupNames = new Map<string, string>((groups ?? []).map((g) => [g.id, g.name]));
      if (rolesRead && groupsRead) {
        const details = await Promise.all(groupIds.map((g) => optional(getGroup(g, signal))));
        for (const d of details) {
          if (!d) continue;
          groupRoleIds.set(d.id, d.roleIds);
          groupNames.set(d.id, d.name);
        }
      }
      if (signal.aborted) return;
      const { current } = state;
      const holdsAdmin = current.roles.some((r) => r.role === ADMIN_ROLE && !r.department);
      const activeAdmins = (admins ?? []).filter((p) => state.activeAccounts.includes(p));
      setLoaded({
        member,
        current,
        ruleGroupIds: state.ruleGroupIds,
        lastAdmin: current.state === 'account' && holdsAdmin && activeAdmins.length === 1 && activeAdmins[0] === current.accountId,
        tree: departments ? flatten(buildTree(departments, i18n.language)) : [],
        departmentIds: (memberships ?? []).filter((m) => m.status === 'current').map((m) => m.departmentId),
        groups: manual,
        groupNames,
        groupRoleIds,
        roles: roles ?? [],
        templates: templates ?? [],
        rolesFailed: (rolesRead && !roles) || (rolesWrite && !templates),
        catalog,
      });
      const stored = readChangeDraft(id, STEP_COUNT);
      if (stored && stored.step >= FIRST_STEP) {
        // A kept draft goes onto today's state: what others changed meanwhile is not undone.
        const rebased = rebaseDraft(stored, current);
        setDraft(rebased.draft);
        setChangedMeanwhile(rebased.changed);
      } else {
        setDraft(newChangeDraft(id, current, FIRST_STEP));
        setChangedMeanwhile(false);
      }
    })().catch((err: unknown) => {
      if (signal.aborted) return;
      handleError(err);
      setLoadError(true);
    });
    return () => controller.abort();
    // Loaded once per member, account and language.
  }, [grantsState.state, id, rolesRead, rolesWrite, groupsWrite, groupsRead, i18n.language, attempt, handleError]);

  const current = loaded?.current ?? null;
  const rolesAllowed = rolesWrite && !desk.blocked && current !== null && current.state !== 'locked' && (current.state === 'account' || mayInvite);
  const want: Wanted | null = draft ? { groupIds: draft.groupIds, roles: draft.roles, access: draft.access, rolesAllowed } : null;
  const invites = !!current && !!want && issuesInvite(current, want);
  // Ways to give the invitation: the person has no access, or roles of an open one change.
  const asksAccess = !!current && mayInvite && (current.state === 'none' || (current.state === 'invited' && invites));

  useEffect(() => {
    if (!asksAccess || !id) return;
    const controller = new AbortController();
    inviteMailStatus(id, controller.signal).then(
      (s) => !controller.signal.aborted && setMailBlock(s.available ? null : (s.reason ?? 'not_configured')),
      () => !controller.signal.aborted && setMailBlock('unknown'),
    );
    return () => controller.abort();
  }, [asksAccess, id]);
  useEffect(() => {
    if (mailBlock !== null && mailBlock !== 'loading' && draft?.access === 'mail') update({ access: null });
  }, [mailBlock, draft?.access, update]);

  const cards = useMemo(() => {
    if (!loaded || !grants) return [];
    const scopedHeld = new Set(loaded.current.roles.filter((r) => r.department).map((r) => r.role));
    return roleCards(loaded.templates, loaded.roles, grants, loaded.tree.length > 0, i18n.language).map((c) => (scopedHeld.has(c.id) ? { ...c, scoped: true } : c));
  }, [loaded, grants, i18n.language]);
  const toCreate = useMemo(
    () => new Set(cards.filter((c) => c.template?.state === 'create' && !loaded?.roles.some((r) => r.id === c.id)).map((c) => c.id)),
    [cards, loaded],
  );
  const roleById = useMemo(() => {
    const out = new Map<string, Role>();
    for (const r of loaded?.roles ?? []) out.set(r.id, r);
    for (const c of cards) if (!out.has(c.id)) out.set(c.id, { id: c.id, name: cardName(c), builtin: false, rights: c.rights });
    return out;
  }, [loaded, cards, cardName]);
  const sentences = useMemo(() => (loaded?.catalog ? makeRightSentences(loaded.catalog, t, i18n.language) : null), [loaded, t, i18n.language]);
  const departmentName = (dep: string) => {
    const node = loaded?.tree.find((n) => n.department.id === dep);
    return node ? pathText(node.path) : t('roles.account.departmentHidden');
  };
  const roleName = (r: RoleChoice) => {
    const n = roleById.get(r.role)?.name ?? t('people.access.inviteRoleGone');
    return r.department ? t('personWizard.check.roleScoped', { role: n, department: departmentName(r.department) }) : n;
  };
  const groupName = (gid: string) => loaded?.groupNames.get(gid) ?? t('roles.origins.viaHidden', { count: 1 });

  if (loadError) {
    return (
      <div className="flex max-w-2xl flex-col gap-4">
        <PageHeading>{t('personChange.title')}</PageHeading>
        <p role="alert" className="text-body-large">
          {t('personChange.loadError')}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
          <Button asChild variant="outline">
            <Link to={personPath}>{t('personChange.toPerson')}</Link>
          </Button>
        </div>
      </div>
    );
  }
  if (!loaded || !draft || !current || !want) {
    return (
      <div className="flex max-w-2xl flex-col gap-4">
        <PageHeading>{t('personChange.title')}</PageHeading>
        <p role="status" className="text-body-large">
          {t('admin.loading')}
        </p>
      </div>
    );
  }

  // Roles held today that stay as they are: the last administration, roles the account may not take, and roles given more than once.
  const fixed = new Map<string, string>();
  const count = new Map<string, number>();
  for (const r of current.roles) count.set(r.role, (count.get(r.role) ?? 0) + 1);
  for (const [rid, n] of count) {
    const reason = cards.find((c) => c.id === rid)?.reason;
    if (rid === ADMIN_ROLE && loaded.lastAdmin) fixed.set(rid, t('personChange.roles.lastAdmin'));
    else if (reason === 'onlyAdmin' || reason === 'missingRights') fixed.set(rid, t(`roles.reason.${reason}`));
    else if (n > 1) fixed.set(rid, t('personChange.roles.several', { list: current.roles.filter((r) => r.role === rid).map(roleName).join(', ') }));
  }
  const fixedChoices = current.roles.filter((r) => fixed.has(r.role));
  // Groups the person is in after the change; their roles come along.
  const groupsAfter = [...draft.groupIds, ...loaded.ruleGroupIds];
  const via = new Map<string, string[]>();
  for (const gid of groupsAfter) for (const rid of loaded.groupRoleIds.get(gid) ?? []) via.set(rid, [...(via.get(rid) ?? []), gid]);
  const viaText = new Map([...via].map(([rid, gids]) => [rid, t('personChange.roles.via', { groups: gids.map(groupName).join(', ') })]));

  const name = `${loaded.member.givenName} ${loaded.member.familyName}`.trim();
  const step = draft.step;
  const key = STEP_KEYS[step]!;
  const own = !!me && current.accountId === me;
  const tasks = planChange(current, want, toCreate, own);
  const after = rolesAfter(current, want);
  const afterKeys = new Set([...after.map(roleKey), ...via.keys()]);
  const lost = ownLoss(current, tasks, me, afterKeys, loaded.groupRoleIds);
  const unchanged = tasks.length === 0;
  const blockedByOwn = lost.length > 0 && !ownConfirmed;
  const confirmFirst = !confirmed.current && changeNeedsConfirmation(tasks);
  const waitsForChoice = key === 'access' && asksAccess && draft.access === null;

  function goTo(next: number) {
    setStepError('');
    setFailure(null);
    update({ step: next });
  }

  function validate(): boolean {
    setStepError('');
    if (key === 'roles' && rolesAllowed && draft!.roles.some((r) => cards.find((c) => c.id === r.role)?.scoped && !r.department)) {
      setStepError(t('personWizard.roles.departmentMissing'));
      return false;
    }
    if (waitsForChoice) {
      setStepError(t('personWizard.access.choose'));
      document.querySelector<HTMLElement>('input[name="access"]:not(:disabled)')?.focus();
      return false;
    }
    return true;
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (key !== 'check') {
      if (validate()) goTo(step + 1);
      return;
    }
    if (asksAccess && draft!.access === null) {
      setStepError(t('members.form.checkFields'));
      update({ step: STEP_KEYS.indexOf('access') });
      return;
    }
    if (unchanged || blockedByOwn) return;
    void save();
  }

  function leave(later: boolean) {
    if (busy) return;
    if (later && draftRef.current) writeChangeDraft(draftRef.current);
    else clearChangeDraft();
    navigate(personPath);
  }

  /** The link to the person page keeps the draft, like "Später". */
  const keepDraft = () => {
    if (draftRef.current) writeChangeDraft(draftRef.current);
  };
  const personLink = (label: string) => (
    <Link to={personPath} onClick={keepDraft} className={textLinkClass} data-to-person="">
      {label}
    </Link>
  );

  function failText(task: ChangeTask, err: unknown): string {
    if (err instanceof ApiError && err.status === 401) {
      handleError(err);
      return '';
    }
    switch (task.kind) {
      case 'groupAdd':
      case 'groupRemove':
        return groupErrorText(err);
      case 'template':
        if (err instanceof ApiError && err.status === 403) return t('roles.templates.error.forbidden');
        if (err instanceof ApiError && err.status === 409) return t('roles.templates.error.changed');
        return t('roles.templates.error.other');
      case 'assign':
      case 'unassign':
        if (err instanceof ApiError) {
          if (err.status === 409 && err.code === 'last_admin') return t('personChange.error.lastAdmin');
          if (err.status === 400 && err.fields.principal === 'member_leaving') return t('roles.error.memberLeaving');
          if (err.status === 400 && err.code === 'not_scopable') return `${t('roles.error.notScopable', { role: roleById.get(task.role.role)?.name ?? '' })} ${scopeRuleText(t)}`;
          if (err.status === 400 && err.code === 'admin_not_allowed') return t('roles.error.adminNotAllowed');
          if (err.status === 400 && err.fields.department === 'unknown') return t('roles.error.departmentUnknown');
          if (err.status === 403) return t(task.role.department ? 'roles.error.forbiddenScoped' : 'roles.error.forbidden');
          if (err.status === 404) return t('roles.error.roleGone');
        }
        return t('roles.error.general');
      case 'invite':
        if (err instanceof ApiError) {
          if (err.status === 403) return t('personWizard.error.inviteForbidden');
          if (err.code === 'member_left') return t('accounts.error.memberLeft');
          if (err.code === 'has_account') return t('accounts.error.hasAccount');
          if (err.status === 400 && err.fields.roles) return t('personWizard.error.inviteRoles');
        }
        return t(`auth.error.${errorKind(err)}`);
    }
  }

  async function exec(task: ChangeTask, cur: Current, w: Wanted) {
    switch (task.kind) {
      case 'template': {
        const card = cards.find((c) => c.id === task.id);
        if (!card?.template) throw new ApiError(409, 'changed');
        try {
          await withReauth(() => applyRoleTemplate(card.template!, cardName(card)));
        } catch (err) {
          // Someone created the role meanwhile: giving it checks it.
          if (!(err instanceof ApiError && err.status === 409 && err.code === 'changed')) throw err;
        }
        return;
      }
      case 'groupAdd':
        await withReauth(() => addGroupMember(task.id, id));
        return;
      case 'groupRemove':
        await withReauth(() => removeGroupMember(task.id, id));
        return;
      case 'assign':
      case 'unassign': {
        const { role, department } = task.role;
        const principal = cur.accountId!;
        await withReauth(() =>
          department
            ? task.kind === 'assign'
              ? assignScoped(role, principal, department)
              : unassignScoped(role, principal, department)
            : task.kind === 'assign'
              ? assignRole(role, principal)
              : unassignRole(role, principal),
        );
        return;
      }
      case 'invite': {
        // The core replaces an open invitation of the member: the old link stops working.
        const invite = await withReauth(() => createInvite(id, w.access === 'mail' ? { lang: i18n.language } : undefined, inviteRolesOf(cur, w)));
        setIssued(invite);
        return;
      }
    }
  }

  async function save() {
    if (busy || !want || !draft) return;
    setBusy(true);
    setFailure(null);
    setStepError('');
    try {
      let cur = current!;
      let w = want;
      let plan = planChange(cur, w, toCreate, own);
      if (shown.length > 0) {
        // A retry reads the state again and writes only what is left of the confirmed plan.
        cur = (await fetchCurrent(id, rolesRead)).current;
        const rebased = rebaseDraft(draft, cur).draft;
        w = { ...want, groupIds: rebased.groupIds, roles: rebased.roles };
        setLoaded((l) => (l ? { ...l, current: cur } : l));
        setDraft(rebased);
        const rest = retryPlan(planChange(cur, w, toCreate, own), shown);
        if (!rest) {
          // Someone changed the person so that more would be written: show it again, confirm again.
          setShown([]);
          setDone(new Set());
          setOwnConfirmed(false);
          confirmed.current = false;
          setChangedMeanwhile(true);
          setStepError(t('personChange.check.changedMeanwhile'));
          return;
        }
        plan = rest;
      }
      const first = shown.length === 0 ? plan : shown;
      if (shown.length === 0) setShown(plan);
      if (!confirmed.current && changeNeedsConfirmation(plan)) {
        await confirm();
        confirmed.current = true;
      }
      const result = await runTasks(plan, new Set(), (task) => exec(task, cur, w), changeTaskKey);
      const planned = new Set(plan.map(changeTaskKey));
      // What the first plan wanted and is no longer missing is done, also when someone else did it.
      const now = new Set([...done, ...result.done, ...first.map(changeTaskKey).filter((k) => !planned.has(k))]);
      setDone(now);
      if (result.failed) {
        if (result.failed.error instanceof ReauthCancelled) return;
        setFailure({ task: result.failed.task, text: failText(result.failed.task, result.failed.error) });
        setFocusFailure((n) => n + 1);
        return;
      }
      clearChangeDraft();
      if (lost.length > 0) {
        // Own rights are fewer now: start over with what the core allows.
        navigate(personPath);
        reloadPage();
        return;
      }
      setFinished(true);
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      if (err instanceof ApiError && err.status === 401) handleError(err);
      else setStepError(t('personChange.error.reload'));
    } finally {
      setBusy(false);
    }
  }

  if (finished) {
    return (
      <div className="flex max-w-2xl flex-col gap-6" data-wizard-finished="">
        <PageHeading documentTitle={t('personChange.title')}>{t('personChange.done.title', { name })}</PageHeading>
        {issued && (
          <>
            <IssuedInvitePanel invite={issued} canSetupMail={grantsHave(grantsState, RIGHT_CLUB_WRITE)} />
            <p className="text-body-medium" data-link-once="">
              {t('personWizard.done.linkOnce')}
            </p>
          </>
        )}
        <Button asChild className={cn(wrapButtonClass, 'self-start')}>
          <Link to={personPath}>{t('personWizard.done.toPerson')}</Link>
        </Button>
      </div>
    );
  }

  const accessText = (state: Current['state'], newInvite: boolean): string => {
    if (newInvite) return t(draft.access === 'mail' ? 'personChange.access.state.newMail' : 'personChange.access.state.newLink');
    return t(`personChange.access.state.${state}`);
  };
  // Roles through groups: "Zeugwart (über Gruppe Übungsleiter)".
  const viaEntries = (groupIds: readonly string[]): CompareEntry[] =>
    groupIds.flatMap((gid) =>
      (loaded.groupRoleIds.get(gid) ?? []).map((rid) => ({
        key: `via:${rid}:${gid}`,
        text: t('personChange.compare.viaGroup', { role: roleById.get(rid)?.name ?? '', group: groupName(gid) }),
      })),
    );
  const roleEntries = (roles: readonly RoleChoice[]): CompareEntry[] => roles.map((r) => ({ key: roleKey(r), text: roleName(r) }));
  const groupEntries = (ids: readonly string[]): CompareEntry[] => ids.map((gid) => ({ key: gid, text: groupName(gid) }));

  const compareRows = (): CompareRow[] => {
    const rows: CompareRow[] = [];
    if (loaded.groups || current.groupIds.length > 0) {
      rows.push({ key: 'groups', label: t('personWizard.where.groups'), ...compareEntries(groupEntries(current.groupIds), groupEntries(draft.groupIds)) });
    }
    // Roles through groups count with an account; an invitation gives them once redeemed.
    const hasAccount = current.state === 'account' || current.state === 'locked';
    const before = [...roleEntries(current.roles), ...(hasAccount ? viaEntries([...current.groupIds, ...loaded.ruleGroupIds]) : [])];
    const afterEntries = [...roleEntries(after), ...(hasAccount || invites || current.state === 'invited' ? viaEntries(groupsAfter) : [])];
    rows.push({ key: 'roles', label: t('personWizard.check.roles'), ...compareEntries(before, afterEntries) });
    const access = compareEntries([{ key: current.state, text: accessText(current.state, false) }], [{ key: invites ? 'new' : current.state, text: accessText(current.state, invites) }]);
    rows.push({ key: 'access', label: t('personWizard.check.access'), ...access });
    return rows;
  };

  const rights = (() => {
    if (key !== 'check' || !loaded.catalog) return null;
    const held = new Map<string, HeldRole>();
    for (const r of after.filter((c) => !c.department)) {
      const role = roleById.get(r.role);
      if (role) held.set(role.id, { ...role, direct: true, groupIds: [] });
    }
    for (const gid of groupsAfter) {
      for (const rid of loaded.groupRoleIds.get(gid) ?? []) {
        const role = roleById.get(rid);
        if (!role) continue;
        const h = held.get(rid) ?? { ...role, direct: false, groupIds: [] };
        held.set(rid, { ...h, groupIds: [...h.groupIds, gid] });
      }
    }
    const scoped: ScopedRole[] = after
      .filter((c) => c.department)
      .flatMap((c) => {
        const role = roleById.get(c.role);
        return role ? [{ role, department: departmentName(c.department!) }] : [];
      });
    return personRights({ roles: [...held.values()], scoped, catalog: loaded.catalog, groupName: (gid) => loaded.groupNames.get(gid) ?? null });
  })();
  const addedRoles = diff(current.roles, after, roleKey).added;
  const money = handlesMoney(addedRoles.flatMap((r) => roleById.get(r.role)?.rights ?? []));
  const noAccessAfter = current.state === 'none' && !invites;
  const droppedNames = current.state === 'none' && draft.access === 'none' && rolesAllowed ? draft.roles.map(roleName).join(', ') : '';

  const taskLabel = (task: ChangeTask) => {
    switch (task.kind) {
      case 'template':
        return t('personWizard.task.template', { role: roleById.get(task.id)?.name ?? '' });
      case 'groupAdd':
        return t('personWizard.task.group', { group: groupName(task.id) });
      case 'groupRemove':
        return t('personChange.task.groupRemove', { group: groupName(task.id) });
      case 'assign':
        return t('personChange.task.assign', { role: roleName(task.role) });
      case 'unassign':
        return t('personChange.task.unassign', { role: roleName(task.role) });
      case 'invite':
        return t('personChange.task.invite');
    }
  };

  const departments = loaded.departmentIds.map(departmentName);
  const rolesNote =
    current.state === 'locked'
      ? t('personChange.roles.locked')
      : !rolesWrite
        ? t('personWizard.skipped.noRolesWrite')
        : current.state !== 'account' && !mayInvite
          ? t('personWizard.skipped.noInvite')
          : '';

  return (
    <form noValidate onSubmit={submit} className="flex max-w-2xl flex-col gap-6" data-person-change={key}>
      <header className="flex flex-col gap-2">
        <p className="text-label-large text-on-surface-variant" data-wizard-progress="">
          {t('personWizard.progress', { step: step + 1, total: STEP_COUNT })}
        </p>
        <progress aria-hidden="true" value={step + 1} max={STEP_COUNT} className="h-1 w-full accent-primary" />
        <p className="flex items-center gap-2 text-body-medium text-on-surface-variant" data-step-who-done="">
          <Check aria-hidden="true" className="size-4 shrink-0 text-primary" />
          <span className="wrap-anywhere">{t('personChange.whoDone', { name })}</span>
        </p>
        {/* The name stays out of the browser title and history. */}
        <PageHeading key={key} documentTitle={t('personChange.title')}>
          {t(`personWizard.${key}.title`)}
        </PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t(`personChange.${key}.intro`, { name })}</Description>
        <HelpLink href={helpHref('person-einrichten', 'aendern')}>{t('personChange.help')}</HelpLink>
        {changedMeanwhile && (
          <p role="note" className={noteClass} data-changed-meanwhile="">
            {t('personChange.changedMeanwhile')}
          </p>
        )}
      </header>

      {key === 'where' && (
        <div className="flex flex-col gap-6">
          <div className="flex flex-col gap-1" data-change-departments="">
            <p className="text-title-small text-on-surface-variant">{t('departments.member.department')}</p>
            <p className="text-body-large wrap-anywhere">{departments.length ? departments.join(', ') : t('personWizard.check.noDepartment')}</p>
            {personLink(t('personChange.where.changeDepartment'))}
          </div>
          {loaded.groups && loaded.groups.length > 0 ? (
            <GroupChoice
              groups={loaded.groups}
              chosen={draft.groupIds}
              groupRoles={new Map([...loaded.groupRoleIds].map(([gid, ids]) => [gid, ids.map((rid) => roleById.get(rid)?.name).filter((n): n is string => !!n)]))}
              onChange={(groupIds) => update({ groupIds })}
            />
          ) : (
            <p className="text-body-large">{t(loaded.groups ? 'personChange.where.noGroups' : 'personChange.where.groupsHidden')}</p>
          )}
        </div>
      )}

      {key === 'roles' &&
        (rolesNote ? (
          <div className="flex flex-col gap-3">
            <p role="note" className={noteClass} data-roles-note="">
              {rolesNote}
            </p>
            {current.state === 'locked' && personLink(t('personChange.toPerson'))}
            {current.roles.length > 0 && <p className="text-body-large wrap-anywhere">{current.roles.map(roleName).join(', ')}</p>}
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {(!rolesRead || !groupsRead) && (
              <p role="note" className={noteClass} data-roles-hidden="">
                {t('personChange.roles.hintsHidden')}
              </p>
            )}
            <StepRoles
              cards={cards}
              chosen={draft.roles}
              tree={loaded.tree}
              defaultDepartment={loaded.departmentIds[0] ?? ''}
              sentences={sentences}
              phone={desk.blocked ? (desk.line ?? <></>) : null}
              fixed={fixed}
              via={viaText}
              loadFailed={loaded.rolesFailed}
              onRetry={() => {
                // Loading again starts from the kept draft, so the choices so far stay.
                keepDraft();
                setAttempt((n) => n + 1);
              }}
              onChange={(roles) => {
                // Fixed roles stay as they are, also with "Keine besondere Funktion".
                update({ roles: [...roles.filter((r) => !fixed.has(r.role)), ...fixedChoices] });
                setStepError('');
              }}
            />
          </div>
        ))}

      {key === 'access' && (
        <div className="flex flex-col gap-4" data-change-access={current.state}>
          {current.state === 'account' && <p className="text-body-large">{t('personChange.access.account')}</p>}
          {current.state === 'locked' && (
            <>
              <p role="note" className={noteClass}>
                {t('personChange.access.locked')}
              </p>
              {personLink(t('personChange.toPerson'))}
            </>
          )}
          {current.state === 'invited' && !asksAccess && <p className="text-body-large">{t('personChange.access.invited')}</p>}
          {current.state === 'invited' && asksAccess && (
            <p role="note" className={noteClass} data-reissue="">
              {t('personChange.access.reissue')}
            </p>
          )}
          {current.state === 'none' && !mayInvite && <p className="text-body-large">{t('personWizard.skipped.noInvite')}</p>}
          {asksAccess && (
            <StepAccess
              choice={draft.access}
              mailBlock={mailBlock}
              askEmail={false}
              email=""
              rolesWithout={droppedNames}
              choices={current.state === 'invited' ? ['mail', 'link'] : undefined}
              onChange={(access) => {
                update({ access });
                setStepError('');
              }}
              onEmail={() => undefined}
            />
          )}
        </div>
      )}

      {key === 'check' && (
        <StepCompare
          name={name}
          rows={compareRows()}
          rights={rights}
          catalog={loaded.catalog}
          sentences={sentences}
          money={money}
          reissue={invites && current.state === 'invited'}
          ownLoss={lost.map(roleName).join(', ')}
          ownConfirmed={ownConfirmed}
          onOwnConfirmed={setOwnConfirmed}
          noAccess={noAccessAfter}
        />
      )}

      <p role="alert" className="text-body-medium text-error empty:hidden">
        {stepError}
      </p>

      {failure && (
        <div ref={failureRef} role="alert" tabIndex={-1} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring" data-wizard-failure="">
          <p className="text-body-large">{t('personWizard.failure.title')}</p>
          <ul className="flex flex-col gap-2">
            {shown.map((task) => {
              const k = changeTaskKey(task);
              const ok = done.has(k);
              const failed = changeTaskKey(failure.task) === k;
              return (
                <li key={k} className="flex items-start gap-2 text-body-large" data-task={k} data-task-state={ok ? 'done' : failed ? 'failed' : 'open'}>
                  {ok ? (
                    <Check aria-hidden="true" className="mt-1 size-5 shrink-0 text-primary" />
                  ) : failed ? (
                    <X aria-hidden="true" className="mt-1 size-5 shrink-0 text-error" />
                  ) : (
                    <Circle aria-hidden="true" className="mt-1 size-5 shrink-0 text-on-surface-variant" />
                  )}
                  <span className="flex min-w-0 flex-col">
                    <span className="wrap-anywhere">
                      {taskLabel(task)}: {t(ok ? 'personWizard.failure.done' : failed ? 'personWizard.failure.failed' : 'personWizard.failure.open')}
                    </span>
                    {failed && failure.text && <span className="text-body-medium wrap-anywhere">{failure.text}</span>}
                  </span>
                </li>
              );
            })}
          </ul>
        </div>
      )}

      <div className="flex flex-col gap-3">
        <div className="flex max-w-full flex-wrap gap-2">
          {step > FIRST_STEP && (
            <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => !busy && goTo(step - 1)}>
              {t('personWizard.back')}
            </Button>
          )}
          <Button
            type="submit"
            className={cn(wrapButtonClass, 'aria-disabled:opacity-38')}
            aria-disabled={busy || waitsForChoice || (key === 'check' && (unchanged || blockedByOwn)) || undefined}
            aria-describedby={(waitsForChoice && !stepError) || (key === 'check' && (unchanged || blockedByOwn)) ? hintId : undefined}
            data-wizard-next=""
          >
            {key !== 'check'
              ? t('personWizard.next')
              : failure
                ? t('personWizard.failure.retry')
                : confirmFirst
                  ? t('personChange.check.submit')
                  : t('personChange.check.submitPlain')}
          </Button>
          {failure && (
            <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => !busy && leave(false)}>
              {t('personWizard.failure.without')}
            </Button>
          )}
        </div>
        <div className="flex max-w-full flex-wrap gap-2">
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => leave(true)}>
            {t('personWizard.later')}
          </Button>
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => leave(false)}>
            {t('personWizard.notNow')}
          </Button>
        </div>
        {waitsForChoice && !stepError && (
          <p id={hintId} className="text-body-medium text-on-surface-variant" data-choose-hint="">
            {t('personWizard.access.chooseHint')}
          </p>
        )}
        {key === 'check' && (unchanged || blockedByOwn) && (
          <p id={hintId} className="text-body-medium text-on-surface-variant" data-submit-hint="">
            {t(unchanged ? 'personChange.check.unchangedHint' : 'personChange.own.hint')}
          </p>
        )}
        <p className="text-body-small text-on-surface-variant">{t('personChange.skipHint')}</p>
        <p role="status" className="text-body-medium empty:hidden">
          {busy ? t('personChange.saving') : ''}
        </p>
      </div>
      {dialog}
    </form>
  );
}
