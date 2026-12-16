import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMemberReductions, useMembers, useReductions } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { MemberPicker } from '@/components/member-picker';
import { PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { fullName, matches, nameOf } from '@/lib/members';
import { centsText, formatCents, parseEuro } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { type Member, type MemberReduction, type MemberReductionInput, type Reduction, type ReductionInput, REDUCTION_KINDS, type ReductionKind } from '@/types';

/** The kinds of reduction and which member has which, when. */
export function ReductionsPage() {
  const { t } = useTranslation();
  const reductions = useReductions();
  const assigned = useMemberReductions();
  const members = useMembers();
  const header = <PageHeader title={t('reductions.title')} subtitle={t('reductions.intro')} help="/hilfe/beitraege#ermaessigungen" />;
  const failed = [reductions, assigned, members].find((q) => q.isError);
  let body;
  if (failed) {
    body = <ErrorView error={failed.error} retry={() => void Promise.all([reductions.refetch(), assigned.refetch(), members.refetch()])} />;
  } else if (!reductions.data || !assigned.data || !members.data) {
    body = <Loading />;
  } else {
    body = (
      <>
        <ReductionKinds reductions={reductions.data} />
        <Assignments reductions={reductions.data} assigned={assigned.data} members={members.data} byId={members.byId} />
      </>
    );
  }
  return (
    <div className="flex flex-col gap-6">
      {header}
      {body}
    </div>
  );
}

function valueText(r: Reduction, lang: string, t: (k: string, o?: Record<string, unknown>) => string) {
  return r.kind === 'PERCENT' ? t('reductions.percent', { value: r.value }) : formatCents(r.value, lang);
}

function ReductionKinds({ reductions }: { reductions: Reduction[] }) {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const [editing, setEditing] = useState<Reduction | 'new' | null>(null);
  const [deleting, setDeleting] = useState<Reduction | null>(null);
  const remove = useChange((id: string) => api.deleteReduction(id), [keys.reductions]);
  return (
    <section aria-labelledby="kinds" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="kinds" className="text-title-large">
          {t('reductions.kinds')}
        </h2>
        {may.manage && <Button onClick={() => setEditing('new')}>{t('reductions.create')}</Button>}
      </div>
      {reductions.length === 0 ? (
        <Empty title={t('reductions.empty')} text={t(may.manage ? 'reductions.emptyManage' : 'reductions.emptyRead')} />
      ) : (
        <ul className="flex flex-col gap-2">
          {reductions.map((r) => (
            <li key={r.id} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border p-4">
              <div className="flex min-w-0 flex-col gap-1">
                <h3 className="text-title-medium break-words">{r.name}</h3>
                <p className="text-body-medium flex flex-wrap items-center gap-2">
                  <span>{valueText(r, i18n.language, t)}</span>
                  {r.needs_proof && <Badge variant="secondary">{t('reductions.needsProof')}</Badge>}
                </p>
              </div>
              {may.manage && (
                <span className="flex gap-1">
                  <Button variant="ghost" onClick={() => setEditing(r)} aria-label={t('reductions.editLabel', { name: r.name })}>
                    {t('action.edit')}
                  </Button>
                  <Button
                    variant="ghost"
                    onClick={() => {
                      remove.reset();
                      setDeleting(r);
                    }}
                    aria-label={t('reductions.deleteLabel', { name: r.name })}
                  >
                    {t('action.delete')}
                  </Button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {editing && <ReductionDialog key={editing === 'new' ? 'new' : editing.id} reduction={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
      <ConfirmDialog
        open={!!deleting}
        title={deleting ? t('reductions.deleteTitle', { name: deleting.name }) : ''}
        text={t('reductions.deleteText')}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        onCancel={() => setDeleting(null)}
      >
        <div className="mb-4">
          <ChangeError error={remove.error} />
        </div>
      </ConfirmDialog>
    </section>
  );
}

function ReductionDialog({ reduction, onClose }: { reduction?: Reduction; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [name, setName] = useState(reduction?.name ?? '');
  const [kind, setKind] = useState<ReductionKind>(reduction?.kind ?? 'PERCENT');
  const [value, setValue] = useState(
    reduction ? (reduction.kind === 'PERCENT' ? String(reduction.value) : centsText(reduction.value, i18n.language)) : '',
  );
  const [needsProof, setNeedsProof] = useState(reduction?.needs_proof ?? false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const save = useChange(
    (input: ReductionInput) => (reduction ? api.updateReduction(reduction.id, input) : api.createReduction(input)),
    [keys.reductions],
  );
  const submit = () => {
    const found: Record<string, string> = {};
    const trimmed = name.trim();
    if (!trimmed || trimmed.length > 64) found.name = t('form.nameInvalid');
    let v: number | null = null;
    if (kind === 'PERCENT') {
      v = /^\d{1,3}$/.test(value.trim()) ? Number(value) : null;
      if (v === null || v < 1 || v > 100) found.value = t('form.percentInvalid');
    } else {
      v = parseEuro(value);
      if (v === null || v < 1) found.value = t('form.amountInvalid');
    }
    setErrors(found);
    if (Object.keys(found).length > 0 || v === null) return;
    save.mutate({ name: trimmed, kind, value: v, needs_proof: needsProof }, { onSuccess: onClose });
  };
  return (
    <FormDialog
      open
      title={reduction ? t('reductions.editTitle', { name: reduction.name }) : t('reductions.createTitle')}
      submit={t('action.save')}
      busy={save.isPending}
      error={save.error}
      errorContext={reduction?.needs_proof && !needsProof ? 'reductionProof' : undefined}
      onSubmit={submit}
      onClose={onClose}
    >
      <Field label={t('reductions.field.name')} error={errors.name}>
        <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('reductions.field.kind')}>
        <Select
          value={kind}
          onChange={(e) => {
            setKind(e.target.value as ReductionKind);
            setValue('');
          }}
        >
          {REDUCTION_KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`reductions.kindName.${k}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field
        label={t(kind === 'PERCENT' ? 'reductions.field.percent' : 'reductions.field.amount')}
        hint={t(kind === 'PERCENT' ? 'reductions.field.percentHint' : 'reductions.field.amountHint')}
        error={errors.value}
      >
        <Input value={value} onChange={(e) => setValue(e.target.value)} inputMode={kind === 'PERCENT' ? 'numeric' : 'decimal'} autoComplete="off" />
      </Field>
      <label className="text-body-large flex min-h-12 items-center gap-3">
        <input type="checkbox" className="accent-primary size-5" checked={needsProof} onChange={(e) => setNeedsProof(e.target.checked)} />
        {t('reductions.field.needsProof')}
      </label>
    </FormDialog>
  );
}

function Assignments({
  reductions,
  assigned,
  members,
  byId,
}: {
  reductions: Reduction[];
  assigned: MemberReduction[];
  members: Member[];
  byId: ReadonlyMap<string, Member>;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<MemberReduction | 'new' | null>(null);
  const [deleting, setDeleting] = useState<MemberReduction | null>(null);
  const remove = useChange((id: string) => api.deleteMemberReduction(id), [keys.memberReductions]);
  const reductionById = useMemo(() => new Map(reductions.map((r) => [r.id, r])), [reductions]);
  const rows = useMemo(
    () =>
      assigned
        .map((a) => ({ a, name: nameOf(byId, a.member) }))
        .filter(({ a, name }) => {
          if (!search.trim()) return true;
          const m = byId.get(a.member);
          return name !== null && !!m && matches(m, search);
        })
        .sort((x, y) => (x.name ?? '￿').localeCompare(y.name ?? '￿') || x.a.valid_from.localeCompare(y.a.valid_from)),
    [assigned, byId, search],
  );
  const span = (a: MemberReduction) =>
    a.valid_to ? t('reductions.span', { from: formatDay(a.valid_from, lang), to: formatDay(a.valid_to, lang) }) : t('reductions.since', { from: formatDay(a.valid_from, lang) });
  return (
    <section aria-labelledby="assigned" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="assigned" className="text-title-large">
          {t('reductions.assigned')}
        </h2>
        {may.manage && reductions.length > 0 && <Button onClick={() => setEditing('new')}>{t('reductions.assign')}</Button>}
      </div>
      <Field label={t('member.searchList')}>
        <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} autoComplete="off" />
      </Field>
      {assigned.length === 0 ? (
        <Empty title={t('reductions.noneAssigned')} text={t(may.manage ? 'reductions.noneAssignedManage' : 'reductions.noneAssignedRead')} />
      ) : rows.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('member.noMatch')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {rows.map(({ a, name }) => {
            const r = reductionById.get(a.reduction_id);
            const who = name ?? t('member.deleted');
            return (
              <li key={a.id} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-2 rounded-medium border p-4">
                <div className="flex min-w-0 flex-col gap-1">
                  <h3 className={name ? 'text-title-medium break-words' : 'text-title-medium text-on-surface-variant italic'}>{who}</h3>
                  <p className="text-body-medium break-words">{t('reductions.assignedLine', { reduction: r?.name ?? '', span: span(a) })}</p>
                  {r?.needs_proof && (
                    <p className="text-body-small text-on-surface-variant">
                      {a.proof_checked_on ? t('reductions.proofOn', { day: formatDay(a.proof_checked_on, lang) }) : t('reductions.proofMissing')}
                    </p>
                  )}
                </div>
                {may.manage && (
                  <span className="flex gap-1">
                    <Button variant="ghost" onClick={() => setEditing(a)} aria-label={t('reductions.editAssignedLabel', { name: who })}>
                      {t('action.edit')}
                    </Button>
                    <Button
                      variant="ghost"
                      onClick={() => {
                        remove.reset();
                        setDeleting(a);
                      }}
                      aria-label={t('reductions.removeAssignedLabel', { name: who })}
                    >
                      {t('action.remove')}
                    </Button>
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {editing && (
        <AssignDialog
          key={editing === 'new' ? 'new' : editing.id}
          assignment={editing === 'new' ? undefined : editing}
          reductions={reductions}
          members={members}
          byId={byId}
          onClose={() => setEditing(null)}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        title={deleting ? t('reductions.removeTitle', { name: nameOf(byId, deleting.member) ?? t('member.deleted') }) : ''}
        text={t('reductions.removeText')}
        confirm={t('action.remove')}
        busy={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        onCancel={() => setDeleting(null)}
      >
        <div className="mb-4">
          <ChangeError error={remove.error} />
        </div>
      </ConfirmDialog>
    </section>
  );
}

const DAY = /^\d{4}-\d{2}-\d{2}$/;

function AssignDialog({
  assignment,
  reductions,
  members,
  byId,
  onClose,
}: {
  assignment?: MemberReduction;
  reductions: Reduction[];
  members: Member[];
  byId: ReadonlyMap<string, Member>;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [member, setMember] = useState(assignment?.member ?? '');
  const [reductionId, setReductionId] = useState(assignment?.reduction_id ?? reductions[0]?.id ?? '');
  const [from, setFrom] = useState(assignment?.valid_from ?? '');
  const [to, setTo] = useState(assignment?.valid_to ?? '');
  const [proof, setProof] = useState(assignment?.proof_checked_on ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const needsProof = reductions.find((r) => r.id === reductionId)?.needs_proof ?? false;
  const save = useChange(
    (input: MemberReductionInput) => (assignment ? api.updateMemberReduction(assignment.id, input) : api.createMemberReduction(input)),
    [keys.memberReductions],
  );
  const submit = () => {
    const found: Record<string, string> = {};
    if (!member) found.member = t('form.memberMissing');
    if (!reductionId) found.reduction = t('form.reductionMissing');
    if (!DAY.test(from)) found.from = t('form.dayInvalid');
    if (to && (!DAY.test(to) || to < from)) found.to = t('form.toInvalid');
    if (needsProof && proof && !DAY.test(proof)) found.proof = t('form.dayInvalid');
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    save.mutate(
      { member, reduction_id: reductionId, valid_from: from, valid_to: to || null, proof_checked_on: needsProof && proof ? proof : null },
      { onSuccess: onClose },
    );
  };
  const current = assignment ? byId.get(assignment.member) : undefined;
  return (
    <FormDialog
      open
      title={assignment ? t('reductions.editAssignedTitle', { name: current ? fullName(current) : t('member.deleted') }) : t('reductions.assignTitle')}
      submit={t('action.save')}
      busy={save.isPending}
      error={save.error}
      onSubmit={submit}
      onClose={onClose}
    >
      {!assignment && <MemberPicker label={t('reductions.field.member')} members={members} value={member} onChange={setMember} error={errors.member} />}
      <Field label={t('reductions.field.reduction')} error={errors.reduction}>
        <Select value={reductionId} onChange={(e) => setReductionId(e.target.value)}>
          {reductions.map((r) => (
            <option key={r.id} value={r.id}>
              {r.name}
            </option>
          ))}
        </Select>
      </Field>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label={t('reductions.field.from')} error={errors.from}>
          <Input type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        </Field>
        <Field label={t('reductions.field.to')} hint={t('reductions.field.toHint')} error={errors.to}>
          <Input type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </Field>
      </div>
      {needsProof && (
        <Field label={t('reductions.field.proof')} hint={t('reductions.field.proofHint')} error={errors.proof}>
          <Input type="date" value={proof} onChange={(e) => setProof(e.target.value)} />
        </Field>
      )}
    </FormDialog>
  );
}
