import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, Circle, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useDesktopOnly } from '@/components/desktop-only';
import { HelpLink } from '@/components/help-link';
import { IssuedInvitePanel } from '@/components/invite-dialog';
import { onlyFee } from '@/components/member-departments';
import { useSubmitError } from '@/components/member-form';
import { PageHeading } from '@/components/page-heading';
import { noteClass } from '@/components/person-wizard/card';
import { CopyFromPerson } from '@/components/person-wizard/copy-from-person';
import { StepAccess, type MailBlock } from '@/components/person-wizard/step-access';
import { StepCheck, type CheckRow } from '@/components/person-wizard/step-check';
import { StepRoles, useCardName } from '@/components/person-wizard/step-roles';
import { StepWhere } from '@/components/person-wizard/step-where';
import { StepWho, type WhoErrors, type WhoField } from '@/components/person-wizard/step-who';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { createInvite, inviteMailStatus, type IssuedInvite } from '@/lib/accounts';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import { buildTree, DEPARTMENT_PARAM, flatten, listDepartments, pathText, type TreeNode } from '@/lib/departments';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { addGroupMember, getGroup, GROUP_PARAM, listGroups, RIGHT_GROUPS_READ, RIGHT_GROUPS_WRITE, useGroupErrorText, type Group } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { formFields, getMemberFields, nextMemberNumber, type Details } from '@/lib/member-fields';
import { createMember, formatDate, MEMBERS_PATH, today } from '@/lib/members';
import { personRights, type ScopedRole } from '@/lib/person-rights';
import {
  ACCESS_STEP,
  CHECK_STEP,
  clearDraft,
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
  STEP_COUNT,
  STEP_KEYS,
  taskKey,
  writeDraft,
  type PersonDraft,
  type Task,
} from '@/lib/person-wizard';
import { makeRightSentences } from '@/lib/right-sentences';
import { applyRoleTemplate, listRoleTemplates, type RoleTemplate } from '@/lib/role-templates';
import { listRightGroups, listRoles, RIGHT_ACCOUNTS_READ, RIGHT_ROLES_READ, RIGHT_ROLES_WRITE, type HeldRole, type RightGroup, type Role } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { usePeopleWriteScope, type PeopleNotice } from './people';
import { Description } from '@/components/description';

const RIGHT_ACCOUNTS_INVITE = 'core.accounts.invite';
const DATE = /^\d{4}-\d{2}-\d{2}$/;
// Only the obvious slips; the core checks the address itself.
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const HELP_SECTIONS = ['wer', 'wohin', 'funktion', 'zugang', 'pruefen'] as const;

/** An optional part of the assistant: null when it fails (no right, older core). */
const optional = <T,>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

interface Loaded {
  /** Every department, flattened in tree order. */
  tree: TreeNode[];
  /** Groups kept by hand; null without core.groups.write or when they fail. */
  groups: Group[] | null;
  /** Role ids per group. */
  groupRoleIds: Map<string, string[]>;
  roles: Role[];
  templates: RoleTemplate[];
  /** The roles or the templates could not be loaded: step 3 may lack cards. */
  rolesFailed: boolean;
  catalog: RightGroup[] | null;
  numberField: boolean;
  /** The club keeps email addresses of members: needed for an invitation by mail. */
  emailField: boolean;
  /** Departments or groups failed to load (offline, an error of the core). */
  loadFailed: boolean;
}

/**
 * The draft to start with: a stored one when the people list continues it
 * or when it already created the member (a reload must never create it
 * twice), else a new one, prefilled from ?abteilung= and ?gruppe=.
 */
function startDraft(state: unknown, params: URLSearchParams): PersonDraft {
  const stored = readDraft();
  if (stored && (stored.memberId || (state as { resume?: boolean } | null)?.resume)) return stored;
  return newDraft(today(), {
    departmentId: params.get(DEPARTMENT_PARAM) ?? undefined,
    groupId: params.get(GROUP_PARAM) ?? undefined,
  });
}

type Failure = { task: Task; text: string };

/**
 * The assistant "Person einrichten" (docs/hilfe/de/person-einrichten.md):
 * who, where, which role, access, check; then one confirmation and the
 * writes in the order templates → member → groups → invitation. A step
 * the account may not use is skipped with its reason. The core checks
 * every write again; this page only explains.
 */
export function PersonWizardPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [params] = useSearchParams();
  const grantsState = useGrants();
  const grants = grantsState.state === 'ready' ? grantsState.grants : null;
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, confirm, dialog } = useReauth(totp, t('personWizard.check.confirmDetail'));
  const handleError = useApiError();
  const submitError = useSubmitError();
  const groupErrorText = useGroupErrorText();
  const cardName = useCardName();
  const scope = usePeopleWriteScope(grantsState);
  const scoped = scope.length > 0;
  const rolesWrite = grantsHave(grantsState, RIGHT_ROLES_WRITE);
  const mayInvite = grantsHave(grantsState, RIGHT_ACCOUNTS_INVITE);
  const rolesRead = grantsHave(grantsState, RIGHT_ROLES_READ);
  const groupsWrite = grantsHave(grantsState, RIGHT_GROUPS_WRITE);
  const desk = useDesktopOnly('roles');
  const skipped = useMemo(() => skippedSteps({ rolesWrite, invite: mayInvite }), [rolesWrite, mayInvite]);
  const rolesAllowed = rolesWrite && mayInvite && !desk.blocked;
  // "Wie bei einer anderen Person einrichten": names come from the accounts, the roles of the other person need roles.read.
  const copyAllowed = rolesAllowed && rolesRead && grantsHave(grantsState, RIGHT_ACCOUNTS_READ);
  const [copying, setCopying] = useState(false);
  // The choice before "Übernehmen", only in memory; any other change in step 2 or 3 drops it.
  const [beforeCopy, setBeforeCopy] = useState<Pick<PersonDraft, 'roles' | 'groupIds'> | null>(null);
  const [handChanges, setHandChanges] = useState(0);

  const [draft, setDraft] = useState<PersonDraft>(() => startDraft(location.state, params));
  const draftRef = useRef(draft);
  draftRef.current = draft;
  const update = useCallback((patch: Partial<PersonDraft>) => setDraft((d) => ({ ...d, ...patch })), []);
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [whoErrors, setWhoErrors] = useState<WhoErrors>({});
  const [departmentError, setDepartmentError] = useState<string>();
  const [feeError, setFeeError] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  // Moves the focus to the first invalid field once the errors are rendered.
  const [focusRequest, setFocusRequest] = useState(0);
  const formRef = useRef<HTMLFormElement>(null);
  useEffect(() => {
    if (focusRequest > 0) formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [focusRequest]);
  const [stepError, setStepError] = useState('');
  const [mailBlock, setMailBlock] = useState<MailBlock>('loading');
  // The address for an invitation by mail to a person not created yet:
  // only in memory, never in the draft; createMember stores it.
  const [email, setEmail] = useState('');
  const [emailError, setEmailError] = useState<string>();
  const failureRef = useRef<HTMLDivElement>(null);
  // Moves the focus to the list of a partial failure once it is rendered.
  const [focusFailure, setFocusFailure] = useState(0);
  useEffect(() => {
    if (focusFailure > 0) failureRef.current?.focus();
  }, [focusFailure]);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<Set<string>>(new Set());
  const [failure, setFailure] = useState<Failure | null>(null);
  const [issued, setIssued] = useState<IssuedInvite | null>(null);
  const [finished, setFinished] = useState(false);
  const confirmed = useRef(false);
  const chooseHintId = useId();
  const memberIdRef = useRef<string | null>(draft.memberId);

  // Everything the steps choose from, once; each part may fail on its own.
  useEffect(() => {
    if (grantsState.state !== 'ready') return;
    setLoaded(null);
    const controller = new AbortController();
    const signal = controller.signal;
    (async () => {
      const [departments, groups, roles, templates, catalog, fields] = await Promise.all([
        optional(listDepartments(signal)),
        groupsWrite ? optional(listGroups(signal)) : Promise.resolve(null),
        rolesRead ? optional(listRoles(signal)) : Promise.resolve(null),
        rolesWrite ? optional(listRoleTemplates(signal)) : Promise.resolve(null),
        rolesRead ? optional(listRightGroups(signal)) : Promise.resolve(null),
        optional(getMemberFields(signal)),
      ]);
      const manual = groups?.filter((g) => g.kind === 'manual') ?? null;
      const groupRoleIds = new Map<string, string[]>();
      if (manual && rolesRead) {
        const details = await Promise.all(manual.map((g) => optional(getGroup(g.id, signal))));
        for (const d of details) if (d) groupRoleIds.set(d.id, d.roleIds);
      }
      const shown = fields ? formFields(fields) : [];
      const numberField = shown.includes('member_number');
      // The suggestion needs the right club-wide; within a scope the number stays empty.
      const number = numberField && !scoped && !draftRef.current.number && !draftRef.current.memberId ? await optional(nextMemberNumber(signal)) : null;
      if (signal.aborted) return;
      if (number) update({ number });
      setLoaded({
        tree: departments ? flatten(buildTree(departments, i18n.language)) : [],
        groups: manual,
        groupRoleIds,
        roles: roles ?? [],
        templates: templates ?? [],
        rolesFailed: (rolesRead && !roles) || (rolesWrite && !templates),
        catalog,
        numberField,
        emailField: shown.includes('email'),
        loadFailed: !departments || (groupsWrite && !groups),
      });
    })();
    return () => controller.abort();
    // Loaded once per account and language; the draft is read through its ref.
  }, [grantsState.state, groupsWrite, rolesRead, rolesWrite, scoped, i18n.language, update, attempt]);

  // Within a scope only its departments; the core checks again.
  const tree = useMemo(() => (loaded ? (scoped ? loaded.tree.filter((n) => scope.includes(n.department.id)) : loaded.tree) : []), [loaded, scope, scoped]);

  // A prefill that does not fit is dropped; one department in the scope is chosen.
  useEffect(() => {
    if (!loaded) return;
    setDraft((d) => {
      let next = d;
      const node = tree.find((n) => n.department.id === d.departmentId);
      if (d.departmentId && !node) next = { ...next, departmentId: '', feeTypeId: '' };
      else if (node && !d.feeTypeId && !d.memberId) next = { ...next, feeTypeId: onlyFee(node) };
      if (scoped && tree.length === 1 && !next.departmentId) next = { ...next, departmentId: tree[0]!.department.id, feeTypeId: onlyFee(tree[0]) };
      const groupIds = d.groupIds.filter((id) => loaded.groups?.some((g) => g.id === id));
      if (groupIds.length !== d.groupIds.length) next = { ...next, groupIds };
      return next;
    });
  }, [loaded, tree, scoped]);

  // Mail needs the club's mailbox and an address. A member created before
  // has its address or not; a new person gets it in step 4, if the club
  // keeps addresses at all.
  const emailField = loaded?.emailField ?? false;
  useEffect(() => {
    if (!mayInvite || !loaded) return;
    if (!draft.memberId && !emailField) {
      setMailBlock('no_email_field');
      return;
    }
    const controller = new AbortController();
    inviteMailStatus(draft.memberId, controller.signal).then(
      (s) => !controller.signal.aborted && setMailBlock(s.available ? null : (s.reason ?? 'not_configured')),
      () => !controller.signal.aborted && setMailBlock('unknown'),
    );
    return () => controller.abort();
  }, [draft.memberId, mayInvite, loaded, emailField]);
  useEffect(() => {
    if (mailBlock !== null && mailBlock !== 'loading' && draft.access === 'mail') update({ access: null });
  }, [mailBlock, draft.access, update]);

  const cards = useMemo(
    () => (loaded && grants ? roleCards(loaded.templates, loaded.roles, grants, loaded.tree.length > 0, i18n.language) : []),
    [loaded, grants, i18n.language],
  );
  // Templates the club does not have as a role yet: created on saving.
  const toCreate = useMemo(
    () => new Set(cards.filter((c) => c.template?.state === 'create' && !loaded?.roles.some((r) => r.id === c.id)).map((c) => c.id)),
    [cards, loaded],
  );
  const sentences = useMemo(() => (loaded?.catalog ? makeRightSentences(loaded.catalog, t, i18n.language) : null), [loaded, t, i18n.language]);
  const chosenRoles = inviteRoles(draft, rolesAllowed);

  const step = draft.step;
  const key = STEP_KEYS[step]!;
  const name = `${draft.givenName.trim()} ${draft.familyName.trim()}`.trim();
  const departmentName = (id: string) => {
    const node = loaded?.tree.find((n) => n.department.id === id);
    return node ? pathText(node.path) : '';
  };

  function validate(): boolean {
    setStepError('');
    if (key === 'who') {
      const errors: WhoErrors = {};
      if (!draft.givenName.trim()) errors.givenName = t('members.fieldErrors.required');
      if (!draft.familyName.trim()) errors.familyName = t('members.fieldErrors.required');
      if (!DATE.test(draft.joinedOn)) errors.joinedOn = t('members.fieldErrors.invalid_date');
      setWhoErrors(errors);
      setFocusRequest((n) => n + 1);
      return Object.keys(errors).length === 0;
    }
    if (key === 'where' && scoped && !draft.departmentId && !draft.memberId) {
      setDepartmentError(t('departments.errors.departmentRequired'));
      setFocusRequest((n) => n + 1);
      return false;
    }
    if (key === 'roles' && rolesAllowed && draft.roles.some((r) => cards.find((c) => c.id === r.role)?.scoped && !r.department)) {
      setStepError(t('personWizard.roles.departmentMissing'));
      return false;
    }
    if (key === 'access' && draft.access === null) {
      setStepError(t('personWizard.access.choose'));
      formRef.current?.querySelector<HTMLElement>('input[name="access"]:not(:disabled)')?.focus();
      return false;
    }
    if (key === 'access' && !checkEmail()) {
      setFocusRequest((n) => n + 1);
      return false;
    }
    return true;
  }

  /** A new person invited by mail needs an address; false (with the text at the field) if it is missing or malformed. */
  function checkEmail(): boolean {
    if (draft.access !== 'mail' || draft.memberId) return true;
    const value = email.trim();
    const error = !value ? t('members.fieldErrors.required') : !EMAIL.test(value) ? t('memberFields.errors.email.invalid') : undefined;
    setEmailError(error);
    return !error;
  }

  function goTo(next: number) {
    setBeforeCopy(null);
    setStepError('');
    setFailure(null);
    update({ step: next });
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (key === 'check') {
      // After "Später" the address is gone, or mail went away meanwhile: step 4 asks again.
      if ((!skipped.access && draft.access === null) || !checkEmail()) {
        setStepError(t('members.form.checkFields'));
        update({ step: ACCESS_STEP });
        setFocusRequest((n) => n + 1);
        return;
      }
      void save();
      return;
    }
    if (validate()) goTo(moveStep(step, 1, skipped));
  }

  function leave(later: boolean) {
    if (busy) return;
    if (later) writeDraft(draftRef.current);
    else clearDraft();
    navigate(MEMBERS_PATH);
  }

  const roleById = useMemo(() => {
    const out = new Map<string, Role>();
    for (const r of loaded?.roles ?? []) out.set(r.id, r);
    for (const c of cards) if (!out.has(c.id)) out.set(c.id, { id: c.id, name: cardName(c), builtin: false, rights: c.rights });
    return out;
  }, [loaded, cards, cardName]);

  function failText(task: Task, err: unknown): string {
    if (err instanceof ApiError && err.status === 401) {
      handleError(err);
      return '';
    }
    switch (task.kind) {
      case 'member':
        return submitError(err).result?.message ?? '';
      case 'group':
        return groupErrorText(err);
      case 'template':
        if (err instanceof ApiError && err.status === 403) return t('roles.templates.error.forbidden');
        if (err instanceof ApiError && err.status === 409) return t('roles.templates.error.changed');
        return t('roles.templates.error.other');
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

  function memberDetails(d: PersonDraft): Details {
    const out: Details = {};
    if (d.number.trim()) out.member_number = d.number.trim();
    if (d.access === 'mail' && email.trim()) out.email = email.trim();
    return out;
  }

  async function exec(task: Task, roles: ReturnType<typeof inviteRoles>) {
    const d = draftRef.current;
    switch (task.kind) {
      case 'template': {
        const card = cards.find((c) => c.id === task.id);
        if (!card?.template) throw new ApiError(409, 'changed');
        try {
          await withReauth(() => applyRoleTemplate(card.template!, cardName(card)));
        } catch (err) {
          // Someone created the role meanwhile: the invitation gives it, the core checks it there.
          if (!(err instanceof ApiError && err.status === 409 && err.code === 'changed')) throw err;
        }
        return;
      }
      case 'member': {
        const created = await createMember(
          { givenName: d.givenName.trim(), familyName: d.familyName.trim(), joinedOn: d.joinedOn, details: memberDetails(d) },
          d.departmentId ? { departmentId: d.departmentId, feeTypeId: d.feeTypeId || null } : undefined,
        );
        // At once into the draft: a reload or a retry never creates the member again.
        memberIdRef.current = created.id;
        const next = { ...draftRef.current, memberId: created.id, step: CHECK_STEP };
        draftRef.current = next;
        writeDraft(next);
        setDraft(next);
        return;
      }
      case 'group':
        await addGroupMember(task.id, memberIdRef.current!);
        return;
      case 'invite': {
        const invite = await withReauth(() => createInvite(memberIdRef.current!, d.access === 'mail' ? { lang: i18n.language } : undefined, roles));
        setIssued(invite);
        return;
      }
    }
  }

  /**
   * A field the core refused for the new member: back to its step, the
   * text at the field and the focus on it. False if no field is named.
   */
  function backToField(err: unknown): boolean {
    const fields = submitError(err).result?.fields ?? {};
    const text = (code: string) => t(`members.fieldErrors.${code}`, t('members.fieldErrors.unknown'));
    const deptText = (code: string) => t(code === 'required' ? 'departments.errors.departmentRequired' : `departments.errors.${code}`, t('departments.errors.invalid'));
    const who: WhoErrors = {};
    if (fields.givenName) who.givenName = text(fields.givenName);
    if (fields.familyName) who.familyName = text(fields.familyName);
    if (fields.joinedOn) who.joinedOn = text(fields.joinedOn);
    if (fields.member_number) who.number = t(`memberFields.errors.member_number.${fields.member_number}`, text(fields.member_number));
    if (fields.email) {
      setEmailError(t(`memberFields.errors.email.${fields.email}`, text(fields.email)));
      update({ step: ACCESS_STEP });
    } else if (Object.keys(who).length > 0) {
      setWhoErrors(who);
      update({ step: 0 });
    } else if (fields.departmentId || fields.feeTypeId) {
      setDepartmentError(fields.departmentId ? deptText(fields.departmentId) : undefined);
      setFeeError(fields.feeTypeId ? deptText(fields.feeTypeId) : undefined);
      update({ step: STEP_KEYS.indexOf('where') });
    } else return false;
    setStepError(t('members.form.checkFields'));
    setFocusRequest((n) => n + 1);
    return true;
  }

  async function save() {
    if (busy) return;
    const d = draftRef.current;
    const roles = inviteRoles(d, rolesAllowed);
    const tasks = planTasks(d, roles, toCreate);
    setBusy(true);
    setFailure(null);
    try {
      // One confirmation before the first write; the writes after it run in its window.
      if (!confirmed.current && needsConfirmation(tasks)) {
        await confirm();
        confirmed.current = true;
      }
      const result = await runTasks(tasks, done, (task) => exec(task, roles), taskKey);
      setDone(result.done);
      if (result.failed) {
        if (result.failed.error instanceof ReauthCancelled) return;
        if (result.failed.task.kind === 'member' && backToField(result.failed.error)) return;
        setFailure({ task: result.failed.task, text: failText(result.failed.task, result.failed.error) });
        setFocusFailure((n) => n + 1);
        return;
      }
      clearDraft();
      setFinished(true);
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) throw err;
    } finally {
      setBusy(false);
    }
  }

  function finishWithout() {
    const id = memberIdRef.current;
    clearDraft();
    const notice: PeopleNotice = 'created';
    navigate(id ? `${MEMBERS_PATH}/${encodeURIComponent(id)}` : MEMBERS_PATH, { state: { notice } });
  }

  function startOver() {
    clearDraft();
    memberIdRef.current = null;
    confirmed.current = false;
    setDone(new Set());
    setFailure(null);
    setIssued(null);
    setFinished(false);
    setWhoErrors({});
    setEmail('');
    setEmailError(undefined);
    setDraft(newDraft(today()));
    navigate(`${MEMBERS_PATH}/neu`, { replace: true });
  }

  if (finished) {
    const id = memberIdRef.current!;
    const personPath = `${MEMBERS_PATH}/${encodeURIComponent(id)}`;
    return (
      <div className="flex max-w-2xl flex-col gap-6" data-wizard-finished="">
        {/* The name stays out of the browser title and history. */}
        <PageHeading documentTitle={t('personWizard.title')}>{t('personWizard.done.title', { name })}</PageHeading>
        {issued ? (
          <>
            <IssuedInvitePanel invite={issued} canSetupMail={grantsHave(grantsState, RIGHT_CLUB_WRITE)} />
            <p className="text-body-medium" data-link-once="">
              {t('personWizard.done.linkOnce')}
            </p>
          </>
        ) : (
          <p className="text-body-large">{t('personWizard.done.noAccess')}</p>
        )}
        <nav aria-label={t('personWizard.done.next')} className="flex max-w-full flex-wrap gap-2">
          <Button asChild className={wrapButtonClass}>
            <Link to={personPath}>{t('personWizard.done.toPerson')}</Link>
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={startOver}>
            {t('personWizard.done.another')}
          </Button>
          <Button asChild variant="outline" className={wrapButtonClass}>
            <Link to={`${personPath}#angaben`}>{t('personWizard.done.details')}</Link>
          </Button>
        </nav>
      </div>
    );
  }

  // The steps left out just before this one, each with its reason.
  const skippedNow: string[] = [];
  for (let i = step - 1; i > 0 && skipped[STEP_KEYS[i]!]; i--) skippedNow.unshift(STEP_KEYS[i]!);
  const skipText = (k: string) => t(`personWizard.skipped.${skipped[k as keyof typeof skipped]}`, { step: STEP_KEYS.indexOf(k as never) + 1 });

  const rows = (): CheckRow[] => {
    const out: CheckRow[] = [{ key: 'name', label: t('personWizard.check.name'), value: name }];
    out.push({ key: 'joined', label: t('members.form.joinedOn'), value: DATE.test(draft.joinedOn) ? formatDate(draft.joinedOn, i18n.language) : draft.joinedOn });
    if (draft.number.trim()) out.push({ key: 'number', label: t('memberFields.label.member_number'), value: draft.number.trim() });
    const node = loaded?.tree.find((n) => n.department.id === draft.departmentId);
    const fee = node?.department.feeTypes.find((f) => f.id === draft.feeTypeId)?.name;
    out.push({
      key: 'department',
      label: t('departments.member.department'),
      value: node ? (fee ? t('personWizard.check.departmentFee', { department: pathText(node.path), fee }) : pathText(node.path)) : t('personWizard.check.noDepartment'),
    });
    const groupNames = draft.groupIds.map((id) => loaded?.groups?.find((g) => g.id === id)?.name).filter((n): n is string => !!n);
    if (loaded?.groups) out.push({ key: 'groups', label: t('personWizard.where.groups'), value: groupNames.length ? groupNames.join(', ') : t('personWizard.check.noGroups') });
    let rolesValue: string;
    if (skipped.roles) rolesValue = t(`personWizard.skipped.${skipped.roles}`);
    else if (desk.blocked) rolesValue = t('personWizard.roles.phone');
    else if (draft.roles.length === 0) rolesValue = t('personWizard.roles.none');
    else
      rolesValue = draft.roles
        .map((r) => {
          const n = roleById.get(r.role)?.name ?? '';
          return r.department ? t('personWizard.check.roleScoped', { role: n, department: departmentName(r.department) }) : n;
        })
        .join(', ');
    out.push({ key: 'roles', label: t('personWizard.check.roles'), value: rolesValue });
    out.push({
      key: 'access',
      label: t('personWizard.check.access'),
      value: skipped.access
        ? t(`personWizard.skipped.${skipped.access}`)
        : draft.access === 'mail' && !draft.memberId && email.trim()
          ? t('personWizard.check.mailTo', { email: email.trim() })
          : draft.access
            ? t(`personWizard.access.${draft.access}`)
            : '',
    });
    return out;
  };

  const noAccess = draft.access !== 'mail' && draft.access !== 'link';
  const rights = (() => {
    if (key !== 'check' || !loaded?.catalog) return null;
    const held = new Map<string, HeldRole>();
    for (const r of chosenRoles.filter((c) => !c.department)) {
      const role = roleById.get(r.role);
      if (role) held.set(role.id, { ...role, direct: true, groupIds: [] });
    }
    for (const gid of draft.groupIds) {
      for (const rid of loaded.groupRoleIds.get(gid) ?? []) {
        const role = roleById.get(rid);
        if (!role) continue;
        const h = held.get(rid) ?? { ...role, direct: false, groupIds: [] };
        held.set(rid, { ...h, groupIds: [...h.groupIds, gid] });
      }
    }
    const scopedRoles: ScopedRole[] = chosenRoles
      .filter((c) => c.department)
      .flatMap((c) => {
        const role = roleById.get(c.role);
        return role ? [{ role, department: departmentName(c.department!) }] : [];
      });
    return personRights({
      roles: [...held.values()],
      scoped: scopedRoles,
      catalog: loaded.catalog,
      groupName: (id) => loaded.groups?.find((g) => g.id === id)?.name ?? null,
    });
  })();
  const money = handlesMoney(chosenRoles.flatMap((r) => roleById.get(r.role)?.rights ?? []));
  const rolesDropped = rolesAllowed && draft.roles.length > 0 && noAccess;
  const droppedNames = rolesAllowed ? draft.roles.map((r) => roleById.get(r.role)?.name ?? '').filter((n) => n).join(', ') : '';
  const waitsForChoice = key === 'access' && draft.access === null;

  const taskLabel = (task: Task) => {
    switch (task.kind) {
      case 'template':
        return t('personWizard.task.template', { role: roleById.get(task.id)?.name ?? '' });
      case 'member':
        return t('personWizard.task.member', { name });
      case 'group':
        return t('personWizard.task.group', { group: loaded?.groups?.find((g) => g.id === task.id)?.name ?? '' });
      case 'invite':
        return t('personWizard.task.invite');
    }
  };
  const planned = planTasks(draft, chosenRoles, toCreate);
  const confirmFirst = !confirmed.current && needsConfirmation(planned);
  // The failure list names the member also once it exists, so "Person ✓" stays in view.
  const shown: Task[] = [...planned.filter((x) => x.kind === 'template'), { kind: 'member' }, ...planned.filter((x) => x.kind !== 'template' && x.kind !== 'member')];

  return (
    <form ref={formRef} noValidate onSubmit={submit} className="flex max-w-2xl flex-col gap-6" data-person-wizard={key}>
      <header className="flex flex-col gap-2">
        {/* No live region: the focus on the new heading announces the step already. */}
        <p className="text-label-large text-on-surface-variant" data-wizard-progress="">
          {t('personWizard.progress', { step: step + 1, total: STEP_COUNT })}
        </p>
        <progress aria-hidden="true" value={step + 1} max={STEP_COUNT} className="h-1 w-full accent-primary" />
        {/* A new heading per step takes the focus, so screen readers announce the step. */}
        <PageHeading key={key}>{t(`personWizard.${key}.title`)}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t(`personWizard.${key}.intro`)}</Description>
        <HelpLink href={helpHref('person-einrichten', HELP_SECTIONS[step])}>{t('personWizard.help')}</HelpLink>
      </header>

      {skippedNow.map((k) => (
        <p key={k} role="note" className={noteClass} data-step-skipped={k}>
          {skipText(k)}
        </p>
      ))}
      {draft.memberId && (key === 'who' || key === 'where') && (
        <p role="note" className={noteClass} data-member-exists="">
          {t('personWizard.memberExists')}
        </p>
      )}

      {!loaded && (
        <p role="status" className="text-body-large">
          {t('admin.loading')}
        </p>
      )}
      {loaded && key === 'who' && (
        <StepWho
          draft={draft}
          numberField={loaded.numberField}
          errors={whoErrors}
          onSearch={() => writeDraft(draftRef.current)}
          onChange={(patch, field: WhoField) => {
            update(patch);
            setWhoErrors((e) => ({ ...e, [field]: undefined }));
          }}
        />
      )}
      {loaded && key === 'where' && (
        <StepWhere
          draft={draft}
          tree={tree}
          scoped={scoped}
          noDepartment={scoped && tree.length === 0}
          loadFailed={loaded.loadFailed}
          departmentError={departmentError}
          feeError={feeError}
          onRetry={() => setAttempt((n) => n + 1)}
          groups={loaded.groups}
          groupRoles={
            new Map(
              [...loaded.groupRoleIds].map(([gid, ids]) => [gid, ids.map((id) => roleById.get(id)?.name).filter((n): n is string => !!n)]),
            )
          }
          onChange={(patch) => {
            update(patch);
            setBeforeCopy(null);
            setHandChanges((n) => n + 1);
            setDepartmentError(undefined);
            setFeeError(undefined);
          }}
        />
      )}
      {loaded && key === 'roles' && (
        <StepRoles
          cards={cards}
          chosen={draft.roles}
          tree={loaded.tree}
          defaultDepartment={draft.departmentId}
          sentences={sentences}
          phone={desk.blocked ? (desk.line ?? <></>) : null}
          loadFailed={loaded.rolesFailed}
          onRetry={() => setAttempt((n) => n + 1)}
          onChange={(roles) => {
            update({ roles });
            setBeforeCopy(null);
            setHandChanges((n) => n + 1);
            setStepError('');
          }}
          onCopy={copyAllowed ? () => setCopying(true) : undefined}
        />
      )}
      {loaded && key === 'roles' && copyAllowed && (
        <CopyFromPerson
          open={copying}
          cards={cards}
          offered={loaded.groups ? new Set(loaded.groups.map((g) => g.id)) : null}
          tree={loaded.tree}
          groupsRead={grantsHave(grantsState, RIGHT_GROUPS_READ)}
          onClose={() => setCopying(false)}
          onApply={(roles, groupIds) => {
            const { roles: before, groupIds: beforeGroups } = draftRef.current;
            setBeforeCopy({ roles: before, groupIds: beforeGroups });
            update({ roles, groupIds: [...new Set([...beforeGroups, ...groupIds])] });
            setStepError('');
          }}
          onUndo={
            beforeCopy
              ? () => {
                  update(beforeCopy);
                  setBeforeCopy(null);
                  setStepError('');
                }
              : undefined
          }
          changes={handChanges}
        />
      )}
      {loaded && key === 'access' && (
        <StepAccess
          choice={draft.access}
          mailBlock={mailBlock}
          askEmail={!draft.memberId}
          email={email}
          emailError={emailError}
          rolesWithout={draft.access === 'none' ? droppedNames : ''}
          onChange={(access) => {
            update({ access });
            setStepError('');
          }}
          onEmail={(v) => {
            setEmail(v);
            setEmailError(undefined);
          }}
        />
      )}
      {loaded && key === 'check' && (
        <StepCheck
          name={name}
          rows={rows()}
          rights={rights}
          catalog={loaded.catalog}
          sentences={sentences}
          money={money}
          rolesDropped={rolesDropped ? droppedNames : ''}
          noAccess={noAccess}
          onChooseAccess={skipped.access ? null : () => goTo(ACCESS_STEP)}
        />
      )}

      <p role="alert" className="text-body-medium text-error empty:hidden">
        {stepError}
      </p>

      {failure && (
        // The whole block is the alert and takes the focus: what is done and what failed is what matters for the retry.
        <div ref={failureRef} role="alert" tabIndex={-1} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring" data-wizard-failure="">
          <p className="text-body-large">{t('personWizard.failure.title')}</p>
          <ul className="flex flex-col gap-2">
            {shown.map((task) => {
              const k = taskKey(task);
              const ok = done.has(k) || (task.kind === 'member' && !!memberIdRef.current);
              const failed = taskKey(failure.task) === k;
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
          {step > 0 && (
            <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => !busy && goTo(moveStep(step, -1, skipped))}>
              {t('personWizard.back')}
            </Button>
          )}
          <Button
            type="submit"
            className={cn(wrapButtonClass, 'aria-disabled:opacity-38')}
            aria-disabled={busy || waitsForChoice || undefined}
            aria-describedby={waitsForChoice && !stepError ? chooseHintId : undefined}
            data-wizard-next=""
          >
            {key !== 'check'
              ? t('personWizard.next')
              : failure
                ? t('personWizard.failure.retry')
                : confirmFirst
                  ? t('personWizard.check.submit')
                  : t('personWizard.check.submitPlain')}
          </Button>
          {failure && memberIdRef.current && (
            <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => !busy && finishWithout()}>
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
          <p id={chooseHintId} className="text-body-medium text-on-surface-variant" data-choose-hint="">
            {t('personWizard.access.chooseHint')}
          </p>
        )}
        <p className="text-body-small text-on-surface-variant">{t('personWizard.skipHint')}</p>
        <p role="status" className="text-body-medium empty:hidden">
          {busy ? t('personWizard.saving') : ''}
        </p>
      </div>
      {dialog}
    </form>
  );
}
