import { useCallback, useEffect, useId, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus, UserPlus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ActionMenu, type MenuAction } from '@/components/action-menu';
import { ChoiceList, ConfirmDialog, DialogButtons, DialogError, NameDialog, useDepartmentError } from '@/components/department-dialogs';
import { DepartmentLeadDialog, LEAD_ROLE, leadsOf, type DepartmentLeads } from '@/components/department-lead-dialog';
import { Dialog } from '@/components/dialog';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { StructureTabs } from '@/components/structure-tabs';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  buildTree,
  createDepartment,
  createFeeType,
  deleteBlocker,
  deleteDepartment,
  deleteFeeType,
  DEPARTMENT_PARAM,
  DEPARTMENTS_WIZARD_PATH,
  flatten,
  listDepartments,
  MAX_DEPTH,
  moveTargets,
  pathText,
  RIGHT_DEPARTMENTS_WRITE,
  SUBTREE_PARAM,
  updateDepartment,
  updateFeeType,
  type Department,
  type FeeType,
  type TreeNode,
} from '@/lib/departments';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH } from '@/lib/members';
import { listAccounts, type AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import {
  RIGHT_ACCOUNTS_READ,
  RIGHT_MEMBERS_READ,
  RIGHT_MEMBERS_WRITE,
  RIGHT_ROLES_READ,
  RIGHT_ROLES_WRITE,
  listRoles,
  scopedOfRole,
  scopeOf,
  type ScopedAssignment,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type View = { state: 'loading' } | { state: 'ready'; list: Department[] } | { state: 'forbidden' } | { state: 'error' };

type Open =
  | { kind: 'create'; parent: TreeNode | null }
  | { kind: 'rename'; node: TreeNode }
  | { kind: 'move'; node: TreeNode }
  | { kind: 'delete'; node: TreeNode }
  | { kind: 'feeCreate'; node: TreeNode }
  | { kind: 'feeEdit'; node: TreeNode; fee: FeeType }
  | { kind: 'feeDelete'; node: TreeNode; fee: FeeType }
  | { kind: 'lead'; node: TreeNode }
  | null;

/** The leads of all departments: who holds "Abteilungsleitung" where, and the names of the accounts. */
type Leads =
  | { state: 'off' }
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; assignments: ScopedAssignment[]; accounts: AdminAccount[]; roleExists: boolean };

/**
 * The assignments of the lead role; null while the club has no such role.
 * The list of roles is asked first: a request for a role that is not there
 * would stand in the browser console as a failed request every time.
 */
async function loadLeadAssignments(signal?: AbortSignal): Promise<ScopedAssignment[] | null> {
  const roles = await listRoles(signal);
  if (!roles.some((r) => r.id === LEAD_ROLE)) return null;
  try {
    return await scopedOfRole(LEAD_ROLE, signal);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) return null;
    throw err;
  }
}

/** Router state of a link here: a notice of the assistant. */
export interface DepartmentsState {
  notice?: 'wizardDone';
}

/**
 * Departments as an indented tree with a heading per level, each with its
 * fee types as chips and, for whoever may read members, the number of
 * members in it today, linked to the filtered member list. With
 * core.departments.write each department has a menu: sub-department, fee
 * type, rename, move (invalid targets disabled), delete (disabled with the
 * reason while in use); the menu of the page starts the assistant again.
 */
export function AdminDepartmentsPage() {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const errorText = useDepartmentError();
  const location = useLocation();
  const navigate = useNavigate();
  const write = grantsHave(grants, RIGHT_DEPARTMENTS_WRITE);
  const membersRead = grantsHave(grants, RIGHT_MEMBERS_READ);
  // "Person einrichten" per department: club-wide, or within the scope of the account.
  const addPerson = useCallback(
    (id: string) => grantsHave(grants, RIGHT_MEMBERS_WRITE) || (grants.state === 'ready' && scopeOf(grants.grants, RIGHT_MEMBERS_WRITE).includes(id)),
    [grants],
  );
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>(null);
  const [notice, setNotice] = useState('');
  // The line "Leitung: …" needs the roles and the names of the accounts; appointing also the members to choose from.
  const showLeads = grantsHave(grants, RIGHT_ROLES_READ) && grantsHave(grants, RIGHT_ACCOUNTS_READ);
  const mayLead = showLeads && grantsHave(grants, RIGHT_ROLES_WRITE) && membersRead;
  const [leads, setLeads] = useState<Leads>({ state: 'off' });

  const fetchLeads = useCallback(async (signal?: AbortSignal): Promise<Leads> => {
    try {
      const [assignments, accounts] = await Promise.all([loadLeadAssignments(signal), listAccounts(signal)]);
      return { state: 'ready', assignments: assignments ?? [], accounts, roleExists: assignments !== null };
    } catch (err) {
      handleError(err);
      return { state: 'error' };
    }
  }, [handleError]);

  useEffect(() => {
    if (!showLeads) {
      setLeads({ state: 'off' });
      return;
    }
    const controller = new AbortController();
    setLeads({ state: 'loading' });
    void fetchLeads(controller.signal).then((l) => !controller.signal.aborted && setLeads(l));
    return () => controller.abort();
  }, [showLeads, fetchLeads]);

  useEffect(() => {
    const controller = new AbortController();
    setView({ state: 'loading' });
    listDepartments(controller.signal).then(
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

  const incoming = (location.state as DepartmentsState | null)?.notice;
  useEffect(() => {
    if (incoming !== 'wizardDone') return;
    setNotice(t('departments.notice.wizardDone'));
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incoming, location.pathname, location.search, navigate, t]);

  const tree = useMemo(() => (view.state === 'ready' ? buildTree(view.list, i18n.language) : []), [view, i18n.language]);
  const all = useMemo(() => flatten(tree), [tree]);
  const leadsFor = useCallback(
    (id: string): DepartmentLeads | null =>
      leads.state === 'ready' && view.state === 'ready' ? leadsOf(id, leads.assignments, view.list) : null,
    [leads, view],
  );
  const leadName = useCallback(
    (principal: string) => (leads.state === 'ready' && leads.accounts.find((a) => a.id === principal)?.displayName) || t('departmentLead.unknown'),
    [leads, t],
  );

  const reload = useCallback(async () => {
    try {
      setView({ state: 'ready', list: await listDepartments() });
    } catch (err) {
      if (handleError(err) !== 'unauthenticated') setView({ state: 'error' });
    }
  }, [handleError]);

  /** Runs a change; on success closes the dialog, reloads and announces done. */
  async function change(action: () => Promise<unknown>, done: string): Promise<string> {
    setNotice('');
    try {
      await action();
    } catch (err) {
      return errorText(err);
    }
    setOpen(null);
    await reload();
    setNotice(done);
    return '';
  }

  if (view.state === 'forbidden') return <Forbidden />;

  const pageMenu: MenuAction[] = [
    { label: t('departments.startWizard'), onSelect: () => navigate(DEPARTMENTS_WIZARD_PATH) },
  ];

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <StructureTabs />
      <header className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-2">
          <PageHeading>{t('departments.title')}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t('departments.intro')}</p>
          <HelpLink href={helpHref('abteilungen')}>{t('departments.help')}</HelpLink>
        </div>
        {write && <ActionMenu label={t('departments.pageMenu')} actions={pageMenu} />}
      </header>

      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>

      {view.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('departments.loading')}
        </p>
      )}

      {view.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('departments.loadError')}
          </p>
          <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('departments.retry')}
          </Button>
        </div>
      )}

      {view.state === 'ready' && (
        <>
          {write && (
            <Button className={`self-start ${wrapButtonClass}`} onClick={() => setOpen({ kind: 'create', parent: null })}>
              <Plus aria-hidden="true" />
              {t('departments.add')}
            </Button>
          )}
          {tree.length === 0 ? (
            <section className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4">
              <p className="text-body-large">{t(write ? 'departments.emptyWrite' : 'departments.empty')}</p>
              {write && (
                <Button asChild variant="outline" className={wrapButtonClass}>
                  <Link to={DEPARTMENTS_WIZARD_PATH}>{t('departments.startWizard')}</Link>
                </Button>
              )}
            </section>
          ) : (
            <Branch
              nodes={tree}
              write={write}
              membersRead={membersRead}
              addPerson={addPerson}
              lead={{ of: leadsFor, name: leadName, may: mayLead }}
              onOpen={setOpen}
            />
          )}
        </>
      )}

      <NameDialog
        open={open?.kind === 'create'}
        title={
          open?.kind === 'create' && open.parent
            ? t('departments.dialog.sub', { name: open.parent.department.name })
            : t('departments.dialog.create')
        }
        label={t('departments.dialog.name')}
        hint={t('departments.dialog.nameHint')}
        submitLabel={t('departments.dialog.createSubmit')}
        onClose={() => setOpen(null)}
        onSubmit={(name) =>
          change(
            () => createDepartment({ name, parentId: open?.kind === 'create' ? (open.parent?.department.id ?? null) : null }),
            t('departments.notice.created', { name }),
          )
        }
      />
      <NameDialog
        open={open?.kind === 'rename'}
        title={open?.kind === 'rename' ? t('departments.dialog.rename', { name: open.node.department.name }) : ''}
        label={t('departments.dialog.name')}
        initial={open?.kind === 'rename' ? open.node.department.name : ''}
        submitLabel={t('departments.dialog.save')}
        onClose={() => setOpen(null)}
        onSubmit={(name) =>
          open?.kind === 'rename'
            ? change(() => updateDepartment(open.node.department.id, { name }), t('departments.notice.saved'))
            : Promise.resolve('')
        }
      />
      <NameDialog
        open={open?.kind === 'feeCreate'}
        title={open?.kind === 'feeCreate' ? t('departments.dialog.feeCreate', { name: open.node.department.name }) : ''}
        label={t('departments.dialog.feeName')}
        hint={t('departments.dialog.feeHint')}
        submitLabel={t('departments.dialog.createSubmit')}
        onClose={() => setOpen(null)}
        onSubmit={(name) =>
          open?.kind === 'feeCreate'
            ? change(() => createFeeType(open.node.department.id, name), t('departments.notice.feeCreated', { name }))
            : Promise.resolve('')
        }
      />
      <NameDialog
        open={open?.kind === 'feeEdit'}
        title={
          open?.kind === 'feeEdit' ? t('departments.dialog.feeEdit', { name: open.fee.name, department: open.node.department.name }) : ''
        }
        label={t('departments.dialog.feeName')}
        initial={open?.kind === 'feeEdit' ? open.fee.name : ''}
        submitLabel={t('departments.dialog.save')}
        onClose={() => setOpen(null)}
        onSubmit={(name) =>
          open?.kind === 'feeEdit' ? change(() => updateFeeType(open.fee.id, name), t('departments.notice.saved')) : Promise.resolve('')
        }
      >
        {/* Deleting asks once more in its own dialog, with Cancel focused. */}
        <Button
          type="button"
          variant="outline"
          className={`self-start ${wrapButtonClass}`}
          onClick={() => open?.kind === 'feeEdit' && setOpen({ ...open, kind: 'feeDelete' })}
        >
          {t('departments.dialog.feeDeleteOpen')}
        </Button>
      </NameDialog>
      <ConfirmDialog
        open={open?.kind === 'feeDelete'}
        title={open?.kind === 'feeDelete' ? t('departments.dialog.feeDelete', { name: open.fee.name }) : ''}
        text={t('departments.dialog.feeDeleteText')}
        confirmLabel={t('departments.action.delete')}
        onClose={() => setOpen(null)}
        onConfirm={() =>
          open?.kind === 'feeDelete'
            ? change(() => deleteFeeType(open.fee.id), t('departments.notice.feeDeleted', { name: open.fee.name }))
            : Promise.resolve('')
        }
      />
      <MoveDialog
        node={open?.kind === 'move' ? open.node : null}
        all={all}
        onClose={() => setOpen(null)}
        onMove={(node, parentId) => change(() => updateDepartment(node.department.id, { parentId }), t('departments.notice.moved'))}
      />
      {mayLead && leads.state === 'ready' && (
        <DepartmentLeadDialog
          node={open?.kind === 'lead' ? open.node : null}
          own={open?.kind === 'lead' ? leads.assignments.filter((a) => a.department === open.node.department.id).map((a) => a.principal) : []}
          accounts={leads.accounts}
          roleExists={leads.roleExists}
          onClose={() => setOpen(null)}
          onChanged={async () => {
            // The change is done; a failed reload keeps the last known leads rather than closing the dialog.
            const next = await fetchLeads();
            if (next.state === 'ready') setLeads(next);
          }}
        />
      )}
      <ConfirmDialog
        open={open?.kind === 'delete'}
        title={open?.kind === 'delete' ? t('departments.dialog.delete', { name: open.node.department.name }) : ''}
        text={t('departments.dialog.deleteText')}
        confirmLabel={t('departments.action.delete')}
        onClose={() => setOpen(null)}
        onConfirm={() =>
          open?.kind === 'delete'
            ? change(() => deleteDepartment(open.node.department.id), t('departments.notice.deleted', { name: open.node.department.name }))
            : Promise.resolve('')
        }
      />
    </div>
  );
}

/** The leads of the departments for the tree: the line, and whether "Abteilungsleitung ernennen" is offered. */
interface LeadProps {
  /** null while they are not known (no right, loading). */
  of: (id: string) => DepartmentLeads | null;
  name: (principal: string) => string;
  may: boolean;
}

/** One level of the tree as a list; each department heads its sub-departments. */
function Branch({
  nodes,
  write,
  membersRead,
  addPerson,
  lead,
  onOpen,
}: {
  nodes: TreeNode[];
  write: boolean;
  membersRead: boolean;
  addPerson: (id: string) => boolean;
  lead: LeadProps;
  onOpen: (o: Open) => void;
}) {
  const depth = nodes[0]?.depth ?? 1;
  return (
    <ul className={depth === 1 ? 'flex flex-col gap-3' : 'mt-2 flex flex-col gap-2 border-s-2 border-outline-variant ps-3 medium:ps-4'}>
      {nodes.map((n) => (
        <li key={n.department.id} className={depth === 1 ? 'rounded-large bg-surface-container-low p-3 medium:p-4' : undefined}>
          <DepartmentItem node={n} write={write} membersRead={membersRead} addPerson={addPerson(n.department.id)} lead={lead} onOpen={onOpen} />
          {n.children.length > 0 && (
            <Branch nodes={n.children} write={write} membersRead={membersRead} addPerson={addPerson} lead={lead} onOpen={onOpen} />
          )}
        </li>
      ))}
    </ul>
  );
}

function DepartmentItem({
  node,
  write,
  membersRead,
  addPerson,
  lead,
  onOpen,
}: {
  node: TreeNode;
  write: boolean;
  membersRead: boolean;
  /** Offers "Person einrichten" prefilled with this department. */
  addPerson: boolean;
  lead: LeadProps;
  onOpen: (o: Open) => void;
}) {
  const { t } = useTranslation();
  const d = node.department;
  // h2 at the top, one level deeper per level; the tree has at most five.
  const Heading = `h${Math.min(node.depth + 1, 6)}` as 'h2';
  const blocker = deleteBlocker(node);
  const count = d.currentMembers ?? 0;
  const leads = lead.of(d.id);
  const leadNames = leads
    ? [
        ...leads.own.map(lead.name),
        ...leads.inherited.map((x) => t('departmentLead.inherited', { name: lead.name(x.principal), department: x.via.name })),
      ]
    : [];
  const departmentActions: MenuAction[] = [
    {
      label: t('departments.action.sub'),
      onSelect: () => onOpen({ kind: 'create', parent: node }),
      blocked: node.depth >= MAX_DEPTH ? t('departments.blocked.depth') : undefined,
    },
    { label: t('departments.action.feeType'), onSelect: () => onOpen({ kind: 'feeCreate', node }) },
    { label: t('departments.action.rename'), onSelect: () => onOpen({ kind: 'rename', node }) },
    { label: t('departments.action.move'), onSelect: () => onOpen({ kind: 'move', node }) },
    {
      label: t('departments.action.delete'),
      onSelect: () => onOpen({ kind: 'delete', node }),
      blocked: blocker ? t(`departments.blocked.${blocker}`) : undefined,
    },
  ];
  const actions: MenuAction[] = [
    ...(write ? departmentActions : []),
    ...(lead.may && leads ? [{ label: t('departmentLead.action'), onSelect: () => onOpen({ kind: 'lead', node }) }] : []),
  ];
  return (
    <div className="flex flex-col gap-1" data-department={d.id}>
      <div className="flex items-center justify-between gap-2">
        <Heading className="min-w-0 text-title-medium wrap-anywhere">{d.name}</Heading>
        {actions.length > 0 && <ActionMenu label={t('departments.menuFor', { name: d.name })} actions={actions} />}
      </div>
      {leads && (
        <p className="text-body-medium text-on-surface-variant wrap-anywhere" data-department-lead-line={d.id}>
          {leadNames.length > 0 ? t('departmentLead.line', { names: leadNames.join(', ') }) : t('departmentLead.lineNone')}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {d.feeTypes.length === 0 ? (
          <span className="text-body-medium text-on-surface-variant">{t('departments.noFeeTypes')}</span>
        ) : (
          <ul aria-label={t('departments.feeTypesOf', { name: d.name })} className="flex flex-wrap gap-2">
            {d.feeTypes.map((f) => (
              <li key={f.id}>
                {write ? (
                  <button
                    type="button"
                    aria-label={t('departments.feeTypeEdit', { name: f.name })}
                    onClick={() => onOpen({ kind: 'feeEdit', node, fee: f })}
                    className="flex min-h-12 items-center rounded-small border border-outline-variant px-3 text-label-large text-on-surface-variant hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
                  >
                    {f.name}
                  </button>
                ) : (
                  <span className="flex min-h-8 items-center rounded-small border border-outline-variant px-3 text-label-large text-on-surface-variant">
                    {f.name}
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
        {membersRead && d.currentMembers !== undefined && (
          <Link
            to={`${MEMBERS_PATH}?${DEPARTMENT_PARAM}=${encodeURIComponent(d.id)}&${SUBTREE_PARAM}=0`}
            aria-label={t('departments.membersLink', { count, name: d.name })}
            className="flex min-h-12 items-center rounded-small px-2 text-label-large text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            {t('departments.members', { count })}
          </Link>
        )}
        {addPerson && (
          <Link
            to={`${MEMBERS_PATH}/neu?${DEPARTMENT_PARAM}=${encodeURIComponent(d.id)}`}
            aria-label={t('departments.addPersonLabel', { name: d.name })}
            data-department-add-person=""
            className="flex min-h-12 items-center gap-1 rounded-small px-2 text-label-large text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <UserPlus aria-hidden="true" className="size-4" />
            {t('departments.addPerson')}
          </Link>
        )}
      </div>
    </div>
  );
}

/** Moves a department: the top or another department, invalid ones disabled with the reason. */
function MoveDialog({
  node,
  all,
  onClose,
  onMove,
}: {
  node: TreeNode | null;
  all: TreeNode[];
  onClose: () => void;
  onMove: (node: TreeNode, parentId: string | null) => Promise<string>;
}) {
  const { t } = useTranslation();
  const name = useId();
  const [value, setValue] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const TOP = 'top';

  useEffect(() => {
    if (node) {
      setValue('');
      setError('');
    }
  }, [node]);

  const options = node
    ? moveTargets(node, all).map(({ target, blocked }) => ({
        value: target ? target.department.id : TOP,
        label: target ? pathText(target.path) : t('departments.dialog.top'),
        blocked: blocked ? t(`departments.dialog.moveBlocked.${blocked}`) : undefined,
      }))
    : [];

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!node || busy) return;
    if (!value) {
      setError(t('departments.dialog.moveRequired'));
      return;
    }
    setBusy(true);
    try {
      setError(await onMove(node, value === TOP ? null : value));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={node !== null} title={node ? t('departments.dialog.move', { name: node.department.name }) : ''} onClose={onClose}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <ChoiceList legend={t('departments.dialog.moveLabel')} name={name} options={options} value={value} onChange={setValue} />
        <DialogError message={error} />
        <DialogButtons submitLabel={t('departments.action.move')} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}
