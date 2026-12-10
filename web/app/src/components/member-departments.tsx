import { useCallback, useEffect, useId, useMemo, useState, type FormEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Select } from '@vereinos/ui/components/select';
import { ConfirmDialog, DialogButtons, DialogError, useDepartmentError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { Hint } from '@/components/hint';
import { TextField } from '@/components/text-field';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  addMembership,
  buildTree,
  changeFee,
  DEPARTMENTS_PATH,
  flatten,
  listDepartments,
  listMemberships,
  pathText,
  removeMembership,
  updateMembership,
  type Department,
  type Membership,
  type TreeNode,
} from '@/lib/departments';
import { grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import { formatDate, today, type Member } from '@/lib/members';
import { RIGHT_MEMBERS_WRITE, scopeOf } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type Load =
  | { state: 'loading' }
  | { state: 'hidden' }
  | { state: 'error' }
  | { state: 'ready'; departments: Department[]; memberships: Membership[] };

const NONE: readonly string[] = [];

type Open =
  | { kind: 'add' }
  | { kind: 'feeChange'; m: Membership }
  | { kind: 'end'; m: Membership }
  | { kind: 'correct'; m: Membership }
  | { kind: 'remove'; m: Membership }
  | null;

/** The default start: today, or the joining day while it lies ahead. */
export function defaultStart(member: Member, now = today()): string {
  return member.joinedOn > now ? member.joinedOn : now;
}

/**
 * "Departments" of a member: where the member is, was or will be, with
 * department path, fee type and period. With core.members.write, also
 * within a scope: add (within a scope only its departments), change the
 * fee type from a day on, end, correct, and delete an entry made by
 * mistake (asked once more, Cancel focused). readOnly leaves the buttons
 * out, for a member the account may not change. Without any department in
 * the club, or on a core without departments, the section stays away.
 * nested: part of "Membership" on the person page, one heading level
 * lower, with the names linking to the departments.
 */
export function MemberDepartmentsSection({ member, readOnly = false, nested = false }: { member: Member; readOnly?: boolean; nested?: boolean }) {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  const handleError = useApiError();
  const errorText = useDepartmentError();
  const write = !readOnly && grantsHaveSomewhere(grants, RIGHT_MEMBERS_WRITE);
  const writeScope = grants.state === 'ready' ? scopeOf(grants.grants, RIGHT_MEMBERS_WRITE) : NONE;
  const titleId = useId();
  const Title = nested ? 'h3' : 'h2';
  const Name = nested ? 'h4' : 'h3';
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>(null);
  const [notice, setNotice] = useState('');

  const fetchAll = useCallback(
    async (signal?: AbortSignal): Promise<Load> => {
      try {
        const [departments, memberships] = await Promise.all([listDepartments(signal), listMemberships(member.id, signal)]);
        return departments.length === 0 && memberships.length === 0 ? { state: 'hidden' } : { state: 'ready', departments, memberships };
      } catch (err) {
        const problem = handleError(err);
        return problem === 'error' || problem === 'invalid' ? { state: 'error' } : { state: 'hidden' };
      }
    },
    [member.id, handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    void fetchAll(controller.signal).then((l) => !controller.signal.aborted && setLoad(l));
    return () => controller.abort();
  }, [fetchAll, attempt]);

  const tree = useMemo(() => (load.state === 'ready' ? flatten(buildTree(load.departments, i18n.language)) : []), [load, i18n.language]);
  const nodeOf = (id: string) => tree.find((n) => n.department.id === id);
  // Within a scope a membership can be added only there; the core checks again.
  const addTree = useMemo(
    () => (writeScope.length > 0 ? tree.filter((n) => writeScope.includes(n.department.id)) : tree),
    [tree, writeScope],
  );

  async function change(action: () => Promise<unknown>, done: string): Promise<string> {
    setNotice('');
    try {
      await action();
    } catch (err) {
      return errorText(err);
    }
    setOpen(null);
    setLoad(await fetchAll());
    setNotice(done);
    return '';
  }

  if (load.state === 'hidden') return null;
  const date = (iso: string) => formatDate(iso, i18n.language);
  // Current and coming first, then the past, each by start.
  const order = { current: 0, future: 1, past: 2 } as const;
  const memberships =
    load.state === 'ready'
      ? [...load.memberships].sort((a, b) => order[a.status] - order[b.status] || a.startedOn.localeCompare(b.startedOn))
      : [];

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-departments-section="">
      <Title id={titleId} className={nested ? 'text-title-medium' : 'text-title-large'}>
        {t('departments.member.title')}
      </Title>

      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('departments.member.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('departments.member.loadError')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('departments.retry')}
          </Button>
        </div>
      )}

      {load.state === 'ready' && memberships.length === 0 && <p className="text-body-large">{t('departments.member.none')}</p>}
      {memberships.length > 0 && (
        <ul className="flex flex-col">
          {memberships.map((m) => {
            const node = nodeOf(m.departmentId);
            const name = node ? pathText(node.path) : t('departments.member.unknownDepartment');
            const fee = node?.department.feeTypes.find((f) => f.id === m.feeTypeId)?.name;
            const otherFees = (node?.department.feeTypes.length ?? 0) > (m.feeTypeId ? 1 : 0);
            return (
              <li key={m.id} className="flex flex-col gap-2 border-b border-outline-variant py-3 last:border-b-0" data-membership={m.id}>
                <div className="flex flex-wrap items-center gap-2">
                  <Name id={`${titleId}-${m.id}`} className="text-title-medium wrap-anywhere">
                    {nested && node ? (
                      <Link to={DEPARTMENTS_PATH} className={textLinkClass}>
                        {name}
                      </Link>
                    ) : (
                      name
                    )}
                  </Name>
                  <span
                    className={cn(
                      'rounded-small px-2 py-0.5 text-label-large',
                      m.status === 'current'
                        ? 'bg-secondary-container text-on-secondary-container'
                        : 'bg-surface-container-highest text-on-surface-variant',
                    )}
                  >
                    {t(`departments.member.status.${m.status}`)}
                  </span>
                </div>
                <p className="text-body-medium text-on-surface-variant">
                  {fee ? t('departments.member.fee', { fee }) : t('departments.member.noFee')}
                  {' · '}
                  {m.endedOn
                    ? t('departments.member.period', { from: date(m.startedOn), to: date(m.endedOn) })
                    : t(m.status === 'future' ? 'departments.member.from' : 'departments.member.since', { date: date(m.startedOn) })}
                </p>
                {write && (
                  <div className="flex flex-wrap gap-1">
                    {m.status !== 'past' && otherFees && (
                      <Button
                        variant="ghost"
                        className={wrapButtonClass}
                        aria-describedby={`${titleId}-${m.id}`}
                        onClick={() => setOpen({ kind: 'feeChange', m })}
                      >
                        {t('departments.member.action.feeChange')}
                      </Button>
                    )}
                    {m.status !== 'past' && !m.endedOn && (
                      <Hint name="departments.endMembership">
                        <Button
                          variant="ghost"
                          className={wrapButtonClass}
                          aria-describedby={`${titleId}-${m.id}`}
                          onClick={() => setOpen({ kind: 'end', m })}
                        >
                          {t('departments.member.action.end')}
                        </Button>
                      </Hint>
                    )}
                    <Button
                      variant="ghost"
                      className={wrapButtonClass}
                      aria-describedby={`${titleId}-${m.id}`}
                      onClick={() => setOpen({ kind: 'correct', m })}
                    >
                      {t('departments.member.action.correct')}
                    </Button>
                    <Hint name="departments.removeMembership">
                      <Button
                        variant="ghost"
                        className={wrapButtonClass}
                        aria-describedby={`${titleId}-${m.id}`}
                        onClick={() => setOpen({ kind: 'remove', m })}
                      >
                        {t('departments.member.action.remove')}
                      </Button>
                    </Hint>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}

      {write && load.state === 'ready' && (
        <Button variant="outline" className={cn('self-start', wrapButtonClass)} onClick={() => setOpen({ kind: 'add' })}>
          <Plus aria-hidden="true" />
          {t('departments.member.add')}
        </Button>
      )}

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:sr-only">
        {notice}
      </div>

      <AddDialog
        open={open?.kind === 'add'}
        tree={addTree}
        start={defaultStart(member)}
        onClose={() => setOpen(null)}
        onSubmit={(input) => change(() => addMembership(member.id, input), t('departments.member.notice.added'))}
      />
      <FeeChangeDialog
        m={open?.kind === 'feeChange' ? open.m : null}
        node={open?.kind === 'feeChange' ? nodeOf(open.m.departmentId) : undefined}
        onClose={() => setOpen(null)}
        onSubmit={(m, fee, on) => change(() => changeFee(member.id, m.id, fee, on), t('departments.member.notice.feeChanged'))}
      />
      <EndDialog
        m={open?.kind === 'end' ? open.m : null}
        onClose={() => setOpen(null)}
        onSubmit={(m, end) => change(() => updateMembership(member.id, m.id, { endedOn: end }), t('departments.member.notice.ended'))}
      />
      <CorrectDialog
        m={open?.kind === 'correct' ? open.m : null}
        node={open?.kind === 'correct' ? nodeOf(open.m.departmentId) : undefined}
        onClose={() => setOpen(null)}
        onSubmit={(m, changes) => change(() => updateMembership(member.id, m.id, changes), t('departments.member.notice.corrected'))}
      />
      <ConfirmDialog
        open={open?.kind === 'remove'}
        title={t('departments.member.removeTitle')}
        text={t('departments.member.removeText')}
        confirmLabel={t('departments.member.action.remove')}
        onClose={() => setOpen(null)}
        onConfirm={() =>
          open?.kind === 'remove' ? change(() => removeMembership(member.id, open.m.id), t('departments.member.notice.removed')) : Promise.resolve('')
        }
      />
    </section>
  );
}

/** A dialog with a form: its fields, the error and Cancel/submit. */
function FormDialog({
  open,
  title,
  submitLabel,
  onClose,
  onSubmit,
  children,
}: {
  open: boolean;
  title: string;
  submitLabel: string;
  onClose: () => void;
  /** Resolves to an error text, '' when done. */
  onSubmit: () => Promise<string>;
  children: ReactNode;
}) {
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setError('');
  }, [open]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    try {
      setError(await onSubmit());
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={title} onClose={onClose}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        {children}
        <DialogError message={error} />
        <DialogButtons submitLabel={submitLabel} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}

/** A select with a visible label and, while there is one, an error below. */
export function SelectField({
  label,
  value,
  onChange,
  children,
  name,
  error,
  required,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  children: ReactNode;
  name: string;
  error?: string;
  required?: boolean;
}) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-body-medium text-on-surface-variant">
        {label}
      </label>
      <Select
        id={id}
        name={name}
        value={value}
        required={required}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        onChange={(e) => onChange(e.target.value)}
      >
        {children}
      </Select>
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error">
          {error}
        </p>
      )}
    </div>
  );
}

/** The fee type preselected for a department: the only one, else none. */
export function onlyFee(node: TreeNode | undefined): string {
  return node?.department.feeTypes.length === 1 ? node.department.feeTypes[0]!.id : '';
}

/** Department and fee type selects, the fee type preselected when the department has exactly one. */
export function DepartmentFields({
  tree,
  department,
  fee,
  onChange,
  optional,
  required,
  departmentError,
  feeError,
}: {
  tree: TreeNode[];
  department: string;
  fee: string;
  onChange: (department: string, fee: string) => void;
  /** Offers "no department" (new member). */
  optional?: boolean;
  /** Says in the label that the department is required (new member within a scope). */
  required?: boolean;
  departmentError?: string;
  feeError?: string;
}) {
  const { t } = useTranslation();
  const node = tree.find((n) => n.department.id === department);
  const label = optional ? 'departments.member.departmentOptional' : required ? 'departments.member.departmentRequired' : 'departments.member.department';
  return (
    <>
      <SelectField
        label={t(label)}
        name="department_id"
        value={department}
        required={required}
        error={departmentError}
        onChange={(d) => onChange(d, onlyFee(tree.find((n) => n.department.id === d)))}
      >
        <option value="">{t(optional ? 'departments.member.noDepartment' : 'departments.member.chooseDepartment')}</option>
        {tree.map((n) => (
          <option key={n.department.id} value={n.department.id}>
            {pathText(n.path)}
          </option>
        ))}
      </SelectField>
      {node && node.department.feeTypes.length > 0 && (
        <SelectField label={t('departments.member.feeType')} name="fee_type_id" value={fee} error={feeError} onChange={(f) => onChange(department, f)}>
          <option value="">{t('departments.member.noFee')}</option>
          {node.department.feeTypes.map((f) => (
            <option key={f.id} value={f.id}>
              {f.name}
            </option>
          ))}
        </SelectField>
      )}
    </>
  );
}

function AddDialog({
  open,
  tree,
  start,
  onClose,
  onSubmit,
}: {
  open: boolean;
  tree: TreeNode[];
  start: string;
  onClose: () => void;
  onSubmit: (input: { departmentId: string; feeTypeId: string | null; startedOn: string }) => Promise<string>;
}) {
  const { t } = useTranslation();
  const [department, setDepartment] = useState('');
  const [fee, setFee] = useState('');
  const [startedOn, setStartedOn] = useState(start);

  useEffect(() => {
    if (!open) return;
    // One department only: nothing to choose.
    const only = tree.length === 1 ? tree[0]!.department.id : '';
    setDepartment(only);
    setFee(onlyFee(tree[0] && only ? tree[0] : undefined));
    setStartedOn(start);
  }, [open, tree, start]);

  return (
    <FormDialog
      open={open}
      title={t('departments.member.addTitle')}
      submitLabel={t('departments.member.addSubmit')}
      onClose={onClose}
      onSubmit={() => {
        if (!department) return Promise.resolve(t('departments.errors.departmentRequired'));
        if (!startedOn) return Promise.resolve(t('departments.errors.invalid_date'));
        return onSubmit({ departmentId: department, feeTypeId: fee || null, startedOn });
      }}
    >
      <DepartmentFields
        tree={tree}
        department={department}
        fee={fee}
        onChange={(d, f) => {
          setDepartment(d);
          setFee(f);
        }}
      />
      <TextField
        label={t('departments.member.start')}
        name="started_on"
        type="date"
        required
        value={startedOn}
        onChange={(e) => setStartedOn(e.target.value)}
        className="medium:max-w-xs"
      />
    </FormDialog>
  );
}

function FeeChangeDialog({
  m,
  node,
  onClose,
  onSubmit,
}: {
  m: Membership | null;
  node: TreeNode | undefined;
  onClose: () => void;
  onSubmit: (m: Membership, fee: string, on: string) => Promise<string>;
}) {
  const { t } = useTranslation();
  const others = node?.department.feeTypes.filter((f) => f.id !== m?.feeTypeId) ?? [];
  const [fee, setFee] = useState('');
  const [on, setOn] = useState(today());

  useEffect(() => {
    if (!m) return;
    const rest = node?.department.feeTypes.filter((f) => f.id !== m.feeTypeId) ?? [];
    setFee(rest.length === 1 ? rest[0]!.id : '');
    setOn(today());
  }, [m, node]);

  return (
    <FormDialog
      open={m !== null}
      title={t('departments.member.feeChangeTitle')}
      submitLabel={t('departments.member.feeChangeSubmit')}
      onClose={onClose}
      onSubmit={() => {
        if (!m) return Promise.resolve('');
        if (!fee) return Promise.resolve(t('departments.errors.feeRequired'));
        return onSubmit(m, fee, on);
      }}
    >
      <p className="text-body-medium">{t('departments.member.feeChangeText')}</p>
      <SelectField label={t('departments.member.newFeeType')} name="fee_type_id" value={fee} onChange={setFee}>
        <option value="">{t('departments.member.chooseFee')}</option>
        {others.map((f) => (
          <option key={f.id} value={f.id}>
            {f.name}
          </option>
        ))}
      </SelectField>
      <TextField
        label={t('departments.member.on')}
        name="on"
        type="date"
        required
        value={on}
        onChange={(e) => setOn(e.target.value)}
        className="medium:max-w-xs"
      />
    </FormDialog>
  );
}

function EndDialog({
  m,
  onClose,
  onSubmit,
}: {
  m: Membership | null;
  onClose: () => void;
  onSubmit: (m: Membership, end: string) => Promise<string>;
}) {
  const { t } = useTranslation();
  const [end, setEnd] = useState(today());

  useEffect(() => {
    if (m) setEnd(today());
  }, [m]);

  return (
    <FormDialog
      open={m !== null}
      title={t('departments.member.endTitle')}
      submitLabel={t('departments.member.action.end')}
      onClose={onClose}
      onSubmit={() => (m ? (end ? onSubmit(m, end) : Promise.resolve(t('departments.errors.invalid_date'))) : Promise.resolve(''))}
    >
      <p className="text-body-medium">{t('departments.member.endText')}</p>
      <TextField
        label={t('departments.member.end')}
        name="ended_on"
        type="date"
        required
        value={end}
        onChange={(e) => setEnd(e.target.value)}
        className="medium:max-w-xs"
      />
    </FormDialog>
  );
}

function CorrectDialog({
  m,
  node,
  onClose,
  onSubmit,
}: {
  m: Membership | null;
  node: TreeNode | undefined;
  onClose: () => void;
  onSubmit: (m: Membership, changes: { feeTypeId?: string | null; startedOn?: string; endedOn?: string | null }) => Promise<string>;
}) {
  const { t } = useTranslation();
  const [fee, setFee] = useState('');
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');

  useEffect(() => {
    if (!m) return;
    setFee(m.feeTypeId ?? '');
    setStart(m.startedOn);
    setEnd(m.endedOn ?? '');
  }, [m]);

  return (
    <FormDialog
      open={m !== null}
      title={t('departments.member.correctTitle')}
      submitLabel={t('departments.dialog.save')}
      onClose={onClose}
      onSubmit={() => {
        if (!m) return Promise.resolve('');
        if (!start) return Promise.resolve(t('departments.errors.invalid_date'));
        const changes: { feeTypeId?: string | null; startedOn?: string; endedOn?: string | null } = {};
        if ((m.feeTypeId ?? '') !== fee) changes.feeTypeId = fee || null;
        if (m.startedOn !== start) changes.startedOn = start;
        if ((m.endedOn ?? '') !== end) changes.endedOn = end || null;
        if (Object.keys(changes).length === 0) {
          onClose();
          return Promise.resolve('');
        }
        return onSubmit(m, changes);
      }}
    >
      <p className="text-body-medium">{t('departments.member.correctText')}</p>
      {node && node.department.feeTypes.length > 0 && (
        <SelectField label={t('departments.member.feeType')} name="fee_type_id" value={fee} onChange={setFee}>
          <option value="">{t('departments.member.noFee')}</option>
          {node.department.feeTypes.map((f) => (
            <option key={f.id} value={f.id}>
              {f.name}
            </option>
          ))}
        </SelectField>
      )}
      <TextField
        label={t('departments.member.start')}
        name="started_on"
        type="date"
        required
        value={start}
        onChange={(e) => setStart(e.target.value)}
        className="medium:max-w-xs"
      />
      <TextField
        label={t('departments.member.endOptional')}
        hint={t('departments.member.endHint')}
        name="ended_on"
        type="date"
        value={end}
        onChange={(e) => setEnd(e.target.value)}
        className="medium:max-w-xs"
      />
    </FormDialog>
  );
}
