import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ActionMenu, type MenuAction } from '@/components/action-menu';
import { ConfirmDialog, DialogError } from '@/components/department-dialogs';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { GroupDialog, type GroupFields } from '@/components/group-dialogs';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { StructureTabs } from '@/components/structure-tabs';
import { wrapButtonClass } from '@/components/wrap-button';
import { listDepartments } from '@/lib/departments';
import { grantsHave, useGrants } from '@/lib/grants-context';
import {
  createGroup,
  deleteGroup,
  getGroup,
  GROUP_PARAM,
  groupErrorField,
  GROUPS_PATH,
  GROUPS_WIZARD_PATH,
  handOverGroupName,
  listGroups,
  readGroupsWizard,
  RIGHT_GROUPS_WRITE,
  saveGroupsWizard,
  updateGroup,
  useGroupErrorText,
  type Group,
  type GroupKind,
} from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

type View = { state: 'loading' } | { state: 'ready'; list: Group[] } | { state: 'forbidden' } | { state: 'error' };

type Open = { kind: 'create' } | { kind: 'rename'; group: Group } | { kind: 'delete'; group: Group } | null;

/**
 * Router state of a link to the groups pages: a notice with the id of its
 * group, and what the assistant starts with. Never a name: router state
 * ends up in the browser's session history, and a group name can hint at
 * health. The page reads the name from the API.
 */
export interface GroupsState {
  notice?: 'deleted' | 'created' | 'wizardDone';
  id?: string;
  /**
   * "New group" with "By rule": the assistant continues at the rule; the
   * name comes by handOverGroupName, the key is suggested from it again,
   * as it could hint at the name.
   */
  start?: { kind: GroupKind };
}

/** The kind of a group as a chip. */
export function KindChip({ kind }: { kind: GroupKind }) {
  const { t } = useTranslation();
  return (
    <span
      className={cn(
        'rounded-small px-2 py-0.5 text-label-large',
        kind === 'rule' ? 'bg-tertiary-container text-on-tertiary-container' : 'bg-secondary-container text-on-secondary-container',
      )}
    >
      {t(`groups.kind.${kind}`)}
    </span>
  );
}

/**
 * Groups of the club with their kind and the number of members today,
 * linked to the member list filtered by the group. With
 * core.groups.write: "New group", rename (name and key) and delete
 * (asked once more, Cancel focused). An empty page offers the assistant,
 * until "Not now" in this browser; the menu of the page starts it again.
 * On a phone, deleting a group with a role shows the notice of "only on
 * a computer" instead of the question.
 */
export function AdminGroupsPage() {
  const { t } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const errorText = useGroupErrorText();
  const location = useLocation();
  const navigate = useNavigate();
  const write = grantsHave(grants, RIGHT_GROUPS_WRITE);
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>(null);
  const [notice, setNotice] = useState('');
  const [hint, setHint] = useState(() => readGroupsWizard() !== 'dismissed');
  const hasDepartments = useHasDepartments(write);
  const desktop = useDesktopOnly('groups');
  const [locked, setLocked] = useState(false);
  const [problem, setProblem] = useState('');
  // Opened anyway: the notice and its sentence are done.
  useEffect(() => {
    if (desktop.blocked || !locked) return;
    setLocked(false);
    setNotice('');
  }, [desktop.blocked, locked]);

  useEffect(() => {
    const controller = new AbortController();
    setView({ state: 'loading' });
    listGroups(controller.signal).then(
      (list) => !controller.signal.aborted && setView({ state: 'ready', list }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setView({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setView({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError]);

  const incoming = location.state as GroupsState | null;
  useEffect(() => {
    if (incoming?.notice !== 'deleted') return;
    setNotice(t('groups.notice.deleted'));
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, location.pathname, location.search, navigate, t]);

  const reload = useCallback(async () => {
    try {
      setView({ state: 'ready', list: await listGroups() });
    } catch (err) {
      if (handleError(err) !== 'unauthenticated') setView({ state: 'error' });
    }
  }, [handleError]);

  const list = view.state === 'ready' ? view.list : [];
  const taken = useMemo(() => new Set(list.map((g) => g.key)), [list]);
  const takenOthers = useMemo(
    () => new Set(list.filter((g) => open?.kind !== 'rename' || g.id !== open.group.id).map((g) => g.key)),
    [list, open],
  );
  const emptyFields = useMemo<GroupFields>(() => ({ name: '', key: '' }), []);
  const renameFields = useMemo<GroupFields>(
    () => (open?.kind === 'rename' ? { name: open.group.name, key: open.group.key } : emptyFields),
    [open, emptyFields],
  );

  if (view.state === 'forbidden') return <Forbidden />;

  /** Deleting a group with a role takes rights away: on a phone the notice comes instead. */
  async function requestDelete(group: Group) {
    setNotice('');
    setProblem('');
    setLocked(false);
    if (desktop.blocked) {
      try {
        if ((await getGroup(group.id)).roleIds.length > 0) {
          setLocked(true);
          setNotice(t('groups.roles.lockedDelete', { name: group.name }));
          return;
        }
      } catch (err) {
        setProblem(errorText(err));
        return;
      }
    }
    setOpen({ kind: 'delete', group });
  }

  function later(state: 'later' | 'dismissed') {
    saveGroupsWizard(state);
    setHint(false);
  }

  const pageMenu: MenuAction[] = [
    { label: t(list.length > 0 ? 'groups.startWizardMore' : 'groups.startWizard'), onSelect: () => navigate(GROUPS_WIZARD_PATH) },
  ];

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <StructureTabs />
      <header className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-2">
          <PageHeading>{t('groups.title')}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t('groups.intro')}</p>
          <HelpLink href={helpHref('gruppen')}>{t('groups.help')}</HelpLink>
        </div>
        {write && <ActionMenu label={t('groups.pageMenu')} actions={pageMenu} />}
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>
      <DialogError message={problem} />
      {locked && desktop.notice}

      {view.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('groups.loading')}
        </p>
      )}

      {view.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('groups.loadError')}
          </p>
          <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('groups.retry')}
          </Button>
        </div>
      )}

      {view.state === 'ready' && (
        <>
          {write && (
            <Button className={`self-start ${wrapButtonClass}`} onClick={() => setOpen({ kind: 'create' })}>
              <Plus aria-hidden="true" />
              {t('groups.add')}
            </Button>
          )}
          {list.length === 0 && (
            <p className="rounded-large bg-surface-container-low p-4 text-body-large">{t(write ? 'groups.emptyWrite' : 'groups.empty')}</p>
          )}
          {list.length === 0 && write && hint && (
            <section
              aria-labelledby="groups-wizard-hint"
              className="flex flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
              data-groups-wizard-hint=""
            >
              <h2 id="groups-wizard-hint" className="text-title-medium">
                {t('groups.hint.title')}
              </h2>
              <p className="text-body-large">{t('groups.hint.text')}</p>
              <div className="flex max-w-full flex-wrap gap-2">
                <Button asChild className={wrapButtonClass}>
                  <Link to={GROUPS_WIZARD_PATH} aria-describedby="groups-wizard-hint">
                    {t('groups.hint.start')}
                  </Link>
                </Button>
                <Button variant="ghost" className={wrapButtonClass} aria-describedby="groups-wizard-hint" onClick={() => later('later')}>
                  {t('groups.later')}
                </Button>
                <Button variant="ghost" className={wrapButtonClass} aria-describedby="groups-wizard-hint" onClick={() => later('dismissed')}>
                  {t('groups.notNow')}
                </Button>
              </div>
            </section>
          )}
          {list.length > 0 && (
            <ul className="flex flex-col gap-3">
              {list.map((g) => (
                <GroupItem key={g.id} group={g} write={write} onOpen={(o) => (o?.kind === 'delete' ? void requestDelete(o.group) : setOpen(o))} />
              ))}
            </ul>
          )}
        </>
      )}

      <GroupDialog
        open={open?.kind === 'create'}
        title={t('groups.dialog.create')}
        initial={emptyFields}
        withKind
        taken={taken}
        ruleBlocked={hasDepartments === false ? t('groups.kind.ruleBlocked') : undefined}
        submitLabel={(kind) => t(kind === 'rule' ? 'groups.dialog.toRule' : 'groups.dialog.createSubmit')}
        onClose={() => setOpen(null)}
        onSubmit={async (v, kind) => {
          if (kind === 'rule') {
            // A rule group needs its rule before it can exist: the assistant asks for it.
            handOverGroupName(v.name);
            const state: GroupsState = { start: { kind } };
            navigate(GROUPS_WIZARD_PATH, { state });
            return { message: '' };
          }
          setNotice('');
          try {
            const g = await createGroup({ name: v.name, key: v.key, kind });
            const state: GroupsState = { notice: 'created', id: g.id };
            navigate(`${GROUPS_PATH}/${g.id}`, { state });
            return { message: '' };
          } catch (err) {
            return { field: groupErrorField(err), message: errorText(err) };
          }
        }}
      />
      <GroupDialog
        open={open?.kind === 'rename'}
        title={open?.kind === 'rename' ? t('groups.dialog.rename', { name: open.group.name }) : ''}
        initial={renameFields}
        withKind={false}
        taken={takenOthers}
        submitLabel={() => t('groups.dialog.save')}
        onClose={() => setOpen(null)}
        onSubmit={async (v) => {
          if (open?.kind !== 'rename') return { message: '' };
          setNotice('');
          try {
            await updateGroup(open.group.id, { name: v.name, key: v.key });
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
        open={open?.kind === 'delete'}
        title={open?.kind === 'delete' ? t('groups.dialog.delete', { name: open.group.name }) : ''}
        text={open?.kind === 'delete' ? t(`groups.dialog.deleteText.${open.group.kind}`) : ''}
        confirmLabel={t('groups.action.delete')}
        onClose={() => setOpen(null)}
        onConfirm={async () => {
          if (open?.kind !== 'delete') return '';
          setNotice('');
          try {
            await deleteGroup(open.group.id);
          } catch (err) {
            return errorText(err);
          }
          setOpen(null);
          await reload();
          setNotice(t('groups.notice.deleted'));
          return '';
        }}
      />
    </div>
  );
}

/** Whether the club has a department (needed for a rule group); undefined while unknown. */
export function useHasDepartments(enabled: boolean): boolean | undefined {
  const [has, setHas] = useState<boolean | undefined>(undefined);
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    listDepartments(controller.signal).then(
      (list) => !controller.signal.aborted && setHas(list.length > 0),
      // Unknown: the core refuses a rule without departments anyway.
      () => undefined,
    );
    return () => controller.abort();
  }, [enabled]);
  return has;
}

function GroupItem({ group: g, write, onOpen }: { group: Group; write: boolean; onOpen: (o: Open) => void }) {
  const { t } = useTranslation();
  const actions: MenuAction[] = [
    { label: t('groups.action.rename'), onSelect: () => onOpen({ kind: 'rename', group: g }) },
    { label: t('groups.action.delete'), onSelect: () => onOpen({ kind: 'delete', group: g }) },
  ];
  return (
    <li className="flex flex-col gap-2 rounded-large bg-surface-container-low p-3 medium:p-4" data-group={g.id}>
      <div className="flex items-center justify-between gap-2">
        <h2 className="min-w-0 text-title-medium wrap-anywhere">
          <Link
            to={`${GROUPS_PATH}/${g.id}`}
            className="flex min-h-12 items-center rounded-small text-on-surface underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            {g.name}
          </Link>
        </h2>
        {write && <ActionMenu label={t('groups.menuFor', { name: g.name })} actions={actions} />}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <KindChip kind={g.kind} />
        <Link
          to={`${MEMBERS_PATH}?${GROUP_PARAM}=${encodeURIComponent(g.id)}`}
          aria-label={t('groups.membersLink', { count: g.count, name: g.name })}
          className="flex min-h-12 items-center rounded-small px-2 text-label-large text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          {t('groups.members', { count: g.count })}
        </Link>
      </div>
    </li>
  );
}
