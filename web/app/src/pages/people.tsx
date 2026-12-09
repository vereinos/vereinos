import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, ListFilter, TableProperties, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { MemberFieldsHint } from '@/components/member-fields-hint';
import { SelectField } from '@/components/member-departments';
import { PageHeading } from '@/components/page-heading';
import { PeopleTabs } from '@/components/people-tabs';
import { ResumeNotice } from '@/components/person-wizard/resume-notice';
import { TextField } from '@/components/text-field';
import { listAccounts, listInvites, type AdminAccount, type Invite } from '@/lib/accounts';
import {
  buildTree,
  DEPARTMENT_PARAM,
  type Department,
  flatten,
  listDepartments,
  pathText,
  SUBTREE_PARAM,
  type TreeNode,
} from '@/lib/departments';
import { grantsHave, useGrants, type GrantsState } from '@/lib/grants-context';
import { GROUP_PARAM, listGroups, memberIdsInGroup, RIGHT_GROUPS_READ, type Group } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import {
  formatDate,
  isStatusFilter,
  listAllMembers,
  MEMBERS_PATH,
  sortMembers,
  STATUS_FILTERS,
  type Member,
  type StatusFilter,
} from '@/lib/members';
import {
  ACCESS_PARAM,
  ACCESS_STATES,
  ACCESS_VALUES,
  accessFromParam,
  buildPeople,
  departmentSet,
  filterPeople,
  ROLE_PARAM,
  type AccessState,
  type Person,
  type PersonFunction,
} from '@/lib/people';
import {
  hasRightSomewhere,
  isAdminRole,
  listHolders,
  RIGHT_ACCOUNTS_READ,
  RIGHT_MEMBERS_READ,
  RIGHT_MEMBERS_WRITE,
  RIGHT_ROLES_READ,
  scopeOf,
  type Role,
  type RoleHolders,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { WHO_MAY_WHAT_PATH } from '@/lib/who-may-what';

/** Rows shown at first and added by "show more"; keeps the DOM small. */
export const STEP = 50;

/** What the list needs beyond the members; null where it may not or could not be read. */
interface Extras {
  departments: Department[];
  groups: Group[] | null;
  accounts: AdminAccount[] | null;
  invites: Invite[] | null;
  holders: RoleHolders | null;
}

type ListState =
  | { state: 'loading' }
  | { state: 'ready'; members: Member[]; truncated: boolean; extras: Extras }
  | { state: 'forbidden' }
  | { state: 'error' };

/** Cross-page notices (router state). They never carry names. */
export type PeopleNotice = 'created' | 'erased';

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
export function usePeopleScope(grants: GrantsState): readonly string[] {
  return grants.state === 'ready' ? scopeOf(grants.grants, RIGHT_MEMBERS_READ) : NO_SCOPE;
}
const NO_SCOPE: readonly string[] = [];

/**
 * The departments where the account writes members only within a scope
 * (each with its sub-departments); [] when it writes them club-wide, not
 * at all or the rights are not known. Reading and writing scope may differ;
 * the core checks either way.
 */
export function usePeopleWriteScope(grants: GrantsState): readonly string[] {
  return grants.state === 'ready' ? scopeOf(grants.grants, RIGHT_MEMBERS_WRITE) : NO_SCOPE;
}

/** An optional part of the page: null when it fails (no right, older core), never an error of the page. */
const optional = <T,>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

/**
 * The list of people: members with department, functions and access, one
 * request per kind of data, put together in the browser (lib/people.ts).
 * Every check stays in the core; without a right the page leaves the part
 * out, never shows an error for it.
 */
export function PeoplePage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const grants = useGrants();
  const scope = usePeopleScope(grants);
  const scoped = scope.length > 0;
  const status: StatusFilter = !scoped && isStatusFilter(params.get('status')) ? (params.get('status') as StatusFilter) : 'active';
  const groupsRead = grantsHave(grants, RIGHT_GROUPS_READ);
  const accountsRead = grantsHave(grants, RIGHT_ACCOUNTS_READ);
  const rolesRead = accountsRead && grantsHave(grants, RIGHT_ROLES_READ);
  const group = groupsRead ? (params.get(GROUP_PARAM) ?? params.get(LEGACY_GROUP_PARAM) ?? '') : '';
  const department = params.get(DEPARTMENT_PARAM) ?? '';
  const subtree = params.get(SUBTREE_PARAM) !== '0';
  const role = rolesRead ? (params.get(ROLE_PARAM) ?? '') : '';
  const access = accountsRead ? accessFromParam(params.get(ACCESS_PARAM)) : '';
  const inGroup = useGroupMembers(group);

  const [list, setList] = useState<ListState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [shown, setShown] = useState(STEP);
  const [search, setSearch] = useState('');
  // Filters from a link stay visible on a phone, not only as a number on the button.
  const [filtersOpen, setFiltersOpen] = useState(() => FILTER_PARAMS.some((k) => params.get(k)));
  const [notice, setNotice] = useState('');
  const listRef = useRef<HTMLUListElement>(null);
  const focusRow = useRef<number | null>(null);
  const filtersId = useId();

  const ready = grants.state !== 'loading';
  useEffect(() => {
    if (!ready) return;
    const controller = new AbortController();
    const { signal } = controller;
    setList({ state: 'loading' });
    const extras = Promise.all([
      optional(listDepartments(signal)).then((d) => d ?? []),
      groupsRead ? optional(listGroups(signal)) : null,
      accountsRead ? optional(listAccounts(signal)) : null,
      accountsRead ? optional(listInvites(signal)) : null,
      rolesRead ? optional(listHolders(signal)) : null,
    ]);
    // Within a scope only current members: former ones need the right club-wide.
    Promise.all([listAllMembers(signal, scoped ? 'active' : 'all', { departments: true }), extras]).then(
      ([{ members, truncated }, [departments, groups, accounts, invites, holders]]) => {
        if (signal.aborted) return;
        // Without invitations the state "invited" cannot be told from "none".
        const known = accounts && invites ? accounts : null;
        setList({ state: 'ready', members, truncated, extras: { departments, groups, accounts: known, invites, holders } });
      },
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setList({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setList({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError, scoped, ready, groupsRead, accountsRead, rolesRead]);

  // Shows a notice from the previous page once, after the live region exists,
  // and drops it from the history entry so a reload does not repeat it.
  const incoming = (location.state as { notice?: PeopleNotice } | null)?.notice;
  useEffect(() => {
    if (incoming !== 'created' && incoming !== 'erased') return;
    setNotice(t(`members.notice.${incoming}`));
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, location.pathname, location.search, navigate, t]);

  const extras = list.state === 'ready' ? list.extras : null;
  const rawDepartments = extras?.departments;
  const departments = useMemo(
    () => (rawDepartments ? flatten(buildTree(rawDepartments, i18n.language)) : NO_NODES),
    [rawDepartments, i18n.language],
  );
  const departmentById = useMemo(() => new Map(departments.map((n) => [n.department.id, n.department.name])), [departments]);
  const people = useMemo(
    () =>
      list.state === 'ready'
        ? buildPeople({
            members: sortMembers(list.members, i18n.language),
            accounts: list.extras.accounts,
            invites: list.extras.invites,
            holders: list.extras.holders,
          })
        : [],
    [list, i18n.language],
  );
  const showAccess = extras?.accounts != null;
  const showRoles = showAccess && extras?.holders != null;
  const filtered = useMemo(
    () =>
      filterPeople(people, {
        status,
        departments: department ? departmentSet(departments, department, subtree) : null,
        group: group ? (inGroup.state === 'ready' ? inGroup.ids : new Set()) : null,
        role: showRoles ? role : '',
        access: showAccess ? access : '',
        search,
      }),
    [people, status, department, departments, subtree, group, inGroup, role, showRoles, access, showAccess, search],
  );
  const visible = filtered.slice(0, shown);
  const active = [department, group, role, access, !scoped && status !== 'active' ? status : ''].filter(Boolean).length;

  useEffect(() => {
    if (focusRow.current === null) return;
    listRef.current?.querySelectorAll<HTMLAnchorElement>(':scope > li > a')[focusRow.current]?.focus();
    focusRow.current = null;
  }, [shown]);

  /** Sets or (with '') drops search parameters, keeping the others. */
  function setFilter(changes: Record<string, string>) {
    setShown(STEP);
    const next = new URLSearchParams(params);
    next.delete(LEGACY_GROUP_PARAM);
    for (const [k, v] of Object.entries(changes)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    setParams(next, { replace: true });
  }

  function resetFilters() {
    setSearch('');
    setFilter({ status: '', [DEPARTMENT_PARAM]: '', [SUBTREE_PARAM]: '', [GROUP_PARAM]: '', [ROLE_PARAM]: '', [ACCESS_PARAM]: '' });
  }

  function showMore() {
    focusRow.current = shown;
    setShown((n) => n + STEP);
  }

  function countText(): string {
    if (group && inGroup.state === 'loading') return t('groups.filter.loading');
    if (visible.length < filtered.length) return t('members.list.countPartial', { shown: visible.length, total: filtered.length });
    return t('people.list.count', { count: filtered.length });
  }

  if (list.state === 'forbidden') return <Forbidden />;

  // The top departments of the scope: the others are their sub-departments.
  const scopeNames = departments
    .filter((n) => scope.includes(n.department.id) && !(n.department.parentId && scope.includes(n.department.parentId)))
    .map((n) => pathText(n.path));
  const roles = extras?.holders?.roles ?? [];
  const roleLabel = (r: Role) => (isAdminRole(r) ? t('people.list.admin') : r.name);
  const roleById = new Map(roles.map((r) => [r.id, r]));

  return (
    <div className="flex flex-col gap-6">
      <PeopleTabs />
      <header className="flex flex-wrap items-center justify-between gap-4">
        <PageHeading>{t('people.list.title')}</PageHeading>
        <div className="flex flex-wrap items-center gap-2">
          {grantsHave(grants, RIGHT_ROLES_READ) && accountsRead && (
            <Button asChild variant="outline">
              <Link to={WHO_MAY_WHAT_PATH} data-who-may-what="">
                <TableProperties aria-hidden="true" />
                {t('whoMayWhat.link')}
              </Link>
            </Button>
          )}
          {(grants.state !== 'ready' || hasRightSomewhere(grants.grants, RIGHT_MEMBERS_WRITE)) && (
            <Button asChild>
              <Link to={`${MEMBERS_PATH}/neu`}>
                <UserPlus aria-hidden="true" />
                {t('people.list.add')}
              </Link>
            </Button>
          )}
        </div>
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>

      {grants.state === 'ready' && hasRightSomewhere(grants.grants, RIGHT_MEMBERS_WRITE) && <ResumeNotice />}

      {scoped && (
        <p role="note" className="rounded-large bg-secondary-container p-4 text-body-medium text-on-secondary-container" data-members-scope="">
          {scopeNames.length > 0
            ? t('members.scope.names', { names: new Intl.ListFormat(i18n.language, { type: 'conjunction' }).format(shortList(scopeNames, (count) => t('members.scope.more', { count }))) })
            : t('members.scope.some')}
        </p>
      )}

      <MemberFieldsHint />

      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2 medium:flex-row medium:items-end">
          <TextField
            type="search"
            name="search"
            autoComplete="off"
            label={t('people.search.label')}
            value={search}
            onChange={(e) => {
              setShown(STEP);
              setSearch(e.target.value);
            }}
            className="medium:max-w-md medium:flex-1"
          />
          <Button
            variant="outline"
            className="self-start medium:hidden"
            aria-expanded={filtersOpen}
            aria-controls={filtersId}
            onClick={() => setFiltersOpen((o) => !o)}
            data-filter-toggle=""
          >
            <ListFilter aria-hidden="true" />
            {active > 0 ? t('people.filter.toggleActive', { n: active }) : t('people.filter.toggle')}
          </Button>
        </div>
        <div id={filtersId} className={cn('flex-col gap-4 medium:flex', filtersOpen ? 'flex' : 'hidden')} data-filters="">
          {!scoped && <StatusFilterButtons value={status} onChange={(s) => setFilter({ status: s === 'active' ? '' : s })} />}
          <div className="grid grid-cols-1 gap-4 medium:grid-cols-2 expanded:grid-cols-4">
            {(departments.length > 0 || department) && (
              <DepartmentFilter
                nodes={departments}
                value={department}
                subtree={subtree}
                onChange={(id, sub) => setFilter({ [DEPARTMENT_PARAM]: id, [SUBTREE_PARAM]: id && !sub ? '0' : '' })}
              />
            )}
            {groupsRead && extras?.groups && (extras.groups.length > 0 || group) && (
              <SelectField label={t('groups.filter.label')} name="group" value={group} onChange={(id) => setFilter({ [GROUP_PARAM]: id })}>
                <option value="">{t('groups.filter.all')}</option>
                {/* A group the list no longer has stays selectable, so the filter can be seen and dropped. */}
                {group && !extras.groups.some((g) => g.id === group) && <option value={group}>{t('groups.filter.gone')}</option>}
                {extras.groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </SelectField>
            )}
            {showRoles && (
              <SelectField label={t('people.filter.role')} name="role" value={role} onChange={(id) => setFilter({ [ROLE_PARAM]: id })}>
                <option value="">{t('people.filter.allRoles')}</option>
                {role && !roleById.has(role) && <option value={role}>{t('people.filter.roleGone')}</option>}
                {[...roles]
                  .sort((a, b) => roleLabel(a).localeCompare(roleLabel(b), i18n.language))
                  .map((r) => (
                    <option key={r.id} value={r.id}>
                      {roleLabel(r)}
                    </option>
                  ))}
              </SelectField>
            )}
            {showAccess && (
              <SelectField
                label={t('people.filter.access')}
                name="access"
                value={access}
                onChange={(v) => setFilter({ [ACCESS_PARAM]: v ? ACCESS_VALUES[v as AccessState] : '' })}
              >
                <option value="">{t('people.filter.allAccess')}</option>
                {ACCESS_STATES.map((s) => (
                  <option key={s} value={s}>
                    {t(`people.filter.accessOption.${s}`)}
                  </option>
                ))}
              </SelectField>
            )}
          </div>
        </div>
      </div>
      {group && inGroup.state === 'error' && (
        <p role="alert" className="text-body-large">
          {t('groups.filter.error')}
        </p>
      )}

      {list.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('people.list.loading')}
        </p>
      )}

      {list.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('people.list.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {list.state === 'ready' && list.truncated && (
        <p role="note" className="rounded-large bg-tertiary-container p-4 text-body-medium text-on-tertiary-container">
          {t('people.list.truncated', { n: new Intl.NumberFormat(i18n.language).format(list.members.length) })}
        </p>
      )}

      {/* Present from the first render, so screen readers announce the first count too. */}
      <p role="status" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:sr-only" data-people-count="">
        {list.state === 'ready' && list.members.length > 0 ? countText() : ''}
      </p>

      {list.state === 'ready' && list.members.length === 0 && scoped && <p className="text-body-large">{t('members.scope.empty')}</p>}

      {list.state === 'ready' && list.members.length === 0 && !scoped && (
        <section className="flex flex-col items-start gap-4 rounded-large bg-surface-container-low p-4">
          <p className="text-body-large">{t('people.list.empty')}</p>
          <Button asChild>
            <Link to={`${MEMBERS_PATH}/neu`}>
              <UserPlus aria-hidden="true" />
              {t('people.list.addFirst')}
            </Link>
          </Button>
        </section>
      )}

      {list.state === 'ready' && list.members.length > 0 && (
        <>
          {filtered.length === 0 && !(group && inGroup.state === 'loading') && (
            <div className="flex flex-col items-start gap-3">
              <p className="text-body-large">{t('people.list.noMatch')}</p>
              <Button variant="outline" onClick={resetFilters}>
                {t('people.filter.reset')}
              </Button>
            </div>
          )}
          {visible.length > 0 && (
            <ul ref={listRef} aria-label={t('people.list.title')} className="flex flex-col">
              {visible.map((p) => (
                <PersonRow
                  key={p.member.id}
                  person={p}
                  status={status}
                  departmentName={(id) => departmentById.get(id)}
                  roleName={(id) => {
                    const r = roleById.get(id);
                    return r ? roleLabel(r) : id;
                  }}
                />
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
      <HelpLink href={helpHref('personen')}>{t('people.list.help')}</HelpLink>
    </div>
  );
}

const NO_NODES: TreeNode[] = [];

/** The address of the group filter before the list of people; links and bookmarks may still carry it. */
const LEGACY_GROUP_PARAM = 'group';

/** The filters a link may set: with one of them the filters start open on a phone. */
const FILTER_PARAMS = [DEPARTMENT_PARAM, GROUP_PARAM, LEGACY_GROUP_PARAM, ROLE_PARAM, ACCESS_PARAM, 'status'];

const chipClass = 'inline-flex min-h-6 max-w-full items-center rounded-small px-2 text-label-medium wrap-anywhere';

/**
 * One person: the whole row links to the person page. Name and dates on the
 * left; departments, functions and access to the right from 840px, below
 * the name on a phone; the chips wrap.
 */
function PersonRow({
  person,
  status,
  departmentName,
  roleName,
}: {
  person: Person;
  status: StatusFilter;
  departmentName: (id: string) => string | undefined;
  roleName: (id: string) => string;
}) {
  const { t } = useTranslation();
  const { member, access, functions } = person;
  const names = (member.departments ?? []).map(departmentName).filter((n): n is string => !!n);
  const label = (f: PersonFunction) => {
    if (!f.department) return roleName(f.role);
    return t('people.list.scopedRole', { role: roleName(f.role), department: departmentName(f.department) ?? t('people.list.someDepartment') });
  };
  return (
    <li className="border-b border-outline-variant last:border-b-0" data-person={member.id}>
      <Link
        to={`${MEMBERS_PATH}/${member.id}`}
        state={{ status }}
        className="flex min-h-18 flex-col justify-center gap-1 rounded-small px-4 py-2 hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring medium:flex-row medium:items-center medium:justify-between medium:gap-4"
      >
        <span className="flex min-w-0 flex-col gap-0.5">
          <span className="text-body-large text-on-surface wrap-anywhere" data-person-name="">
            {t('members.list.name', { family: member.familyName, given: member.givenName })}
          </span>
          <span className="text-body-medium text-on-surface-variant wrap-anywhere" data-person-second="">
            <MemberDates member={member} />
            {names.length > 0 && <span data-person-departments="">{` · ${names.join(', ')}`}</span>}
          </span>
        </span>
        {((functions && functions.length > 0) || access) && (
          <span className="flex min-w-0 flex-wrap gap-1 medium:justify-end">
            {functions?.map((f) => (
              <span
                key={`${f.role}/${f.department ?? ''}`}
                data-person-function={f.department ? `${f.role}/${f.department}` : f.role}
                className={cn(chipClass, 'border border-outline-variant text-on-surface-variant')}
              >
                {label(f)}
              </span>
            ))}
            {access && (
              <span
                data-person-access={access}
                className={cn(
                  chipClass,
                  access === 'yes' && 'bg-secondary-container text-on-secondary-container',
                  access === 'locked' && 'bg-error-container text-on-error-container',
                  (access === 'invited' || access === 'none') && 'bg-surface-container-highest text-on-surface-variant',
                )}
              >
                {t(`people.list.access.${access}`)}
              </span>
            )}
          </span>
        )}
      </Link>
    </li>
  );
}

/**
 * M3 segmented button with single choice: native radios, so arrow keys work.
 * Segments take their text width (flex-auto), so "Ausgetreten" fits on 360px.
 */
function StatusFilterButtons({ value, onChange }: { value: StatusFilter; onChange: (s: StatusFilter) => void }) {
  const { t } = useTranslation();
  return (
    <div role="radiogroup" aria-label={t('members.filter.label')} className="flex w-full rounded-full border border-outline medium:w-fit">
      {STATUS_FILTERS.map((s) => (
        <label
          key={s}
          className={cn(
            'flex min-h-12 min-w-0 flex-auto cursor-pointer items-center justify-center gap-2 border-l border-outline px-3 text-label-large first:rounded-l-full first:border-l-0 last:rounded-r-full has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-offset-2 has-focus-visible:outline-ring medium:px-6',
            value === s ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface hover:bg-on-surface/8',
          )}
        >
          <input type="radio" name="member-status" value={s} checked={value === s} onChange={() => onChange(s)} className="sr-only" />
          {value === s && <Check aria-hidden="true" className="size-4.5 shrink-0" />}
          <span className="truncate">{t(`members.filter.${s}`)}</span>
        </label>
      ))}
    </div>
  );
}

/** The members of a group filter, by id. */
type GroupIds = { state: 'loading' } | { state: 'error' } | { state: 'ready'; ids: Set<string> };

/** The members of the group today; loading without a group. */
function useGroupMembers(group: string): GroupIds {
  const [result, setResult] = useState<{ key: string; value: GroupIds }>({ key: '', value: { state: 'loading' } });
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
    <div className="flex flex-col gap-2">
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
          <input type="checkbox" checked={subtree} onChange={(e) => onChange(value, e.target.checked)} className="size-5 accent-primary" />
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
