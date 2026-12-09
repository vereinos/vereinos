import { useCallback, useEffect, useId, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ActionMenu, type MenuAction } from '@/components/action-menu';
import { ConfirmDialog, DialogError } from '@/components/department-dialogs';
import { useDesktopOnly } from '@/components/desktop-only';
import { Dialog } from '@/components/dialog';
import { Forbidden } from '@/components/forbidden';
import { GroupDialog, type GroupFields } from '@/components/group-dialogs';
import { draftLine, GroupRuleEditor, lineErrors, PreviewLine, ruleOf, useRulePreview, type DraftLine } from '@/components/group-rule-editor';
import { HelpLink } from '@/components/help-link';
import { MemberPicker, useActiveMembers } from '@/components/member-picker';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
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
  RIGHT_GROUPS_WRITE,
  updateGroup,
  useGroupErrorText,
  type Group,
  type GroupDetail,
  type GroupMember,
} from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH, type Member } from '@/lib/members';
import { listRoles, RIGHT_MEMBERS_WRITE, RIGHT_ROLES_READ, RIGHT_ROLES_WRITE, roleEditPath, ROLES_PATH } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { KindChip, type GroupsState } from './admin-groups';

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

      {g.roleIds.length > 0 && <GroupRolesSection roleIds={g.roleIds} />}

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
                  <Button variant="ghost" className={wrapButtonClass} aria-describedby={`group-member-${m.id}`} onClick={() => void remove(m)}>
                    {t('groups.remove')}
                  </Button>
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
      <p className="text-body-medium text-on-surface-variant">{t('groups.rule.intro')}</p>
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

type RoleNames = { state: 'loading' } | { state: 'error' } | { state: 'ready'; names: Map<string, string> };

/**
 * "Roles of this group": read only, binding happens on the page of the
 * role. With core.roles.read the names, linked; without only how many.
 */
function GroupRolesSection({ roleIds }: { roleIds: string[] }) {
  const { t } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const titleId = useId();
  const read = grantsHave(grants, RIGHT_ROLES_READ);
  const edit = grantsHave(grants, RIGHT_ROLES_WRITE);
  const [roles, setRoles] = useState<RoleNames>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!read) return;
    const controller = new AbortController();
    setRoles({ state: 'loading' });
    listRoles(controller.signal).then(
      (list) => !controller.signal.aborted && setRoles({ state: 'ready', names: new Map(list.map((r) => [r.id, r.name])) }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setRoles({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [read, attempt, handleError]);

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-group-roles="">
      <h2 id={titleId} className="text-title-large">
        {t('groups.roles.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('groups.roles.intro')}</p>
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
      ) : (
        <ul className="flex flex-col">
          {roleIds.map((id) => {
            const name = roles.names.get(id);
            return (
              <li key={id} className="border-b border-outline-variant last:border-b-0">
                {name === undefined ? (
                  <span className="flex min-h-12 items-center text-body-large text-on-surface-variant" data-group-role={id}>
                    {t('groups.roles.unknown')}
                  </span>
                ) : (
                  <Link
                    to={edit ? roleEditPath(id) : ROLES_PATH}
                    className="flex min-h-12 items-center rounded-small text-body-large text-primary wrap-anywhere underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
                    data-group-role={id}
                  >
                    {name}
                  </Link>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <HelpLink href={helpHref('gruppen', 'rollen')}>{t('groups.roles.help')}</HelpLink>
    </section>
  );
}
