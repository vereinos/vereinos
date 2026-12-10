import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Check, ChevronDown, Printer } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { IdDetails, IdList } from '@/components/id-details';
import { SelectField } from '@/components/member-departments';
import { PageHeading } from '@/components/page-heading';
import { RightSentenceList } from '@/components/right-sentence-list';
import { wrapButtonClass } from '@/components/wrap-button';
import { listAccounts, type AdminAccount } from '@/lib/accounts';
import { buildTree, DEPARTMENT_PARAM, flatten, listDepartments, pathText, RIGHT_DEPARTMENTS_WRITE, type Department } from '@/lib/departments';
import { grantsHave, grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import { listGroups, RIGHT_GROUPS_READ, type Group } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { formatDate, today } from '@/lib/members';
import { makeRightSentences } from '@/lib/right-sentences';
import {
  isAdminRole,
  listHolders,
  listRightGroups,
  RIGHT_ACCOUNTS_READ,
  RIGHT_MEMBERS_READ,
  type RightGroup,
  type Role,
  type RoleHolders,
} from '@/lib/roles';
import { useSettings } from '@/lib/settings-context';
import { useApiError } from '@/lib/use-api-error';
import { buildOverview, originText, type Origin, type Overview } from '@/lib/who-may-what';
import { Description } from '@/components/description';

interface Data {
  holders: RoleHolders;
  accounts: AdminAccount[];
  /** null when they could not be read: the filter is then missing. */
  departments: Department[] | null;
  /** null without core.groups.read: groups stay unnamed. */
  groups: Group[] | null;
  /** [] when it could not be read: module rights then read as "another right". */
  catalog: RightGroup[];
}

type View = { state: 'loading' } | { state: 'ready'; data: Data; on: string } | { state: 'forbidden' } | { state: 'error' };

/** An optional part: null when it fails (no right, older core), never an error of the page. */
const optional = <T,>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

const cellClass = 'border border-outline-variant px-3 py-2 text-start align-top';
/** Long names break on screen anywhere; on paper only words that do not fit. */
const wrapClass = 'wrap-anywhere print:wrap-break-word';
const toggleClass =
  'inline-flex min-h-12 min-w-12 items-center gap-1 rounded-small text-start text-primary wrap-anywhere focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/**
 * "Who may do what?" (/verwaltung/wer-darf-was): every active account of a
 * person with a function, one column per function, each cell with where it
 * comes from in words. With ?abteilung= only the functions given for that
 * department or one above it. On a phone a list per person; "Print" prints
 * the table with the name of the club, the day and "internal use only",
 * nothing else: no e-mail, number, state of the account or ID. Names stay in
 * memory; the URL holds only the id of the department, the tab title no name.
 */
export function WhoMayWhatPage() {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const { club } = useSettings();
  const [params, setParams] = useSearchParams();
  const department = params.get(DEPARTMENT_PARAM) ?? '';
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  // The panel just opened gets the focus, so it is seen and read out; closing it returns to the button that opened it.
  const [focusPanel, setFocusPanel] = useState<string | null>(null);
  const openers = useRef(new Map<string, HTMLElement>());
  const baseId = useId();
  const panelId = (role: string) => `${baseId}-${role}`;

  // Without core.accounts.read there are no names: the page asks for nothing.
  const accountsMissing = grants.state === 'ready' && !grantsHave(grants, RIGHT_ACCOUNTS_READ);
  const groupsRead = grants.state !== 'ready' || grantsHave(grants, RIGHT_GROUPS_READ);
  // GET /departments needs one of these; without them the departments stay unnamed and the filter is missing.
  const departmentsRead =
    grants.state !== 'ready' || grantsHaveSomewhere(grants, RIGHT_MEMBERS_READ) || grantsHaveSomewhere(grants, RIGHT_DEPARTMENTS_WRITE);
  const ready = grants.state !== 'loading' && !accountsMissing;

  useEffect(() => {
    if (!ready) return;
    const controller = new AbortController();
    const { signal } = controller;
    setView({ state: 'loading' });
    Promise.all([
      listHolders(signal),
      listAccounts(signal),
      departmentsRead ? optional(listDepartments(signal)) : null,
      groupsRead ? optional(listGroups(signal)) : null,
      optional(listRightGroups(signal)).then((c) => c ?? []),
    ]).then(
      ([holders, accounts, departments, groups, catalog]) =>
        !signal.aborted && setView({ state: 'ready', data: { holders, accounts, departments, groups, catalog }, on: today() }),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setView({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setView({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [ready, groupsRead, departmentsRead, attempt, handleError]);

  const data = view.state === 'ready' ? view.data : null;
  const nodes = useMemo(() => (data?.departments ? flatten(buildTree(data.departments, i18n.language)) : []), [data, i18n.language]);
  const overview = useMemo(
    () =>
      data &&
      buildOverview({
        roles: data.holders.roles,
        holders: data.holders,
        accounts: data.accounts,
        departments: data.departments,
        groups: data.groups,
        department: department || undefined,
        language: i18n.language,
      }),
    [data, department, i18n.language],
  );

  useEffect(() => {
    if (!focusPanel) return;
    document.getElementById(`${baseId}-${focusPanel}-title`)?.focus();
    setFocusPanel(null);
  }, [focusPanel, baseId]);

  if (accountsMissing) return <Forbidden text={t('whoMayWhat.forbidden')} />;
  if (view.state === 'forbidden') return <Forbidden />;

  const selected = nodes.find((n) => n.department.id === department);
  const departmentName = department ? (selected ? pathText(selected.path) : t('whoMayWhat.departmentGone')) : '';
  const roleName = (r: Role) => (isAdminRole(r) ? t('whoMayWhat.admin') : r.name);
  const toggle = (id: string, opener: HTMLElement) => {
    if (open.has(id)) {
      setOpen((s) => new Set([...s].filter((x) => x !== id)));
      return;
    }
    openers.current.set(id, opener);
    setOpen((s) => new Set(s).add(id));
    setFocusPanel(id);
  };
  const close = (id: string) => {
    setOpen((s) => new Set([...s].filter((x) => x !== id)));
    openers.current.get(id)?.focus();
  };

  return (
    <div className="flex flex-col gap-6" data-print-overview="">
      <header className="flex flex-col gap-2">
        <PageHeading documentTitle={t('whoMayWhat.title')}>
          {department ? t('whoMayWhat.titleDepartment', { department: departmentName }) : t('whoMayWhat.title')}
        </PageHeading>
        <Description className="text-body-large text-on-surface-variant print:hidden">
          {department ? t('whoMayWhat.introDepartment', { department: departmentName }) : t('whoMayWhat.intro')}
        </Description>
        {view.state === 'ready' && (
          <p className="hidden text-body-large print:block" data-print-head="">
            {[club?.name, t('whoMayWhat.asOf', { date: formatDate(view.on, i18n.language) })].filter(Boolean).join(' · ')}
          </p>
        )}
      </header>

      {view.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('whoMayWhat.loading')}
        </p>
      )}
      {view.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('whoMayWhat.error')}
          </p>
          <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('whoMayWhat.retry')}
          </Button>
        </div>
      )}

      {data && overview && (
        <>
          <div className="flex flex-col gap-4 print:hidden medium:flex-row medium:items-end">
            {(nodes.length > 0 || department) && (
              <div className="medium:max-w-md medium:flex-1">
                <SelectField
                  label={t('whoMayWhat.department')}
                  name="department"
                  value={department}
                  onChange={(id) => {
                    const next = new URLSearchParams(params);
                    if (id) next.set(DEPARTMENT_PARAM, id);
                    else next.delete(DEPARTMENT_PARAM);
                    setParams(next, { replace: true });
                  }}
                >
                  <option value="">{t('whoMayWhat.allDepartments')}</option>
                  {department && !selected && <option value={department}>{t('whoMayWhat.departmentGone')}</option>}
                  {nodes.map((n) => (
                    <option key={n.department.id} value={n.department.id}>
                      {pathText(n.path)}
                    </option>
                  ))}
                </SelectField>
              </div>
            )}
            {overview.rows.length > 0 && (
              <Button variant="outline" className={cn('self-start medium:self-end', wrapButtonClass)} onClick={() => window.print()}>
                <Printer aria-hidden="true" />
                {t('whoMayWhat.print')}
              </Button>
            )}
          </div>

          {overview.rows.length === 0 ? (
            <p className="text-body-large" data-overview-empty="">
              {department ? t('whoMayWhat.emptyDepartment') : t('whoMayWhat.empty')}
            </p>
          ) : (
            <>
              <RolePanels
                roles={overview.columns.filter((r) => open.has(r.id))}
                catalog={data.catalog}
                roleName={roleName}
                panelId={panelId}
                onClose={close}
              />
              <OverviewTable overview={overview} roleName={roleName} open={open} onToggle={toggle} panelId={panelId} />
              <OverviewList overview={overview} roleName={roleName} open={open} onToggle={toggle} panelId={panelId} />
              <p className="hidden text-body-medium print:block" data-print-note="">
                {t('whoMayWhat.internal')}
              </p>
            </>
          )}

          {!department && (
            <>
              <div className="flex flex-col gap-1 text-body-medium text-on-surface-variant print:hidden" data-overview-counts="">
                <p>{t('whoMayWhat.others', { count: overview.others })}</p>
                <p>{t('whoMayWhat.guests', { count: overview.guests })}</p>
              </div>
              <p className="hidden text-body-medium print:block" data-print-counts="">
                {[t('whoMayWhat.others', { count: overview.others }), t('whoMayWhat.guests', { count: overview.guests })].join(' · ')}
              </p>
            </>
          )}
        </>
      )}

      <div className="print:hidden">
        <HelpLink href={helpHref('wer-darf-was')}>{t('whoMayWhat.help')}</HelpLink>
      </div>
    </div>
  );
}

/** The origins of a cell as lines of text below the check mark: the meaning never lies in a colour. */
function Origins({ origins }: { origins: readonly Origin[] }) {
  const { t } = useTranslation();
  return (
    <span className="flex flex-col">
      {origins.map((o) => (
        <span key={o.kind === 'direct' ? 'direct' : `${o.kind}:${o.id}`} data-origin={o.kind} className={wrapClass}>
          {originText(t, o)}
        </span>
      ))}
    </span>
  );
}

/**
 * The table from 600px and on paper: people as row headers, functions as
 * column headers. A header opens what the function can do; on paper it is
 * plain text.
 */
function OverviewTable({
  overview,
  roleName,
  open,
  onToggle,
  panelId,
}: {
  overview: Overview;
  roleName: (r: Role) => string;
  open: ReadonlySet<string>;
  onToggle: (id: string, opener: HTMLElement) => void;
  /** The id of the panel of a function, above the table while it is open. */
  panelId: (role: string) => string;
}) {
  const { t } = useTranslation();
  return (
    // Wide tables scroll sideways: the region takes the focus, so the arrow keys reach the columns on the right.
    <div
      role="region"
      aria-label={t('whoMayWhat.caption')}
      tabIndex={0}
      className="hidden overflow-x-auto rounded-small focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring medium:block print:block print:overflow-visible"
      data-overview-table=""
    >
      <table className="w-full border-collapse text-body-medium">
        <caption className="sr-only">{t('whoMayWhat.caption')}</caption>
        <thead>
          <tr>
            <th scope="col" className={cn(cellClass, 'text-title-small')}>
              {t('whoMayWhat.person')}
            </th>
            {overview.columns.map((r) => (
              <th key={r.id} scope="col" className={cn(cellClass, 'text-title-small')} data-overview-role={r.id}>
                <button
                  type="button"
                  aria-expanded={open.has(r.id)}
                  aria-controls={open.has(r.id) ? panelId(r.id) : undefined}
                  onClick={(e) => onToggle(r.id, e.currentTarget)}
                  className={cn(toggleClass, 'print:hidden')}
                >
                  {roleName(r)}
                  <ChevronDown aria-hidden="true" className={cn('size-4 shrink-0 transition-transform', open.has(r.id) && 'rotate-180')} />
                </button>
                <span className={cn('hidden print:inline', wrapClass)}>{roleName(r)}</span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {overview.rows.map((row) => (
            // Every other row lightly tinted, so an empty cell can still be followed along its row.
            <tr key={row.account} className="even:bg-surface-container-low print:bg-transparent" data-overview-row="">
              <th scope="row" className={cn(cellClass, 'font-normal', wrapClass)}>
                {row.name}
              </th>
              {overview.columns.map((r) => {
                const origins = row.cells[r.id];
                return (
                  <td key={r.id} className={cellClass} data-overview-cell={r.id}>
                    {origins ? (
                      <span className="flex flex-col gap-0.5">
                        <Check aria-hidden="true" className="size-5 text-primary" />
                        <Origins origins={origins} />
                      </span>
                    ) : (
                      <span className="sr-only">{t('whoMayWhat.notHeld')}</span>
                    )}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** On a phone: one entry per person, the functions with their origins as text; a tap on a function opens what it can do. */
function OverviewList({
  overview,
  roleName,
  open,
  onToggle,
  panelId,
}: {
  overview: Overview;
  roleName: (r: Role) => string;
  open: ReadonlySet<string>;
  onToggle: (id: string, opener: HTMLElement) => void;
  panelId: (role: string) => string;
}) {
  const { t } = useTranslation();
  return (
    <ul aria-label={t('whoMayWhat.caption')} className="flex flex-col medium:hidden print:hidden" data-overview-list="">
      {overview.rows.map((row) => (
        <li key={row.account} className="flex flex-col gap-1 border-b border-outline-variant py-3 last:border-b-0">
          <span className="text-body-large wrap-anywhere">{row.name}</span>
          <ul className="flex flex-col gap-0.5 text-body-medium text-on-surface-variant">
            {overview.columns
              .filter((r) => row.cells[r.id])
              .map((r) => (
                <li key={r.id} className="flex flex-col items-start" data-overview-list-role={r.id}>
                  <button
                    type="button"
                    aria-expanded={open.has(r.id)}
                    aria-controls={open.has(r.id) ? panelId(r.id) : undefined}
                    onClick={(e) => onToggle(r.id, e.currentTarget)}
                    className={cn(toggleClass, 'text-body-large')}
                  >
                    {roleName(r)}
                    <ChevronDown aria-hidden="true" className={cn('size-4 shrink-0 transition-transform', open.has(r.id) && 'rotate-180')} />
                  </button>
                  <span className="wrap-anywhere">{row.cells[r.id]!.map((o) => originText(t, o)).join(', ')}</span>
                </li>
              ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}

/** What the opened functions can do, sentence by sentence, above the table; the IDs only under "Details". Never on paper. */
function RolePanels({
  roles,
  catalog,
  roleName,
  panelId,
  onClose,
}: {
  roles: Role[];
  catalog: RightGroup[];
  roleName: (r: Role) => string;
  panelId: (role: string) => string;
  onClose: (id: string) => void;
}) {
  const { t, i18n } = useTranslation();
  if (roles.length === 0) return null;
  const sentences = makeRightSentences(catalog, t, i18n.language);
  return (
    <div className="flex flex-col gap-4 print:hidden">
      {roles.map((r) => (
        <section
          key={r.id}
          id={panelId(r.id)}
          aria-labelledby={`${panelId(r.id)}-title`}
          className="flex flex-col gap-2 rounded-medium bg-surface-container-low p-4"
          data-overview-panel={r.id}
        >
          <h2
            id={`${panelId(r.id)}-title`}
            tabIndex={-1}
            className="rounded-small text-title-medium wrap-anywhere focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
          >
            {t('whoMayWhat.can', { role: roleName(r) })}
          </h2>
          {isAdminRole(r) ? (
            <p className="text-body-medium">{t('whoMayWhat.adminCan')}</p>
          ) : (
            <RightSentenceList collapsible groups={sentences.groupedSentences(r.rights)} />
          )}
          <IdDetails>
            <IdList ids={[r.id, ...r.rights]} />
          </IdDetails>
          <Button variant="outline" className={cn('self-start', wrapButtonClass)} onClick={() => onClose(r.id)}>
            {t('whoMayWhat.close')}
          </Button>
        </section>
      ))}
    </div>
  );
}
