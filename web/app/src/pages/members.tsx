import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { MemberFieldsHint } from '@/components/member-fields-hint';
import { SelectField } from '@/components/member-departments';
import { PageHeading } from '@/components/page-heading';
import {
  filterMembers,
  formatDate,
  isStatusFilter,
  listAllMembers,
  MEMBERS_PATH,
  sortMembers,
  STATUS_FILTERS,
  type Member,
  type StatusFilter,
} from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';
import { grantsHave, useGrants, type GrantsState } from '@/lib/grants-context';
import { hasRightSomewhere, RIGHT_MEMBERS_READ, RIGHT_MEMBERS_WRITE, scopeOf } from '@/lib/roles';
import { GROUP_PARAM, listGroups, memberIdsInGroup, RIGHT_GROUPS_READ, type Group } from '@/lib/groups';
import {
  buildTree,
  DEPARTMENT_PARAM,
  flatten,
  listDepartments,
  memberIdsIn,
  pathText,
  SUBTREE_PARAM,
  type TreeNode,
} from '@/lib/departments';

/** Rows shown at first and added by "show more"; keeps the DOM small. */
export const STEP = 50;

type ListState =
  | { state: 'loading' }
  | { state: 'ready'; members: Member[]; truncated: boolean }
  | { state: 'forbidden' }
  | { state: 'error' };

/** Cross-page notices (router state). They never carry names. */
export type MembersNotice = 'created' | 'erased';

/** Second line of a row and of the detail page: since, leaving on, left on. */
export function MemberDates({ member }: { member: Member }) {
  const { t, i18n } = useTranslation();
  const date = (iso: string) => formatDate(iso, i18n.language);
  if (member.leftOn && member.status === 'left') {
    return <>{t('members.dates.left', { date: date(member.leftOn) })}</>;
  }
  if (member.leftOn) return <>{t('members.dates.leaving', { date: date(member.leftOn) })}</>;
  return <>{t('members.dates.since', { date: date(member.joinedOn) })}</>;
}

/**
 * The departments where the account reads members only within a scope
 * (each with its sub-departments); [] when it reads them club-wide or the
 * rights are not known. The core filters; the page only leaves out what
 * a scope cannot ask for (former members, groups, writing).
 */
export function useMembersScope(grants: GrantsState): readonly string[] {
  return grants.state === 'ready' ? scopeOf(grants.grants, RIGHT_MEMBERS_READ) : NO_SCOPE;
}
const NO_SCOPE: readonly string[] = [];

/**
 * The departments where the account writes members only within a scope
 * (each with its sub-departments); [] when it writes them club-wide, not
 * at all or the rights are not known. Reading and writing scope may differ;
 * the core checks either way.
 */
export function useMembersWriteScope(grants: GrantsState): readonly string[] {
  return grants.state === 'ready' ? scopeOf(grants.grants, RIGHT_MEMBERS_WRITE) : NO_SCOPE;
}

export function MembersPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const grants = useGrants();
  const scope = useMembersScope(grants);
  const scoped = scope.length > 0;
  const status: StatusFilter = !scoped && isStatusFilter(params.get('status')) ? (params.get('status') as StatusFilter) : 'active';
  const groupsRead = grantsHave(grants, RIGHT_GROUPS_READ);
  // One of the two filters at a time; the core refuses both together.
  const group = groupsRead ? (params.get(GROUP_PARAM) ?? '') : '';
  const department = group ? '' : (params.get(DEPARTMENT_PARAM) ?? '');
  const subtree = params.get(SUBTREE_PARAM) !== '0';
  const inDepartment = useFilterMembers(department, subtree, scoped);
  const inGroup = useGroupMembers(group);
  const departments = useDepartmentOptions();
  const groups = useGroupOptions(groupsRead);
  const narrowed = department ? inDepartment : group ? inGroup : null;

  const [list, setList] = useState<ListState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [shown, setShown] = useState(STEP);
  const [notice, setNotice] = useState('');
  const listRef = useRef<HTMLUListElement>(null);
  const focusRow = useRef<number | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setList({ state: 'loading' });
    // Within a scope only current members: former ones need the right club-wide.
    listAllMembers(controller.signal, scoped ? 'active' : 'all').then(
      ({ members, truncated }) => {
        if (!controller.signal.aborted) setList({ state: 'ready', members, truncated });
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setList({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setList({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError, scoped]);

  // Shows a notice from the previous page once, after the live region exists,
  // and drops it from the history entry so a reload does not repeat it.
  const incoming = (location.state as { notice?: MembersNotice } | null)?.notice;
  useEffect(() => {
    if (incoming !== 'created' && incoming !== 'erased') return;
    setNotice(t(`members.notice.${incoming}`));
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, location.pathname, location.search, navigate, t]);

  const sorted = useMemo(
    () => (list.state === 'ready' ? sortMembers(list.members, i18n.language) : []),
    [list, i18n.language],
  );
  const filtered = useMemo(() => {
    const byStatus = filterMembers(sorted, status);
    if (!narrowed) return byStatus;
    return narrowed.state === 'ready' ? byStatus.filter((m) => narrowed.ids.has(m.id)) : [];
  }, [sorted, status, narrowed]);
  const visible = filtered.slice(0, shown);

  useEffect(() => {
    if (focusRow.current === null) return;
    listRef.current?.querySelectorAll<HTMLAnchorElement>(':scope > li > a')[focusRow.current]?.focus();
    focusRow.current = null;
  }, [shown]);

  /** Sets or (with '') drops search parameters, keeping the others. */
  function setFilter(changes: Record<string, string>) {
    setShown(STEP);
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(changes)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    setParams(next, { replace: true });
  }

  function chooseFilter(next: StatusFilter) {
    setFilter({ status: next === 'active' ? '' : next });
  }

  function showMore() {
    focusRow.current = shown;
    setShown((n) => n + STEP);
  }

  function countText(): string {
    if (department && inDepartment.state === 'loading') return t('departments.filter.loading');
    if (group && inGroup.state === 'loading') return t('groups.filter.loading');
    if (filtered.length === 0) return narrowed ? t('departments.filter.empty') : t(`members.list.emptyFilter.${status}`);
    if (visible.length < filtered.length) return t('members.list.countPartial', { shown: visible.length, total: filtered.length });
    return t('members.list.count', { count: filtered.length });
  }

  if (list.state === 'forbidden') return <Forbidden />;

  // The top departments of the scope: the others are their sub-departments.
  // The filter beside the list names all of them.
  const scopeNames = departments
    .filter((n) => scope.includes(n.department.id) && !(n.department.parentId && scope.includes(n.department.parentId)))
    .map((n) => pathText(n.path));

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <PageHeading>{t('members.list.title')}</PageHeading>
        {(grants.state !== 'ready' || hasRightSomewhere(grants.grants, RIGHT_MEMBERS_WRITE)) && (
          <Button asChild>
            <Link to={`${MEMBERS_PATH}/neu`}>
              <UserPlus aria-hidden="true" />
              {t('members.list.add')}
            </Link>
          </Button>
        )}
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>

      {scoped && (
        <p role="note" className="rounded-large bg-secondary-container p-4 text-body-medium text-on-secondary-container" data-members-scope="">
          {scopeNames.length > 0
            ? t('members.scope.names', { names: new Intl.ListFormat(i18n.language, { type: 'conjunction' }).format(shortList(scopeNames, (count) => t('members.scope.more', { count }))) })
            : t('members.scope.some')}
        </p>
      )}

      <MemberFieldsHint />

      {!scoped && <StatusFilterButtons value={status} onChange={chooseFilter} />}

      <div className="flex flex-col gap-4 medium:flex-row medium:items-start">
        {(departments.length > 0 || department) && (
          <DepartmentFilter
            nodes={departments}
            value={department}
            subtree={subtree}
            onChange={(id, sub) => setFilter({ [DEPARTMENT_PARAM]: id, [SUBTREE_PARAM]: id && !sub ? '0' : '', [GROUP_PARAM]: '' })}
          />
        )}
        {groupsRead && (groups.length > 0 || group) && (
          <GroupFilter
            groups={groups}
            value={group}
            onChange={(id) => setFilter({ [GROUP_PARAM]: id, [DEPARTMENT_PARAM]: '', [SUBTREE_PARAM]: '' })}
          />
        )}
      </div>
      {department && inDepartment.state === 'error' && (
        <p role="alert" className="text-body-large">
          {t('departments.filter.error')}
        </p>
      )}
      {group && inGroup.state === 'error' && (
        <p role="alert" className="text-body-large">
          {t('groups.filter.error')}
        </p>
      )}

      {list.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('members.list.loading')}
        </p>
      )}

      {list.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('members.list.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {list.state === 'ready' && list.truncated && (
        <p role="note" className="rounded-large bg-tertiary-container p-4 text-body-medium text-on-tertiary-container">
          {t('members.list.truncated', { n: new Intl.NumberFormat(i18n.language).format(list.members.length) })}
        </p>
      )}

      {list.state === 'ready' && list.members.length === 0 && scoped && <p className="text-body-large">{t('members.scope.empty')}</p>}

      {list.state === 'ready' && list.members.length === 0 && !scoped && (
        <section className="flex flex-col items-start gap-4 rounded-large bg-surface-container-low p-4">
          <p className="text-body-large">{t('members.list.empty')}</p>
          <Button asChild>
            <Link to={`${MEMBERS_PATH}/neu`}>
              <UserPlus aria-hidden="true" />
              {t('members.list.addFirst')}
            </Link>
          </Button>
        </section>
      )}

      {list.state === 'ready' && list.members.length > 0 && (
        <>
          <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant">
            {countText()}
          </p>
          {visible.length > 0 && (
            <ul ref={listRef} aria-label={t('members.list.title')} className="flex flex-col">
              {visible.map((m) => (
                <li key={m.id} className="border-b border-outline-variant last:border-b-0">
                  <Link
                    to={`${MEMBERS_PATH}/${m.id}`}
                    state={{ status }}
                    className="flex min-h-18 flex-col justify-center gap-0.5 rounded-small px-4 py-2 hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring expanded:flex-row expanded:items-center expanded:justify-between expanded:gap-4"
                  >
                    <span className="text-body-large text-on-surface wrap-anywhere">
                      {t('members.list.name', { family: m.familyName, given: m.givenName })}
                    </span>
                    <span className="text-body-medium text-on-surface-variant expanded:shrink-0 expanded:text-right">
                      <MemberDates member={m} />
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
          {visible.length < filtered.length && (
            <div>
              <Button variant="outline" onClick={showMore}>
                {t('members.list.more')}
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/**
 * M3 segmented button with single choice: native radios, so arrow keys work.
 * Segments take their text width (flex-auto), so "Ausgetreten" fits on 360px.
 */
function StatusFilterButtons({ value, onChange }: { value: StatusFilter; onChange: (s: StatusFilter) => void }) {
  const { t } = useTranslation();
  return (
    <div
      role="radiogroup"
      aria-label={t('members.filter.label')}
      className="flex w-full rounded-full border border-outline medium:w-fit"
    >
      {STATUS_FILTERS.map((s) => (
        <label
          key={s}
          className={cn(
            'flex min-h-12 min-w-0 flex-auto cursor-pointer items-center justify-center gap-2 border-l border-outline px-3 text-label-large first:rounded-l-full first:border-l-0 last:rounded-r-full has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-offset-2 has-focus-visible:outline-ring medium:px-6',
            value === s ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface hover:bg-on-surface/8',
          )}
        >
          <input
            type="radio"
            name="member-status"
            value={s}
            checked={value === s}
            onChange={() => onChange(s)}
            className="sr-only"
          />
          {value === s && <Check aria-hidden="true" className="hidden size-4.5 shrink-0 medium:block" />}
          <span className="truncate">{t(`members.filter.${s}`)}</span>
        </label>
      ))}
    </div>
  );
}

/** The members a filter keeps, by id. */
type FilterMembers = { state: 'loading' } | { state: 'error' } | { state: 'ready'; ids: Set<string> };

/** The members in the department today (with subtree: or below it); loading without a department. */
function useFilterMembers(department: string, subtree: boolean, scoped: boolean): FilterMembers {
  const [result, setResult] = useState<{ key: string; value: FilterMembers }>({ key: '', value: { state: 'loading' } });
  const key = `${department}/${subtree}/${scoped}`;
  useEffect(() => {
    if (!department) return;
    const controller = new AbortController();
    memberIdsIn(department, subtree, controller.signal, scoped ? 'active' : 'all').then(
      (ids) => !controller.signal.aborted && setResult({ key, value: { state: 'ready', ids } }),
      () => !controller.signal.aborted && setResult({ key, value: { state: 'error' } }),
    );
    return () => controller.abort();
  }, [department, subtree, scoped, key]);
  return result.key === key ? result.value : { state: 'loading' };
}

/** The members of the group today; loading without a group. */
function useGroupMembers(group: string): FilterMembers {
  const [result, setResult] = useState<{ key: string; value: FilterMembers }>({ key: '', value: { state: 'loading' } });
  useEffect(() => {
    if (!group) return;
    const controller = new AbortController();
    memberIdsInGroup(group, controller.signal).then(
      (ids) => !controller.signal.aborted && setResult({ key: group, value: { state: 'ready', ids } }),
      () => !controller.signal.aborted && setResult({ key: group, value: { state: 'error' } }),
    );
    return () => controller.abort();
  }, [group]);
  return result.key === group ? result.value : { state: 'loading' };
}

/** The groups for the filter; none without the right, while they load or when they cannot be read. */
function useGroupOptions(allowed: boolean): Group[] {
  const [list, setList] = useState<Group[]>([]);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    listGroups(controller.signal).then(
      (g) => !controller.signal.aborted && setList(g),
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);
  return allowed ? list : [];
}

/** The group filter: a select of all groups. */
function GroupFilter({ groups, value, onChange }: { groups: Group[]; value: string; onChange: (group: string) => void }) {
  const { t } = useTranslation();
  const selected = groups.some((g) => g.id === value);
  return (
    <div className="flex flex-col gap-2 medium:max-w-md medium:flex-1">
      <SelectField label={t('groups.filter.label')} name="group" value={value} onChange={onChange}>
        <option value="">{t('groups.filter.all')}</option>
        {/* A group the list no longer has stays selectable, so the filter can be seen and dropped. */}
        {value && !selected && <option value={value}>{t('groups.filter.gone')}</option>}
        {groups.map((g) => (
          <option key={g.id} value={g.id}>
            {g.name}
          </option>
        ))}
      </SelectField>
    </div>
  );
}

/** The departments for the filter, in tree order; none while they load or cannot be read. */
function useDepartmentOptions(): TreeNode[] {
  const { i18n } = useTranslation();
  const [list, setList] = useState<TreeNode[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    listDepartments(controller.signal).then(
      (d) => !controller.signal.aborted && setList(flatten(buildTree(d, i18n.language))),
      // Without departments (or on an older core) there is no filter.
      () => undefined,
    );
    return () => controller.abort();
  }, [i18n.language]);
  return list;
}

/** The department filter: a select in tree order and whether sub-departments count. */
function DepartmentFilter({
  nodes,
  value,
  subtree,
  onChange,
}: {
  nodes: TreeNode[];
  value: string;
  subtree: boolean;
  onChange: (department: string, subtree: boolean) => void;
}) {
  const { t } = useTranslation();
  const selected = nodes.find((n) => n.department.id === value);
  return (
    <div className="flex flex-col gap-2 medium:max-w-md medium:flex-1">
      <SelectField label={t('departments.filter.label')} name="department" value={value} onChange={(d) => onChange(d, true)}>
        <option value="">{t('departments.filter.all')}</option>
        {/* A department the list no longer has stays selectable, so the filter can be seen and dropped. */}
        {value && !selected && <option value={value}>{t('departments.filter.gone')}</option>}
        {nodes.map((n) => (
          <option key={n.department.id} value={n.department.id}>
            {pathText(n.path)}
          </option>
        ))}
      </SelectField>
      {selected && selected.children.length > 0 && (
        <label className="flex min-h-12 cursor-pointer items-center gap-3 text-body-large">
          <input
            type="checkbox"
            checked={subtree}
            onChange={(e) => onChange(value, e.target.checked)}
            className="size-5 accent-primary"
          />
          {t('departments.filter.subtree')}
        </label>
      )}
    </div>
  );
}

const SCOPE_NAMES = 3;

/** The first SCOPE_NAMES of names and "N more" for the rest; all if only one would be left over. */
function shortList(names: string[], more: (count: number) => string): string[] {
  if (names.length <= SCOPE_NAMES + 1) return names;
  return [...names.slice(0, SCOPE_NAMES), more(names.length - SCOPE_NAMES)];
}
