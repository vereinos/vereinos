import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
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

export function MembersPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const status: StatusFilter = isStatusFilter(params.get('status')) ? (params.get('status') as StatusFilter) : 'active';
  const department = params.get(DEPARTMENT_PARAM) ?? '';
  const subtree = params.get(SUBTREE_PARAM) !== '0';
  const inDepartment = useDepartmentMembers(department, subtree);
  const departments = useDepartmentOptions();

  const [list, setList] = useState<ListState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [shown, setShown] = useState(STEP);
  const [notice, setNotice] = useState('');
  const listRef = useRef<HTMLUListElement>(null);
  const focusRow = useRef<number | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setList({ state: 'loading' });
    listAllMembers(controller.signal).then(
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
  }, [attempt, handleError]);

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
    if (!department) return byStatus;
    return inDepartment.state === 'ready' ? byStatus.filter((m) => inDepartment.ids.has(m.id)) : [];
  }, [sorted, status, department, inDepartment]);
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

  if (list.state === 'forbidden') return <Forbidden />;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <PageHeading>{t('members.list.title')}</PageHeading>
        <Button asChild>
          <Link to={`${MEMBERS_PATH}/neu`}>
            <UserPlus aria-hidden="true" />
            {t('members.list.add')}
          </Link>
        </Button>
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>

      <StatusFilterButtons value={status} onChange={chooseFilter} />

      {(departments.length > 0 || department) && (
        <DepartmentFilter
          nodes={departments}
          value={department}
          subtree={subtree}
          onChange={(id, sub) => setFilter({ [DEPARTMENT_PARAM]: id, [SUBTREE_PARAM]: id && !sub ? '0' : '' })}
        />
      )}
      {department && inDepartment.state === 'error' && (
        <p role="alert" className="text-body-large">
          {t('departments.filter.error')}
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

      {list.state === 'ready' && list.members.length === 0 && (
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
            {department && inDepartment.state === 'loading'
              ? t('departments.filter.loading')
              : filtered.length === 0 && department
                ? t('departments.filter.empty')
                : filtered.length === 0
              ? t(`members.list.emptyFilter.${status}`)
              : visible.length < filtered.length
                ? t('members.list.countPartial', { shown: visible.length, total: filtered.length })
                : t('members.list.count', { count: filtered.length })}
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

type DepartmentMembers = { state: 'loading' } | { state: 'error' } | { state: 'ready'; ids: Set<string> };

/** The members in the department today (with subtree: or below it); loading without a department. */
function useDepartmentMembers(department: string, subtree: boolean): DepartmentMembers {
  const [result, setResult] = useState<{ key: string; value: DepartmentMembers }>({ key: '', value: { state: 'loading' } });
  const key = `${department}/${subtree}`;
  useEffect(() => {
    if (!department) return;
    const controller = new AbortController();
    memberIdsIn(department, subtree, controller.signal).then(
      (ids) => !controller.signal.aborted && setResult({ key, value: { state: 'ready', ids } }),
      () => !controller.signal.aborted && setResult({ key, value: { state: 'error' } }),
    );
    return () => controller.abort();
  }, [department, subtree, key]);
  return result.key === key ? result.value : { state: 'loading' };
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
    <div className="flex flex-col gap-2 medium:max-w-md">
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
