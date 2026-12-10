import { useCallback, useEffect, useId, useMemo, useState, type FormEvent, type ReactNode } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ActionMenu, type MenuAction } from '@/components/action-menu';
import { ConfirmDialog, DialogButtons, DialogError } from '@/components/department-dialogs';
import { useDesktopOnly } from '@/components/desktop-only';
import { Dialog } from '@/components/dialog';
import { Forbidden } from '@/components/forbidden';
import { GroupDialog, type GroupFields } from '@/components/group-dialogs';
import { draftLine, GroupRuleEditor, lineErrors, PreviewLine, ruleOf, useRulePreview, type DraftLine } from '@/components/group-rule-editor';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { MemberPicker, useActiveMembers } from '@/components/member-picker';
import { PageHeading } from '@/components/page-heading';
import { cardClass, choiceInputClass } from '@/components/person-wizard/card';
import { useReachConfirm } from '@/components/reach-confirm-dialog';
import { useReauth } from '@/components/reauth-dialog';
import { RightSentenceList } from '@/components/right-sentence-list';
import { useBindErrorText } from '@/components/role-groups';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { buildTree, flatten, listDepartments, pathText, type Department } from '@/lib/departments';
import { grantsHave, grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import {
  addGroupMember,
  deleteGroup,
  getGroup,
  GROUP_PARAM,
  groupErrorField,
  GROUPS_PATH,
  groupPrintPath,
  listGroupMembers,
  removeGroupMember,
  RIGHT_GROUPS_READ,
  RIGHT_GROUPS_WRITE,
  updateGroup,
  useGroupErrorText,
  type Group,
  type GroupDetail,
  type GroupMember,
} from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH, type Member } from '@/lib/members';
import { useRightSentences } from '@/lib/right-sentences';
import {
  bindGroup,
  isAdminRole,
  listRoles,
  mayManage,
  RIGHT_MEMBERS_WRITE,
  RIGHT_ROLES_READ,
  RIGHT_ROLES_WRITE,
  roleEditPath,
  ROLES_PATH,
  unbindGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { KindChip, type GroupsState } from './admin-groups';
import { Description } from '@/components/description';

type View =
  | { state: 'loading' }
  | { state: 'ready'; group: GroupDetail; members: GroupMember[]; departments: Department[] }
  | { state: 'notFound' }
  | { state: 'forbidden' }
  | { state: 'error' };

/**
 * Keys of the other groups for the rename dialog: none, the core reports a
 * key that is taken at the field (409 exists).
 */
const NO_KEYS: ReadonlySet<string> = new Set();

type Open = 'rename' | 'delete' | 'add' | null;

/**
 * One group: its members today with where they come from. A manual group
 * adds members (search among the active ones) and removes them; a rule
 * group shows its rule, and with core.groups.write the rule editor with
 * "Applies to N members today" before saving. The menu renames and
 * deletes the group. The roles bound to the group show by name. On a
 * phone a group with a role keeps everything that moves rights (rule,
 * members, delete) behind the notice of "only on a computer"; renaming
 * stays.
 */
export function AdminGroupPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const grants = useGrants();
  const handleError = useApiError();
  const errorText = useGroupErrorText();
  const location = useLocation();
  const navigate = useNavigate();
  const write = grantsHave(grants, RIGHT_GROUPS_WRITE);
  const desktop = useDesktopOnly('groups');
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>(null);
  const [notice, setNotice] = useState('');
  const [problem, setProblem] = useState('');

  const fetchAll = useCallback(
    async (signal?: AbortSignal): Promise<View> => {
      try {
        const group = await getGroup(id, signal);
        const [members, departments] = await Promise.all([
          listGroupMembers(id, signal),
          // Departments name the lines of a rule; a manual group needs none.
          group.kind === 'rule' ? listDepartments(signal) : Promise.resolve([]),
        ]);
        return { state: 'ready', group, members, departments };
      } catch (err) {
        const p = handleError(err);
        if (p === 'forbidden') return { state: 'forbidden' };
        if (p === 'notFound') return { state: 'notFound' };
        return { state: 'error' };
      }
    },
    [id, handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setView({ state: 'loading' });
    void fetchAll(controller.signal).then((v) => !controller.signal.aborted && setView(v));
    return () => controller.abort();
  }, [fetchAll, attempt]);

  // The notice of the page before names the group as the API has it.
  const incoming = location.state as GroupsState | null;
  const [arrived, setArrived] = useState<'created' | 'wizardDone' | null>(null);
  useEffect(() => {
    if (incoming?.notice !== 'created' && incoming?.notice !== 'wizardDone') return;
    if (incoming.id === id) setArrived(incoming.notice);
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, id, location.pathname, location.search, navigate]);
  useEffect(() => {
    if (!arrived || view.state !== 'ready') return;
    setNotice(t(`groups.notice.${arrived}`, { name: view.group.name }));
    setArrived(null);
  }, [arrived, view, t]);

  const reload = useCallback(async () => setView(await fetchAll()), [fetchAll]);
  const group = view.state === 'ready' ? view.group : null;
  const renameFields = useMemo<GroupFields>(() => ({ name: group?.name ?? '', key: group?.key ?? '' }), [group]);
  const members = view.state === 'ready' ? view.members : [];
  const inGroup = useMemo(() => new Set(members.map((m) => m.id)), [members]);

  if (view.state === 'forbidden') return <Forbidden />;

  const back = (
    <Button asChild variant="ghost" className={`self-start ${wrapButtonClass}`}>
      <Link to={GROUPS_PATH}>
        <ArrowLeft aria-hidden="true" />
        {t('groups.back')}
      </Link>
    </Button>
  );

  if (view.state !== 'ready') {
    return (
      <div className="flex max-w-3xl flex-col gap-6">
        {back}
        {view.state === 'loading' ? (
          <p role="status" className="text-body-large">
            {t('groups.loading')}
          </p>
        ) : view.state === 'notFound' ? (
          <>
            <PageHeading>{t('groups.notFoundTitle')}</PageHeading>
            <p className="text-body-large">{t('groups.notFound')}</p>
          </>
        ) : (
          <div className="flex flex-col items-start gap-3">
            <p role="alert" className="text-body-large">
              {t('groups.loadError')}
            </p>
            <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
              {t('groups.retry')}
            </Button>
          </div>
        )}
      </div>
    );
  }

  const g = view.group;
  // A group with a role moves rights: on a phone only behind the notice.
  const locked = desktop.blocked && g.roleIds.length > 0;
  const change = write && !locked;
  // Binding a role moves rights: with the right to give roles and the names of groups, and not on a phone.
  const bindRight = grantsHave(grants, RIGHT_ROLES_WRITE) && grantsHave(grants, RIGHT_GROUPS_READ);
  const name = (m: { givenName: string; familyName: string }) => t('members.list.name', { family: m.familyName, given: m.givenName });

  async function remove(m: GroupMember) {
    setNotice('');
    setProblem('');
    try {
      await removeGroupMember(g.id, m.id);
    } catch (err) {
      setProblem(errorText(err));
      return;
    }
    await reload();
    setNotice(t('groups.notice.removed', { name: name(m) }));
  }

  async function add(m: Member): Promise<string> {
    setNotice('');
    try {
      await addGroupMember(g.id, m.id);
    } catch (err) {
      return errorText(err);
    }
    setOpen(null);
    await reload();
    setNotice(t('groups.notice.added', { name: name(m) }));
    return '';
  }

  const menu: MenuAction[] = [
    { label: t('groups.action.print'), onSelect: () => navigate(groupPrintPath(g.id)) },
    ...(write
      ? [
          { label: t('groups.action.rename'), onSelect: () => setOpen('rename') },
          ...(locked ? [] : [{ label: t('groups.action.delete'), onSelect: () => setOpen('delete') }]),
        ]
      : []),
  ];

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      {back}
      <header className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col items-start gap-2">
          <PageHeading documentTitle={t('groups.detailTitle')}>{g.name}</PageHeading>
          <div className="flex flex-wrap items-center gap-2">
            <KindChip kind={g.kind} />
            <Link
              to={`${MEMBERS_PATH}?${GROUP_PARAM}=${encodeURIComponent(g.id)}`}
              className="flex min-h-12 items-center rounded-small px-2 text-label-large text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              {t('groups.inMemberList')}
            </Link>
          </div>
          <p className="text-body-large text-on-surface-variant">{t(`groups.detailIntro.${g.kind}`)}</p>
          <HelpLink href={helpHref('gruppen')}>{t('groups.help')}</HelpLink>
        </div>
        <ActionMenu label={t('groups.menuFor', { name: g.name })} actions={menu} />
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>
      <DialogError message={problem} />
      {locked && desktop.notice}

      {(g.roleIds.length > 0 || bindRight) && (
        <GroupRolesSection
          group={g}
          memberCount={members.length}
          bindable={bindRight && !desktop.blocked}
          // A group with a role has the notice at the top already; one without says it here.
          phoneLine={bindRight && !locked ? desktop.line : null}
          onChanged={async (text) => {
            await reload();
            setNotice(text);
          }}
        />
      )}

      {g.kind === 'rule' && (
        <RuleSection
          key={JSON.stringify(g.rule)}
          group={g}
          departments={view.departments}
          write={change}
          onSaved={async () => {
            await reload();
            setNotice(t('groups.notice.ruleSaved'));
          }}
        />
      )}

      <section aria-labelledby="group-members-title" className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-group-members="">
        <h2 id="group-members-title" className="text-title-large">
          {t('groups.detailMembers', { count: members.length })}
        </h2>
        {g.kind === 'manual' && change && (
          <div className="flex max-w-full flex-wrap gap-2">
            <Button className={wrapButtonClass} onClick={() => setOpen('add')}>
              <UserPlus aria-hidden="true" />
              {t('groups.addMember')}
            </Button>
            {grantsHaveSomewhere(grants, RIGHT_MEMBERS_WRITE) && (
              <Button asChild variant="outline" className={wrapButtonClass}>
                <Link to={`${MEMBERS_PATH}/neu?${GROUP_PARAM}=${encodeURIComponent(g.id)}`} data-group-add-person="">
                  {t('groups.addPerson')}
                </Link>
              </Button>
            )}
          </div>
        )}
        {members.length === 0 ? (
          <p className="text-body-large">{t(`groups.noMembers.${g.kind}`)}</p>
        ) : (
          <ul className="flex flex-col">
            {members.map((m) => (
              <li key={m.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-outline-variant py-2 last:border-b-0">
                <span className="flex min-w-0 flex-wrap items-center gap-2">
                  <Link
                    to={`${MEMBERS_PATH}/${m.id}`}
                    id={`group-member-${m.id}`}
                    className="flex min-h-12 items-center rounded-small text-body-large text-on-surface wrap-anywhere underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    {name(m)}
                  </Link>
                  <span className="text-body-medium text-on-surface-variant">{t(`groups.source.${m.source}`)}</span>
                </span>
                {change && m.source === 'manual' && (
                  <Hint name="groups.removeMember">
                    <Button variant="ghost" className={wrapButtonClass} aria-describedby={`group-member-${m.id}`} onClick={() => void remove(m)}>
                      {t('groups.remove')}
                    </Button>
                  </Hint>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      <AddMemberDialog open={open === 'add'} exclude={inGroup} onClose={() => setOpen(null)} onPick={add} />
      <GroupDialog
        open={open === 'rename'}
        title={t('groups.dialog.rename', { name: g.name })}
        initial={renameFields}
        withKind={false}
        taken={NO_KEYS}
        submitLabel={() => t('groups.dialog.save')}
        onClose={() => setOpen(null)}
        onSubmit={async (v) => {
          setNotice('');
          try {
            await updateGroup(g.id, { name: v.name, key: v.key });
          } catch (err) {
            return { field: groupErrorField(err), message: errorText(err) };
          }
          setOpen(null);
          await reload();
          setNotice(t('groups.notice.saved'));
          return { message: '' };
        }}
      />
      <ConfirmDialog
        open={open === 'delete'}
        title={t('groups.dialog.delete', { name: g.name })}
        text={t(`groups.dialog.deleteText.${g.kind}`)}
        confirmLabel={t('groups.action.delete')}
        onClose={() => setOpen(null)}
        onConfirm={async () => {
          try {
            await deleteGroup(g.id);
          } catch (err) {
            return errorText(err);
          }
          const state: GroupsState = { notice: 'deleted' };
          navigate(GROUPS_PATH, { state });
          return '';
        }}
      />
    </div>
  );
}

/** "Add member": a search among the active members not yet in the group; a click adds one. */
function AddMemberDialog({
  open,
  exclude,
  onClose,
  onPick,
}: {
  open: boolean;
  exclude: ReadonlySet<string>;
  onClose: () => void;
  onPick: (m: Member) => Promise<string>;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (open) setError('');
  }, [open]);

  async function pick(m: Member) {
    if (busy) return;
    setBusy(true);
    try {
      setError(await onPick(m));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('groups.addMemberTitle')} onClose={onClose}>
      <div className="flex flex-col gap-4">
        {open && <AddMemberPicker exclude={exclude} onPick={(m) => void pick(m)} />}
        <DialogError message={error} />
        <div className="flex justify-end">
          <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
            {t('departments.dialog.cancel')}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function AddMemberPicker({ exclude, onPick }: { exclude: ReadonlySet<string>; onPick: (m: Member) => void }) {
  const { members, retry } = useActiveMembers();
  return <MemberPicker members={members} onRetry={retry} exclude={exclude} onPick={onPick} />;
}

/**
 * The rule of a rule group. Without core.groups.write it is listed; with
 * it the editor, the preview and "Save rule".
 */
function RuleSection({
  group,
  departments,
  write,
  onSaved,
}: {
  group: Group;
  departments: Department[];
  write: boolean;
  onSaved: () => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useGroupErrorText();
  const titleId = useId();
  const [lines, setLines] = useState<DraftLine[]>(() => (group.rule.length > 0 ? group.rule.map(draftLine) : [draftLine()]));
  const [errors, setErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const rule = ruleOf(lines);
  const preview = useRulePreview(write ? rule : null);
  const nodes = useMemo(() => flatten(buildTree(departments, i18n.language)), [departments, i18n.language]);
  const changed = rule === null || JSON.stringify(rule) !== JSON.stringify(group.rule);

  async function save() {
    if (busy) return;
    setMessage('');
    if (!rule) {
      setErrors(Object.fromEntries(lines.filter((l) => !l.departmentId).map((l) => [l.key, t('groups.rule.departmentRequired')])));
      return;
    }
    setBusy(true);
    try {
      await updateGroup(group.id, { rule });
    } catch (err) {
      const text = errorText(err);
      const { byLine, general } = lineErrors(err instanceof ApiError ? err.fields : {}, lines, text);
      setErrors(byLine);
      setMessage(general);
      setBusy(false);
      return;
    }
    setBusy(false);
    await onSaved();
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-group-rule="">
      <h2 id={titleId} className="text-title-large">
        {t('groups.rule.title')}
      </h2>
      <Description className="text-body-medium text-on-surface-variant">{t('groups.rule.intro')}</Description>
      {write ? (
        <>
          <GroupRuleEditor
            departments={departments}
            lines={lines}
            onChange={(l) => {
              setLines(l);
              setErrors({});
              setMessage('');
            }}
            errors={errors}
          />
          <PreviewLine preview={preview} />
          <DialogError message={message} />
          <Button className={`self-start ${wrapButtonClass}`} aria-disabled={busy || !changed || undefined} onClick={() => changed && void save()}>
            {t('groups.rule.save')}
          </Button>
        </>
      ) : (
        <ul className="flex list-disc flex-col gap-1 ps-6 text-body-large">
          {group.rule.map((l, i) => {
            const node = nodes.find((n) => n.department.id === l.departmentId);
            const fee = node?.department.feeTypes.find((f) => f.id === l.feeTypeId)?.name;
            const dept = node ? pathText(node.path) : t('departments.member.unknownDepartment');
            return (
              <li key={i} className="wrap-anywhere">
                {l.subtree
                  ? t('groups.rule.textSubtree', { department: dept })
                  : fee
                    ? t('groups.rule.textFee', { department: dept, fee })
                    : t('groups.rule.text', { department: dept })}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

type RolesOfClub = { state: 'loading' } | { state: 'error' } | { state: 'ready'; roles: Role[] };

/**
 * "Roles of this group". With core.roles.read the names, linked; without
 * only how many. With core.roles.write and core.groups.read (and not on a
 * phone) "Funktion verbinden" and "Trennen" each, with the confirmation of
 * the person and, when the core asks for it, of the reach; the core
 * decides (admin never, only roles whose rights one holds).
 */
function GroupRolesSection({
  group,
  memberCount,
  bindable,
  phoneLine,
  onChanged,
}: {
  group: GroupDetail;
  memberCount: number;
  bindable: boolean;
  /** On a phone: the line of "only on a computer" in place of "Funktion verbinden". */
  phoneLine: ReactNode;
  /** Loads the group again and announces text. */
  onChanged: (text: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const errorText = useBindErrorText();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const { withReach, dialog: reachDialog } = useReachConfirm();
  const titleId = useId();
  const read = grantsHave(grants, RIGHT_ROLES_READ);
  const edit = grantsHave(grants, RIGHT_ROLES_WRITE);
  const [roles, setRoles] = useState<RolesOfClub>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [binding, setBinding] = useState(false);
  const [releasing, setReleasing] = useState<Role | null>(null);
  const roleIds = group.roleIds;

  useEffect(() => {
    if (!read) return;
    const controller = new AbortController();
    setRoles({ state: 'loading' });
    listRoles(controller.signal).then(
      (list) => !controller.signal.aborted && setRoles({ state: 'ready', roles: list }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setRoles({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [read, attempt, handleError]);

  const byId = roles.state === 'ready' ? new Map(roles.roles.map((r) => [r.id, r])) : new Map<string, Role>();
  const canBind = bindable && read && roles.state === 'ready';
  const candidates = roles.state === 'ready' ? roles.roles.filter((r) => !isAdminRole(r) && !roleIds.includes(r.id)) : [];

  async function bind(role: Role): Promise<string> {
    try {
      await withReauth(() => withReach((n) => bindGroup(role.id, group.id, n)));
    } catch (err) {
      return errorText(err);
    }
    setBinding(false);
    await onChanged(t('groups.roles.bind.bound', { role: role.name }));
    return '';
  }

  async function release(role: Role): Promise<string> {
    try {
      await withReauth(() => unbindGroup(role.id, group.id));
    } catch (err) {
      return errorText(err);
    }
    setReleasing(null);
    await onChanged(t('groups.roles.bind.released', { role: role.name }));
    return '';
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-group-roles="">
      <h2 id={titleId} className="text-title-large">
        {t('groups.roles.title')}
      </h2>
      <Description className="text-body-medium text-on-surface-variant">{t(bindable ? 'groups.roles.bind.intro' : 'groups.roles.intro')}</Description>
      {!read ? (
        <p className="text-body-large" data-group-roles-count="">
          {t('groups.roles.count', { count: roleIds.length })}
        </p>
      ) : roles.state === 'loading' ? (
        <p role="status" className="text-body-medium">
          {t('groups.roles.loading')}
        </p>
      ) : roles.state === 'error' ? (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium">
            {t('groups.roles.loadError')}
          </p>
          <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('groups.retry')}
          </Button>
        </div>
      ) : roleIds.length === 0 ? (
        <p className="text-body-large" data-group-roles-none="">
          {t('groups.roles.bind.none')}
        </p>
      ) : (
        <ul className="flex flex-col">
          {roleIds.map((id) => {
            const role = byId.get(id);
            return (
              <li key={id} className="flex flex-wrap items-center justify-between gap-2 border-b border-outline-variant last:border-b-0">
                {role === undefined ? (
                  <span className="flex min-h-12 items-center text-body-large text-on-surface-variant" data-group-role={id}>
                    {t('groups.roles.unknown')}
                  </span>
                ) : (
                  <Link
                    to={edit ? roleEditPath(id) : ROLES_PATH}
                    id={`group-role-${id}`}
                    className="flex min-h-12 items-center rounded-small text-body-large text-primary wrap-anywhere underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
                    data-group-role={id}
                  >
                    {role.name}
                  </Link>
                )}
                {canBind && role && (
                  <Hint name="groups.releaseRole">
                    <Button type="button" variant="ghost" className={wrapButtonClass} aria-describedby={`group-role-${id}`} onClick={() => setReleasing(role)}>
                      {t('groups.roles.bind.release')}
                    </Button>
                  </Hint>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {canBind && (
        <Button type="button" variant="outline" className={`self-start ${wrapButtonClass}`} onClick={() => setBinding(true)} data-group-bind="">
          {t('groups.roles.bind.open')}
        </Button>
      )}
      {phoneLine}
      <HelpLink href={helpHref('gruppen', 'rollen')}>{t('groups.roles.help')}</HelpLink>
      <BindRoleDialog
        open={binding}
        candidates={candidates}
        mayBind={(r) => grants.state === 'ready' && mayManage(grants.grants, r)}
        missingOf={(r) => (grants.state === 'ready' && !grants.grants.admin ? r.rights.filter((x) => !grants.grants.rights.has(x)) : [])}
        memberCount={memberCount}
        rule={group.kind === 'rule'}
        onClose={() => setBinding(false)}
        onBind={bind}
      />
      <ConfirmDialog
        open={releasing !== null}
        title={releasing ? t('groups.roles.bind.releaseTitle', { role: releasing.name }) : ''}
        text={releasing ? t('groups.roles.bind.releaseText', { count: memberCount, role: releasing.name, group: group.name }) : ''}
        confirmLabel={t('groups.roles.bind.release')}
        onClose={() => setReleasing(null)}
        onConfirm={() => (releasing ? release(releasing) : Promise.resolve(''))}
      />
      {reauthDialog}
      {reachDialog}
    </section>
  );
}

/**
 * "Funktion verbinden": the roles of the club as cards with what they let
 * someone do, without administration and without those bound already. A
 * role the account may not give says why and cannot be chosen.
 */
function BindRoleDialog({
  open,
  candidates,
  mayBind,
  missingOf,
  memberCount,
  rule,
  onClose,
  onBind,
}: {
  open: boolean;
  candidates: Role[];
  mayBind: (r: Role) => boolean;
  /** The rights of the role the account lacks: why it may not bind it. */
  missingOf: (r: Role) => string[];
  memberCount: number;
  rule: boolean;
  onClose: () => void;
  onBind: (r: Role) => Promise<string>;
}) {
  const { t } = useTranslation();
  const sentences = useRightSentences();
  const name = useId();
  const [chosen, setChosen] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) {
      setChosen('');
      setError('');
    }
  }, [open]);

  const chosenRole = candidates.find((r) => r.id === chosen);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const role = candidates.find((r) => r.id === chosen);
    if (!role) {
      setError(t('groups.roles.bind.chooseRequired'));
      return;
    }
    setBusy(true);
    try {
      setError(await onBind(role));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('groups.roles.bind.title')} onClose={onClose}>
      {candidates.length === 0 ? (
        <div className="flex flex-col gap-4">
          <p className="text-body-medium">{t('groups.roles.bind.noCandidates')}</p>
          <div className="flex justify-end">
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
              {t('departments.dialog.cancel')}
            </Button>
          </div>
        </div>
      ) : (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4" data-bind-role="">
          <fieldset className="flex flex-col gap-3">
            <legend className="mb-2 text-body-medium">{t('groups.roles.bind.choose')}</legend>
            {candidates.map((r) => {
              const allowed = mayBind(r);
              const missing = allowed ? [] : missingOf(r);
              const reasonId = `${name}-${r.id}-reason`;
              return (
                <label key={r.id} className={cardClass(chosen === r.id, !allowed)} data-bind-card={r.id}>
                  <input
                    type="radio"
                    name={name}
                    value={r.id}
                    checked={chosen === r.id}
                    disabled={!allowed}
                    aria-describedby={allowed ? undefined : reasonId}
                    onChange={() => {
                      setChosen(r.id);
                      setError('');
                    }}
                    className={choiceInputClass}
                  />
                  <span className="flex min-w-0 flex-col gap-1">
                    <span className={`text-title-medium wrap-anywhere ${allowed ? '' : 'opacity-38'}`}>{r.name}</span>
                    {r.rights.length > 0 && (
                      <span className="flex flex-col gap-1">
                        <span className="text-label-large text-on-surface-variant">{t('roles.functions.can')}</span>
                        <RightSentenceList groups={sentences.groupedSentences(r.rights)} />
                      </span>
                    )}
                    {!allowed && (
                      <span id={reasonId} className="flex flex-col gap-1 text-body-small text-on-surface-variant" data-bind-missing="">
                        {missing.length > 0 ? (
                          <>
                            <span>{t('groups.roles.bind.missing')}</span>
                            <RightSentenceList groups={sentences.groupedSentences(missing)} />
                          </>
                        ) : (
                          t('roles.reason.missingRights')
                        )}
                      </span>
                    )}
                  </span>
                </label>
              );
            })}
          </fieldset>
          <p className="text-body-medium" data-bind-reach="">
            {chosenRole
              ? t('groups.roles.bind.reachRole', { count: memberCount, role: chosenRole.name })
              : t('groups.roles.bind.reach', { count: memberCount })}
            {rule && ` ${t('groups.roles.bind.reachRule')}`}
          </p>
          <DialogError message={error} />
          <DialogButtons submitLabel={t('groups.roles.bind.submit')} onCancel={onClose} busy={busy} />
        </form>
      )}
    </Dialog>
  );
}
